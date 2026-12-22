package provider

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/takos-inc/takoform-provider-sdk-go/hostv1"
	"github.com/takos-inc/takoform-provider-sdk-go/tfprovider"

	"github.com/takos-inc/terraform-provider-edge/internal/edgev2"
)

var _ tfprovider.TypedForm = (*edgeForm)(nil)

type edgeForm struct {
	typeSuffix     string
	formURL        string
	description    string
	specAttrs      map[string]schema.Attribute
	privateInputs  tfprovider.PrivateInputsPolicy
	derivedOutputs []tfprovider.DerivedOutput
}

func (f *edgeForm) TypeSuffix() string                          { return f.typeSuffix }
func (f *edgeForm) FormURL() string                             { return f.formURL }
func (f *edgeForm) Description() string                         { return f.description }
func (f *edgeForm) SpecAttributes() map[string]schema.Attribute { return f.specAttrs }
func (f *edgeForm) PrivateInputs() tfprovider.PrivateInputsPolicy {
	return f.privateInputs
}
func (f *edgeForm) DerivedOutputs() []tfprovider.DerivedOutput {
	return f.derivedOutputs
}
func (f *edgeForm) WireKeyForAttr(attrName string) string {
	return tfprovider.SnakeToCamel(attrName)
}

func (f *edgeForm) PlanToWire(ctx context.Context, specVal attr.Value) (map[string]any, error) {
	if len(f.specAttrs) == 0 {
		return map[string]any{}, nil
	}
	obj, ok := specVal.(types.Object)
	if !ok {
		return nil, errors.New("typed spec must be an object")
	}
	wire, err := edgeObjectToWire(ctx, obj, f.specAttrs)
	if err != nil {
		return nil, err
	}
	normalized, err := edgev2.NormalizeSpec(f.formURL, wire)
	if err != nil {
		return nil, fmt.Errorf("typed spec does not match the exact Form: %w", err)
	}
	return normalized, nil
}

func (f *edgeForm) ValidatePartial(ctx context.Context, specVal attr.Value) error {
	if len(f.specAttrs) == 0 {
		return nil
	}
	obj, ok := specVal.(types.Object)
	if !ok {
		return errors.New("typed spec must be an object")
	}
	wire, err := edgePartialObjectToWire(ctx, obj, f.specAttrs, edgev2.Unknown)
	if err != nil {
		return err
	}
	if err := edgev2.ValidatePartialSpec(f.formURL, wire); err != nil {
		return fmt.Errorf("typed spec does not match the exact Form: %w", err)
	}
	return nil
}

func (f *edgeForm) WireToState(ctx context.Context, wireSpec map[string]any) (attr.Value, error) {
	if len(f.specAttrs) == 0 {
		return nil, nil
	}
	normalized, err := edgev2.NormalizeSpec(f.formURL, wireSpec)
	if err != nil {
		return nil, fmt.Errorf("host returned invalid spec: %w", err)
	}
	return edgeWireToObject(ctx, normalized, f.specAttrs)
}

func (f *edgeForm) ValidateCreate(spec map[string]any) error {
	_, err := edgev2.NormalizeSpec(f.formURL, spec)
	return err
}

func (f *edgeForm) ValidateUpdate(prior, next map[string]any) error {
	return edgev2.ValidateUpdate(f.formURL, prior, next)
}

func (f *edgeForm) FieldRequiresReplace(wireKey string) bool {
	return edgev2.SpecFieldRequiresReplace(f.formURL, wireKey)
}

func requiredKeysForForm(formURL string) func(map[string]any) ([]string, error) {
	return func(spec map[string]any) ([]string, error) {
		return edgev2.RequiredPrivateInputKeys(formURL, spec)
	}
}

func validatePrivateInputsForForm(formURL string) func(map[string]any, map[string]string) error {
	return func(spec map[string]any, inputs map[string]string) error {
		return edgev2.ValidatePrivateInputs(formURL, spec, inputs)
	}
}

func validateAddressOutput(res hostv1.Resource) error {
	rawURL, hasURL := res.Output["url"]
	rawHost, hasHost := res.Output["hostname"]
	if !hasURL && !hasHost {
		return nil
	}
	name, hostOK := rawHost.(string)
	canonical, canonicalOK := edgev2.CanonicalCustomDomainHostname(name)
	urlStr, urlOK := rawURL.(string)
	if !hasHost || !hasURL || !hostOK || !canonicalOK || name != canonical || !urlOK {
		return errors.New("expected a canonical public hostname and matching HTTPS URL")
	}
	if urlStr != "https://"+name && urlStr != "https://"+name+"/" {
		return errors.New("expected output.url to match https://<hostname> or https://<hostname>/")
	}
	return nil
}

func addressDerivedOutputs(hostnameDesc, urlDesc string) []tfprovider.DerivedOutput {
	return []tfprovider.DerivedOutput{
		{
			Name: "hostname",
			Attribute: schema.StringAttribute{
				Computed:    true,
				Description: hostnameDesc,
			},
			Validate: validateAddressOutput,
			Extract: func(res hostv1.Resource) attr.Value {
				if name, ok := res.Output["hostname"].(string); ok && name != "" {
					return types.StringValue(name)
				}
				return types.StringNull()
			},
		},
		{
			Name: "url",
			Attribute: schema.StringAttribute{
				Computed:    true,
				Description: urlDesc,
			},
			Validate: validateAddressOutput,
			Extract: func(res hostv1.Resource) attr.Value {
				if u, ok := res.Output["url"].(string); ok && u != "" {
					return types.StringValue(u)
				}
				return types.StringNull()
			},
		},
	}
}

func validateContainerURLOutput(res hostv1.Resource) error {
	rawURL, hasURL := res.Output["url"]
	effectiveSpec := res.Spec
	if res.Confirmed != nil && len(res.Confirmed.Spec) > 0 {
		effectiveSpec = res.Confirmed.Spec
	}
	exposure, _ := effectiveSpec["exposure"].(string)

	if !hasURL {
		if res.Confirmed != nil && exposure == "public" {
			return errors.New("confirmed public Container must expose output.url")
		}
		return nil
	}
	if exposure == "private" {
		return errors.New("private Container must not expose output.url")
	}
	urlStr, ok := rawURL.(string)
	if !ok || !strings.HasPrefix(urlStr, "https://") {
		return errors.New("expected a canonical public HTTPS URL https://<hostname>")
	}
	rest := strings.TrimPrefix(urlStr, "https://")
	host := strings.TrimSuffix(rest, "/")
	canonical, canonicalOK := edgev2.CanonicalCustomDomainHostname(host)
	if !canonicalOK || host != canonical || (urlStr != "https://"+host && urlStr != "https://"+host+"/") {
		return errors.New("expected a canonical public HTTPS URL https://<hostname>")
	}
	return nil
}

func containerDerivedOutputs() []tfprovider.DerivedOutput {
	return []tfprovider.DerivedOutput{
		{
			Name: "url",
			Attribute: schema.StringAttribute{
				Computed:    true,
				Description: "Host-assigned public HTTPS URL when spec.exposure is \"public\" (from output.url), or null when \"private\".",
			},
			Validate: validateContainerURLOutput,
			Extract: func(res hostv1.Resource) attr.Value {
				if u, ok := res.Output["url"].(string); ok && u != "" {
					return types.StringValue(u)
				}
				return types.StringNull()
			},
		},
	}
}

func refMapAttr(description string) schema.MapNestedAttribute {
	return schema.MapNestedAttribute{
		Optional:    true,
		Description: description,
		NestedObject: schema.NestedAttributeObject{
			Attributes: map[string]schema.Attribute{
				"resource_uid": tfprovider.StringAttr(true, "Exact Host-issued Resource UID of the referenced Resource."),
			},
		},
	}
}

func containerDefaultScalingObject() types.Object {
	return types.ObjectValueMust(
		map[string]attr.Type{
			"min_instances": types.Int64Type,
			"max_instances": types.Int64Type,
		},
		map[string]attr.Value{
			"min_instances": types.Int64Value(0),
			"max_instances": types.Int64Value(1),
		},
	)
}

func edgeForms() []tfprovider.TypedForm {
	return []tfprovider.TypedForm{
		&edgeForm{
			typeSuffix:  "worker",
			formURL:     edgev2.WorkerURL,
			description: "Manages a Worker Resource (" + edgev2.WorkerURL + ") owning deployable ES module code and/or static assets, bindings, Write-Only secrets, and a Host-assigned HTTPS endpoint.",
			specAttrs: map[string]schema.Attribute{
				"compatibility_date": tfprovider.StringAttr(true, "Runtime compatibility date in YYYY-MM-DD (UTC) format. Updated in place."),
				"compatibility_flags": schema.ListAttribute{
					Optional:    true,
					Computed:    true,
					ElementType: types.StringType,
					Default:     listdefault.StaticValue(types.ListValueMust(types.StringType, []attr.Value{})),
					Description: "Optional ordered list of runtime compatibility flags (for example [\"nodejs_compat\"]). Updated in place.",
				},
				"code": schema.SingleNestedAttribute{
					Optional:    true,
					Description: "Optional ES module bundle manifest. At least one of code or assets must be set. Updated in place.",
					Attributes: map[string]schema.Attribute{
						"manifest": tfprovider.ArtifactAttr("Pinned HTTPS URL and SHA-256 digest of the worker code manifest JSON."),
					},
				},
				"assets": schema.SingleNestedAttribute{
					Optional:    true,
					Description: "Optional static asset bundle manifest and routing behavior. At least one of code or assets must be set. Updated in place.",
					Attributes: map[string]schema.Attribute{
						"manifest": tfprovider.ArtifactAttr("Pinned HTTPS URL and SHA-256 digest of the static asset manifest JSON."),
						"binding":  tfprovider.StringAttr(false, "Optional JS env binding name (for example \"ASSETS\") exposing a Fetcher for static assets. Valid only when code is set."),
						"run_worker_first": schema.BoolAttribute{
							Optional:    true,
							Computed:    true,
							Default:     booldefault.StaticBool(false),
							Description: "When true, invokes fetch() before static asset lookup (requires code). Default false.",
						},
						"html_handling": schema.StringAttribute{
							Optional:    true,
							Computed:    true,
							Default:     stringdefault.StaticString("auto-trailing-slash"),
							Description: "Static HTML path normalization mode: \"auto-trailing-slash\" (default), \"drop-trailing-slash\", \"force-trailing-slash\", or \"none\".",
						},
						"not_found_handling": schema.StringAttribute{
							Optional:    true,
							Computed:    true,
							Default:     stringdefault.StaticString("none"),
							Description: "Fallback for unmatched static GET/HEAD requests: \"none\" (default), \"single-page-application\", or \"404-page\".",
						},
					},
				},
				"vars": schema.MapAttribute{
					Optional:    true,
					Computed:    true,
					ElementType: types.StringType,
					Default:     mapdefault.StaticValue(types.MapValueMust(types.StringType, map[string]attr.Value{})),
					Description: "Public non-secret string environment variables injected into env (at most 128 keys, each value at most 5120 UTF-8 bytes). Updated in place.",
				},
				"required_secrets": tfprovider.SetAttr(false, true, "Names of runtime secrets supplied via private_inputs_wo (uppercase ASCII identifiers without TAKOFORM_ or CLOUDFLARE_ prefix, at most 64 names). Values never enter state. Updated in place."),
				"bindings": schema.SingleNestedAttribute{
					Optional:    true,
					Description: "Typed runtime bindings injected into env (requires code). Updated in place.",
					Attributes: map[string]schema.Attribute{
						"sqlite":        refMapAttr("Map of env binding names to SQLiteDatabase Resource references (sqlite-database/2.0.0)."),
						"kv":            refMapAttr("Map of env binding names to KVNamespace Resource references (kv-namespace/2.0.0)."),
						"buckets":       refMapAttr("Map of env binding names to ObjectBucket Resource references (object-bucket/2.0.0)."),
						"queues":        refMapAttr("Map of env binding names to Queue Resource references (message-queue/2.0.0)."),
						"actors":        refMapAttr("Map of env binding names to owned ActorNamespace Resource references (actor-namespace/2.0.0; this Worker exports className)."),
						"actor_clients": refMapAttr("Map of env binding names to ActorNamespace Resource references accessed as a cross-worker client."),
						"services":      refMapAttr("Map of env binding names to Worker or Container Resource references (http-service/2.0.0)."),
					},
				},
			},
			privateInputs: tfprovider.PrivateInputsPolicy{
				Supported:       true,
				ReplaceOnChange: false,
				RequiredKeys:    requiredKeysForForm(edgev2.WorkerURL),
				Validate:        validatePrivateInputsForForm(edgev2.WorkerURL),
			},
			derivedOutputs: addressDerivedOutputs(
				"Host-assigned DNS hostname serving this Worker (from output.hostname).",
				"Host-assigned HTTPS endpoint URL serving this Worker (from output.url).",
			),
		},
		&edgeForm{
			typeSuffix:  "custom_domain",
			formURL:     edgev2.CustomDomainURL,
			description: "Manages a CustomDomain Resource (" + edgev2.CustomDomainURL + ") attaching a public HTTPS hostname and managed TLS certificate to a Worker or public Container.",
			specAttrs: map[string]schema.Attribute{
				"hostname": hostnameAttr("Public DNS hostname (<= 253 ASCII chars, >= 2 labels, no trailing dot, IP literal, wildcard, or reserved suffix). Forces replacement."),
				"target":   tfprovider.RefAttr("Reference to a Worker or public Container Resource providing http-origin/2.0.0. Updated in place."),
				"tls_min_version": schema.StringAttribute{
					Optional:    true,
					Computed:    true,
					Default:     stringdefault.StaticString("1.2"),
					Description: "Minimum TLS protocol version: \"1.2\" (default) or \"1.3\". Updated in place.",
				},
			},
			derivedOutputs: addressDerivedOutputs(
				"Canonical lowercase custom domain hostname (from output.hostname).",
				"Canonical HTTPS origin URL for this custom domain (from output.url).",
			),
		},
		&edgeForm{
			typeSuffix:  "sqlite_database",
			formURL:     edgev2.SQLiteDatabaseURL,
			description: "Manages a SQLiteDatabase Resource (" + edgev2.SQLiteDatabaseURL + ") providing an isolated D1Database-aligned SQLite database.",
			specAttrs: map[string]schema.Attribute{
				"location_hint": tfprovider.StringAttr(false, "Optional non-binding region hint (1..32 ASCII letters, digits, '.', '_', or '-'). Forces replacement."),
			},
		},
		&edgeForm{
			typeSuffix:  "sqlite_migration",
			formURL:     edgev2.SQLiteMigrationURL,
			description: "Manages a SQLiteMigration Resource (" + edgev2.SQLiteMigrationURL + ") applying an ordered, SHA-256-pinned manifest of SQL migrations to a SQLiteDatabase.",
			specAttrs: map[string]schema.Attribute{
				"database": tfprovider.RefAttr("Reference to the target SQLiteDatabase Resource (sqlite-database/2.0.0). Forces replacement."),
				"manifest": tfprovider.ArtifactAttr("Pinned HTTPS URL and SHA-256 digest of the SQL migration manifest JSON. Updated in place for newly appended migrations."),
				"ledger_table": schema.StringAttribute{
					Optional:    true,
					Computed:    true,
					Default:     stringdefault.StaticString("_takoform_migrations"),
					Description: "SQLite table recording applied migration paths and checksums (default \"_takoform_migrations\"). Forces replacement.",
				},
			},
		},
		&edgeForm{
			typeSuffix:  "kv_namespace",
			formURL:     edgev2.KVNamespaceURL,
			description: "Manages a KVNamespace Resource (" + edgev2.KVNamespaceURL + ") providing an isolated key-value namespace aligned to KVNamespace.",
		},
		&edgeForm{
			typeSuffix:  "object_bucket",
			formURL:     edgev2.ObjectBucketURL,
			description: "Manages an ObjectBucket Resource (" + edgev2.ObjectBucketURL + ") providing an isolated private R2Bucket-aligned object bucket.",
			specAttrs: map[string]schema.Attribute{
				"location_hint": tfprovider.StringAttr(false, "Optional non-binding region hint (1..32 ASCII letters, digits, '.', '_', or '-'). Forces replacement."),
			},
		},
		&edgeForm{
			typeSuffix:  "queue",
			formURL:     edgev2.QueueURL,
			description: "Manages a Queue Resource (" + edgev2.QueueURL + ") providing a durable at-least-once asynchronous message queue.",
			specAttrs: map[string]schema.Attribute{
				"message_retention_seconds": schema.Int64Attribute{
					Optional:    true,
					Computed:    true,
					Default:     int64default.StaticInt64(345600),
					Description: "Message retention duration in seconds (60..1209600, default 345600). Updated in place.",
				},
			},
		},
		&edgeForm{
			typeSuffix:  "queue_consumer",
			formURL:     edgev2.QueueConsumerURL,
			description: "Manages a QueueConsumer Resource (" + edgev2.QueueConsumerURL + ") connecting a Queue to a Worker's queue(batch, env, ctx) handler.",
			specAttrs: map[string]schema.Attribute{
				"queue":             tfprovider.RefAttr("Reference to the source Queue Resource (message-queue/2.0.0). Forces replacement."),
				"worker":            tfprovider.RefAttr("Reference to the Worker Resource exporting a queue handler. Forces replacement."),
				"dead_letter_queue": tfprovider.OptionalRefAttr("Optional dead-letter Queue Resource reference (must differ from queue). Updated in place."),
				"max_batch_size": schema.Int64Attribute{
					Optional:    true,
					Computed:    true,
					Default:     int64default.StaticInt64(10),
					Description: "Maximum messages per batch (1..100, default 10). Updated in place.",
				},
				"max_batch_timeout_seconds": schema.Int64Attribute{
					Optional:    true,
					Computed:    true,
					Default:     int64default.StaticInt64(5),
					Description: "Maximum seconds to wait before flushing a partial batch (0..60, default 5). Updated in place.",
				},
				"max_retries": schema.Int64Attribute{
					Optional:    true,
					Computed:    true,
					Default:     int64default.StaticInt64(3),
					Description: "Maximum delivery retries after the initial attempt (0..100, default 3). Updated in place.",
				},
				"retry_delay_seconds": schema.Int64Attribute{
					Optional:    true,
					Computed:    true,
					Default:     int64default.StaticInt64(0),
					Description: "Default delay before retrying a failed message (0..43200, default 0). Updated in place.",
				},
				"max_concurrency": tfprovider.IntAttr(false, "Optional maximum concurrent consumer batches (1..100). Updated in place."),
			},
		},
		&edgeForm{
			typeSuffix:  "cron_trigger",
			formURL:     edgev2.CronTriggerURL,
			description: "Manages a CronTrigger Resource (" + edgev2.CronTriggerURL + ") invoking a Worker's scheduled(controller, env, ctx) handler on a 5-field UTC cron schedule.",
			specAttrs: map[string]schema.Attribute{
				"worker": tfprovider.RefAttr("Reference to the target Worker Resource exporting a scheduled handler. Forces replacement."),
				"cron":   tfprovider.StringAttr(true, "5-field UTC cron expression (minute hour dom mon dow, no @ aliases or seconds). Updated in place."),
			},
		},
		&edgeForm{
			typeSuffix:  "actor_namespace",
			formURL:     edgev2.ActorNamespaceURL,
			description: "Manages an ActorNamespace Resource (" + edgev2.ActorNamespaceURL + ") owning an isolated namespace of single-threaded stateful actors bound by a Worker.",
			specAttrs: map[string]schema.Attribute{
				"class_name": tfprovider.StringAttr(true, "Exported JavaScript class name implemented by the owning Worker (^[A-Za-z_][A-Za-z0-9_]{0,63}$). Forces replacement."),
			},
		},
		&edgeForm{
			typeSuffix:  "container",
			formURL:     edgev2.ContainerURL,
			description: "Manages a Container Resource (" + edgev2.ContainerURL + ") running a digest-pinned Linux OCI workload behind private or public HTTP ingress.",
			specAttrs: map[string]schema.Attribute{
				"image":    tfprovider.StringAttr(true, "Digest-pinned OCI image reference with an explicit public registry (<registry>/<repo>@sha256:<64-hex>). Updated in place."),
				"exposure": tfprovider.StringAttr(true, "Ingress exposure mode: \"private\" (Worker service binding only) or \"public\" (also assigns output.url). Forces replacement."),
				"port":     tfprovider.IntAttr(true, "Container HTTP listening port (1..65535). Updated in place."),
				"cpu": schema.Float64Attribute{
					Required:    true,
					Description: "Allocated vCPU count: 0.25, 0.5, 1, 2, or 4. Updated in place.",
				},
				"memory_mb": tfprovider.IntAttr(true, "Memory limit in MiB (128..16384). Updated in place."),
				"disk_mb": schema.Int64Attribute{
					Optional:    true,
					Computed:    true,
					Default:     int64default.StaticInt64(1024),
					Description: "Ephemeral writable disk limit in MiB (256..20480, default 1024). Updated in place.",
				},
				"health_check": schema.SingleNestedAttribute{
					Required:    true,
					Description: "HTTP readiness probe evaluated before activating new instances. Updated in place.",
					Attributes: map[string]schema.Attribute{
						"path": tfprovider.StringAttr(true, "Clean absolute HTTP probe path starting with '/' (for example \"/healthz\")."),
						"timeout_seconds": schema.Int64Attribute{
							Optional:    true,
							Computed:    true,
							Default:     int64default.StaticInt64(5),
							Description: "Single probe timeout in seconds (1..30, default 5).",
						},
						"startup_timeout_seconds": schema.Int64Attribute{
							Optional:    true,
							Computed:    true,
							Default:     int64default.StaticInt64(60),
							Description: "Maximum startup wait for first 2xx probe in seconds (5..300, default 60).",
						},
					},
				},
				"scaling": schema.SingleNestedAttribute{
					Optional:    true,
					Computed:    true,
					Default:     objectdefault.StaticValue(containerDefaultScalingObject()),
					Description: "Instance scaling bounds. Updated in place.",
					Attributes: map[string]schema.Attribute{
						"min_instances": schema.Int64Attribute{
							Optional:    true,
							Computed:    true,
							Default:     int64default.StaticInt64(0),
							Description: "Minimum warm instances (0..10, 0 enables scale-to-zero, default 0).",
						},
						"max_instances": schema.Int64Attribute{
							Optional:    true,
							Computed:    true,
							Default:     int64default.StaticInt64(1),
							Description: "Maximum instances (1..100, >= min_instances, default 1).",
						},
					},
				},
				"shutdown_grace_seconds": schema.Int64Attribute{
					Optional:    true,
					Computed:    true,
					Default:     int64default.StaticInt64(30),
					Description: "Graceful SIGTERM drain window before forced termination in seconds (5..900, default 30). Updated in place.",
				},
				"ephemeral_instance": schema.BoolAttribute{
					Optional:    true,
					Computed:    true,
					Default:     booldefault.StaticBool(false),
					Description: "When true, permits fresh per-session ephemeral instances rather than shared warm pools (default false). Updated in place.",
				},
				"egress":           tfprovider.StringAttr(true, "Outbound internet policy: \"none\", \"internet\", or \"allowlist\". Updated in place."),
				"egress_allowlist": tfprovider.SetAttr(false, false, "Public DNS hostnames or public unicast IP/CIDR entries (1..64). Required when egress is \"allowlist\"; must be omitted otherwise. Updated in place."),
				"env": schema.MapAttribute{
					Optional:    true,
					Computed:    true,
					ElementType: types.StringType,
					Default:     mapdefault.StaticValue(types.MapValueMust(types.StringType, map[string]attr.Value{})),
					Description: "Public non-secret environment variables (at most 128 keys, each value at most 5120 UTF-8 bytes; distinct from required_secrets and registry_auth_secret). Updated in place.",
				},
				"required_secrets":     tfprovider.SetAttr(false, true, "Names of runtime secrets supplied via private_inputs_wo (uppercase ASCII identifiers without TAKOFORM_ or CLOUDFLARE_ prefix, at most 64 names). Updated in place."),
				"registry_auth_secret": tfprovider.StringAttr(false, "Optional secret name in private_inputs_wo carrying private OCI registry authentication (distinct from env and required_secrets). Updated in place."),
			},
			privateInputs: tfprovider.PrivateInputsPolicy{
				Supported:       true,
				ReplaceOnChange: false,
				RequiredKeys:    requiredKeysForForm(edgev2.ContainerURL),
				Validate:        validatePrivateInputsForForm(edgev2.ContainerURL),
			},
			derivedOutputs: containerDerivedOutputs(),
		},
	}
}
