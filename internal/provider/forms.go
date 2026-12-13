package provider

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/takos-inc/takoform-provider-sdk-go/hostv1"
	"github.com/takos-inc/takoform-provider-sdk-go/tfprovider"

	"github.com/takos-inc/terraform-provider-edge/internal/edgev1"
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

func (f *edgeForm) codecOpts() []tfprovider.CodecOption {
	if f.formURL == edgev1.WorkerVersionURL {
		return []tfprovider.CodecOption{tfprovider.WithJSONObjectAttr("vars_json", "vars")}
	}
	return nil
}

func (f *edgeForm) WireKeyForAttr(attrName string) string {
	if attrName == "vars_json" {
		return "vars"
	}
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
	wire, err := tfprovider.ObjectToWire(ctx, obj, f.specAttrs, f.codecOpts()...)
	if err != nil {
		return nil, err
	}
	normalized, err := edgev1.NormalizeSpec(f.formURL, wire)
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
	wire, err := tfprovider.PartialObjectToWire(ctx, obj, f.specAttrs, edgev1.Unknown, f.codecOpts()...)
	if err != nil {
		return err
	}
	if err := edgev1.ValidatePartialSpec(f.formURL, wire); err != nil {
		return fmt.Errorf("typed spec does not match the exact Form: %w", err)
	}
	return nil
}

func (f *edgeForm) WireToState(ctx context.Context, wireSpec map[string]any) (attr.Value, error) {
	normalized, err := edgev1.NormalizeSpec(f.formURL, wireSpec)
	if err != nil {
		return nil, fmt.Errorf("Host spec does not match the exact Form: %w", err)
	}
	if len(f.specAttrs) == 0 {
		return nil, nil
	}
	return tfprovider.WireToObject(ctx, normalized, f.specAttrs, f.codecOpts()...)
}

func (f *edgeForm) ValidateCreate(spec map[string]any) error {
	_, err := edgev1.NormalizeSpec(f.formURL, spec)
	return err
}

func (f *edgeForm) ValidateUpdate(prior, next map[string]any) error {
	return edgev1.ValidateUpdate(f.formURL, prior, next)
}

func (f *edgeForm) FieldRequiresReplace(wireKey string) bool {
	return edgev1.SpecFieldRequiresReplace(f.formURL, wireKey)
}

func extractRequiredSensitiveVars(spec map[string]any) ([]string, error) {
	raw, ok := spec["requiredSensitiveVars"]
	if !ok || raw == nil {
		return nil, nil
	}
	switch typed := raw.(type) {
	case []string:
		return slices.Clone(typed), nil
	case []any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			s, ok := item.(string)
			if !ok {
				return nil, errors.New("requiredSensitiveVars entries must be strings")
			}
			out = append(out, s)
		}
		return out, nil
	default:
		return nil, errors.New("requiredSensitiveVars must be a list of strings")
	}
}

func validateEdgePrivateInputs(formURL string) func(map[string]any, map[string]string) error {
	return func(spec map[string]any, inputs map[string]string) error {
		return edgev1.ValidatePrivateInputs(formURL, spec, inputs)
	}
}

func validateAddressOutput(res hostv1.Resource) error {
	rawURL, hasURL := res.Output["url"]
	rawHost, hasHost := res.Output["hostname"]
	if !hasURL && !hasHost {
		return nil
	}
	name, hostOK := rawHost.(string)
	canonical, canonicalOK := edgev1.CanonicalCustomDomainHostname(name)
	urlStr, urlOK := rawURL.(string)
	if !hasHost || !hasURL || !hostOK || !canonicalOK || name != canonical || !urlOK || urlStr != "https://"+name+"/" {
		return errors.New("expected a canonical hostname and matching HTTPS URL https://<hostname>/")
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

func validateContainerServiceOutput(res hostv1.Resource) error {
	for key := range res.Output {
		if key != "url" {
			return fmt.Errorf("unexpected ContainerService output field %q", key)
		}
	}
	rawURL, hasURL := res.Output["url"]

	effectiveSpec := res.Spec
	if res.Confirmed != nil && len(res.Confirmed.Spec) > 0 {
		effectiveSpec = res.Confirmed.Spec
	}
	effectiveIngress := ""
	if len(effectiveSpec) > 0 {
		effectiveIngress, _ = effectiveSpec["ingress"].(string)
		if effectiveIngress == "" {
			effectiveIngress = "private"
		}
	}

	if !hasURL {
		if res.Confirmed != nil && effectiveIngress == "public" {
			return errors.New("confirmed public ContainerService must expose output.url")
		}
		return nil
	}
	if effectiveIngress == "private" {
		return errors.New("private ContainerService must not expose output.url")
	}
	urlStr, ok := rawURL.(string)
	if !ok || !strings.HasPrefix(urlStr, "https://") {
		return errors.New("expected a canonical public HTTPS URL https://<hostname>")
	}
	rest := strings.TrimPrefix(urlStr, "https://")
	host := strings.TrimSuffix(rest, "/")
	canonical, canonicalOK := edgev1.CanonicalCustomDomainHostname(host)
	if !canonicalOK || host != canonical || (urlStr != "https://"+host && urlStr != "https://"+host+"/") {
		return errors.New("expected a canonical public HTTPS URL https://<hostname>")
	}
	return nil
}

func containerServiceDerivedOutputs() []tfprovider.DerivedOutput {
	return []tfprovider.DerivedOutput{
		{
			Name: "url",
			Attribute: schema.StringAttribute{
				Computed:    true,
				Description: "Stable public HTTPS URL assigned by the Host when spec.ingress is \"public\" (from output.url), or null for \"private\" services.",
			},
			Validate: validateContainerServiceOutput,
			Extract: func(res hostv1.Resource) attr.Value {
				if u, ok := res.Output["url"].(string); ok && u != "" {
					return types.StringValue(u)
				}
				return types.StringNull()
			},
		},
	}
}

func containerServiceDefaultScaleObject() types.Object {
	return types.ObjectValueMust(
		map[string]attr.Type{
			"min_instances":           types.Int64Type,
			"max_instances":           types.Int64Type,
			"concurrency":             types.Int64Type,
			"request_timeout_seconds": types.Int64Type,
		},
		map[string]attr.Value{
			"min_instances":           types.Int64Value(0),
			"max_instances":           types.Int64Value(2),
			"concurrency":             types.Int64Value(8),
			"request_timeout_seconds": types.Int64Value(300),
		},
	)
}

func edgeForms() []tfprovider.TypedForm {
	return []tfprovider.TypedForm{
		&edgeForm{
			typeSuffix:  "module_worker",
			formURL:     edgev1.ModuleWorkerURL,
			description: "Manages a ModuleWorker Resource (" + edgev1.ModuleWorkerURL + ") representing the stable logical identity of an ES Module Worker.",
		},
		&edgeForm{
			typeSuffix:  "worker_bundle",
			formURL:     edgev1.WorkerBundleURL,
			description: "Manages a WorkerBundle Resource (" + edgev1.WorkerBundleURL + ") referencing an immutable ES module Worker code archive.",
			specAttrs: map[string]schema.Attribute{
				"artifact": tfprovider.ArtifactAttr("Immutable ES module bundle archive referenced by public HTTPS URL and SHA-256 digest. Forces replacement."),
			},
		},
		&edgeForm{
			typeSuffix:  "worker_version",
			formURL:     edgev1.WorkerVersionURL,
			description: "Manages an immutable WorkerVersion Resource (" + edgev1.WorkerVersionURL + ") combining code or static assets, handlers, bindings, and environment configuration.",
			specAttrs: map[string]schema.Attribute{
				"worker":                  tfprovider.RefAttr("Reference to the owning ModuleWorker Resource. Forces replacement."),
				"bundle":                  tfprovider.OptionalRefAttr("Optional reference to a WorkerBundle Resource containing executable ES modules. Omit only for static-only versions that declare spec.assets with empty handlers and environment. Forces replacement."),
				"handlers":                tfprovider.SetAttr(true, false, "Set of Worker event handlers activated by this version (zero to three of: fetch, scheduled, queue). Forces replacement."),
				"vars_json":               tfprovider.JSONObjectAttr("Strict JSON object encoding public non-secret environment variables (default \"{}\"; compared semantically). Never place secrets here. Forces replacement."),
				"required_sensitive_vars": tfprovider.SetAttr(false, true, "Names of secret variables supplied at apply time via private_inputs_wo (uppercase ASCII identifiers, at most 64 names). Values never enter state. Forces replacement."),
				"kv_bindings":             tfprovider.BindingSetAttr("EdgeKVNamespace bindings exposed on the Worker env object (at most 64 entries). Forces replacement.", "Reference to the target EdgeKVNamespace Resource."),
				"bucket_bindings":         tfprovider.BindingSetAttr("ObjectBucket bindings exposed on the Worker env object (at most 64 entries). Forces replacement.", "Reference to the target ObjectBucket Resource."),
				"sqlite_bindings":         tfprovider.BindingSetAttr("SQLiteDatabase bindings exposed on the Worker env object (at most 64 entries). Forces replacement.", "Reference to the target SQLiteDatabase Resource."),
				"queue_producer_bindings": tfprovider.BindingSetAttr("AtLeastOnceQueue producer bindings exposed on the Worker env object (at most 64 entries). Forces replacement.", "Reference to the target AtLeastOnceQueue Resource."),
				"service_bindings":        tfprovider.BindingSetAttr("ModuleWorker service bindings exposed on the Worker env object (at most 64 entries). Forces replacement.", "Reference to the target ModuleWorker Resource."),
				"actor_bindings":          tfprovider.BindingSetAttr("ActorNamespace bindings exposed on the Worker env object (at most 64 entries). Forces replacement.", "Reference to the target ActorNamespace Resource."),
				"workflow_bindings":       tfprovider.BindingSetAttr("DurableWorkflow bindings exposed on the Worker env object (at most 64 entries). Forces replacement.", "Reference to the target DurableWorkflow Resource."),
				"container_bindings":      tfprovider.BindingSetAttr("Container bindings exposed on the Worker env object (at most 64 entries). Forces replacement.", "Reference to the target Container Resource."),
				"assets": schema.SingleNestedAttribute{
					Optional:    true,
					Description: "Optional static asset routing configuration attaching a StaticAssetBundle to this WorkerVersion. Forces replacement.",
					Attributes: map[string]schema.Attribute{
						"bundle":             tfprovider.RefAttr("Reference to the StaticAssetBundle Resource served by this WorkerVersion."),
						"run_worker_first":   tfprovider.BoolAttr(true, "When true, invokes the Worker's fetch handler before attempting static asset lookup (requires fetch in spec.handlers)."),
						"not_found_handling": tfprovider.StringAttr(true, "Behavior when no static asset matches a request path: none or single_page_application."),
					},
				},
			},
			privateInputs: tfprovider.PrivateInputsPolicy{
				Supported:       true,
				ReplaceOnChange: true,
				RequiredKeys:    extractRequiredSensitiveVars,
				Validate:        validateEdgePrivateInputs(edgev1.WorkerVersionURL),
			},
		},
		&edgeForm{
			typeSuffix:  "worker_deployment",
			formURL:     edgev1.WorkerDeploymentURL,
			description: "Manages a WorkerDeployment Resource (" + edgev1.WorkerDeploymentURL + ") routing traffic across one or more immutable WorkerVersions.",
			specAttrs: map[string]schema.Attribute{
				"worker": tfprovider.RefAttr("Reference to the target ModuleWorker Resource. Forces replacement."),
				"versions": schema.SetNestedAttribute{
					Required:    true,
					Description: "Weighted set of 1..8 WorkerVersion targets whose weights must sum to 10000. Updated in place.",
					NestedObject: schema.NestedAttributeObject{
						Attributes: map[string]schema.Attribute{
							"worker_version": tfprovider.RefAttr("Reference to a WorkerVersion Resource belonging to spec.worker."),
							"weight":         tfprovider.IntAttr(true, "Relative traffic weight for this WorkerVersion (1..10000; all entries must sum to 10000)."),
						},
					},
				},
			},
		},
		&edgeForm{
			typeSuffix:  "worker_endpoint",
			formURL:     edgev1.WorkerEndpointURL,
			description: "Manages a WorkerEndpoint Resource (" + edgev1.WorkerEndpointURL + ") exposing a ModuleWorker on a Host-assigned HTTPS origin.",
			specAttrs: map[string]schema.Attribute{
				"worker": tfprovider.RefAttr("Reference to the target ModuleWorker Resource. Forces replacement."),
			},
			derivedOutputs: addressDerivedOutputs(
				"Canonical lowercase hostname assigned by the Host to this WorkerEndpoint Resource (from output.hostname).",
				"Canonical HTTPS address (https://<hostname>/) assigned by the Host to this WorkerEndpoint Resource (from output.url).",
			),
		},
		&edgeForm{
			typeSuffix:  "worker_cron_trigger",
			formURL:     edgev1.WorkerCronTriggerURL,
			description: "Manages a WorkerCronTrigger Resource (" + edgev1.WorkerCronTriggerURL + ") scheduling a ModuleWorker's scheduled handler.",
			specAttrs: map[string]schema.Attribute{
				"worker": tfprovider.RefAttr("Reference to the target ModuleWorker Resource. Forces replacement."),
				"cron":   tfprovider.StringAttr(true, "Five-field UTC cron expression specifying the execution schedule. Updated in place."),
			},
		},
		&edgeForm{
			typeSuffix:  "worker_custom_domain",
			formURL:     edgev1.WorkerCustomDomainURL,
			description: "Manages a WorkerCustomDomain Resource (" + edgev1.WorkerCustomDomainURL + ") routing an ASCII DNS hostname to a ModuleWorker over HTTPS.",
			specAttrs: map[string]schema.Attribute{
				"worker":   tfprovider.RefAttr("Reference to the target ModuleWorker Resource. Forces replacement."),
				"hostname": hostnameAttr("Multi-label ASCII DNS hostname (at most 253 characters, no IPv4 literals). Compared semantically after lowercasing and stripping an optional trailing dot. Forces replacement."),
			},
			derivedOutputs: addressDerivedOutputs(
				"Canonical lowercase hostname reported by the Host for this WorkerCustomDomain Resource (from output.hostname).",
				"Canonical HTTPS address (https://<hostname>/) reported by the Host for this WorkerCustomDomain Resource (from output.url).",
			),
		},
		&edgeForm{
			typeSuffix:  "static_asset_bundle",
			formURL:     edgev1.StaticAssetBundleURL,
			description: "Manages a StaticAssetBundle Resource (" + edgev1.StaticAssetBundleURL + ") referencing an immutable static web asset archive.",
			specAttrs: map[string]schema.Attribute{
				"artifact": tfprovider.ArtifactAttr("Immutable static asset bundle archive referenced by public HTTPS URL and SHA-256 digest. Forces replacement."),
			},
		},
		&edgeForm{
			typeSuffix:  "kv_namespace",
			formURL:     edgev1.EdgeKVNamespaceURL,
			description: "Manages an EdgeKVNamespace Resource (" + edgev1.EdgeKVNamespaceURL + ") for globally accessible key-value storage bound to Workers.",
		},
		&edgeForm{
			typeSuffix:  "object_bucket",
			formURL:     edgev1.ObjectBucketURL,
			description: "Manages an ObjectBucket Resource (" + edgev1.ObjectBucketURL + ") for object storage bound to Workers.",
		},
		&edgeForm{
			typeSuffix:  "sqlite_database",
			formURL:     edgev1.SQLiteDatabaseURL,
			description: "Manages a SQLiteDatabase Resource (" + edgev1.SQLiteDatabaseURL + ") for relational SQLite storage bound to Workers.",
		},
		&edgeForm{
			typeSuffix:  "sqlite_migration_set",
			formURL:     edgev1.SQLiteMigrationSetURL,
			description: "Manages a SQLiteMigrationSet Resource (" + edgev1.SQLiteMigrationSetURL + ") referencing an immutable SQL migration archive.",
			specAttrs: map[string]schema.Attribute{
				"artifact": tfprovider.ArtifactAttr("Immutable SQL migration archive artifact referenced by public HTTPS URL and SHA-256 digest. Forces replacement."),
			},
		},
		&edgeForm{
			typeSuffix:  "sqlite_migration_application",
			formURL:     edgev1.SQLiteMigrationApplicationURL,
			description: "Manages a SQLiteMigrationApplication Resource (" + edgev1.SQLiteMigrationApplicationURL + ") applying a SQLiteMigrationSet to a SQLiteDatabase.",
			specAttrs: map[string]schema.Attribute{
				"database":      tfprovider.RefAttr("Reference to the target SQLiteDatabase Resource. Forces replacement."),
				"migration_set": tfprovider.RefAttr("Reference to the SQLiteMigrationSet Resource to apply. Forces replacement."),
			},
		},
		&edgeForm{
			typeSuffix:  "at_least_once_queue",
			formURL:     edgev1.AtLeastOnceQueueURL,
			description: "Manages an AtLeastOnceQueue Resource (" + edgev1.AtLeastOnceQueueURL + ") providing durable at-least-once message delivery.",
			specAttrs: map[string]schema.Attribute{
				"delivery_delay_seconds": schema.Int64Attribute{
					Optional:    true,
					Computed:    true,
					Default:     int64default.StaticInt64(0),
					Description: "Default delay in seconds before newly enqueued messages become visible to consumers (0..43200, default 0). Updated in place.",
				},
				"message_retention_seconds": tfprovider.IntAttr(true, "Retention period in seconds for undelivered messages (60..1209600). Updated in place."),
			},
		},
		&edgeForm{
			typeSuffix:  "queue_consumer",
			formURL:     edgev1.QueueConsumerURL,
			description: "Manages a QueueConsumer Resource (" + edgev1.QueueConsumerURL + ") connecting an AtLeastOnceQueue to a ModuleWorker queue handler.",
			specAttrs: map[string]schema.Attribute{
				"queue":                     tfprovider.RefAttr("Reference to the source AtLeastOnceQueue Resource. Forces replacement."),
				"worker":                    tfprovider.RefAttr("Reference to the ModuleWorker Resource handling message batches. Forces replacement."),
				"max_batch_size":            tfprovider.IntAttr(true, "Maximum number of messages delivered per batch (1..100). Updated in place."),
				"max_batch_timeout_seconds": tfprovider.IntAttr(true, "Maximum wait time in seconds to fill a batch before delivery (0..60). Updated in place."),
				"max_concurrency":           tfprovider.IntAttr(true, "Maximum concurrent consumer invocations (1..250). Updated in place."),
				"max_retries":               tfprovider.IntAttr(true, "Maximum retry attempts for failed messages before dead-lettering or dropping (0..100). Updated in place."),
				"retry_delay_seconds":       tfprovider.IntAttr(true, "Delay in seconds before retrying a failed message (0..43200). Updated in place."),
				"dead_letter_queue":         tfprovider.OptionalRefAttr("Optional reference to a distinct AtLeastOnceQueue Resource receiving messages that exhaust max_retries. Updated in place."),
			},
		},
		&edgeForm{
			typeSuffix:  "actor_namespace",
			formURL:     edgev1.ActorNamespaceURL,
			description: "Manages an ActorNamespace Resource (" + edgev1.ActorNamespaceURL + ") binding a stateful actor class exported by a ModuleWorker.",
			specAttrs: map[string]schema.Attribute{
				"worker":     tfprovider.RefAttr("Reference to the ModuleWorker Resource that exports the actor class. Forces replacement."),
				"class_name": tfprovider.StringAttr(true, "ECMAScript class identifier exported by the ModuleWorker (1..64 characters, non-reserved). Forces replacement."),
			},
		},
		&edgeForm{
			typeSuffix:  "durable_workflow",
			formURL:     edgev1.DurableWorkflowURL,
			description: "Manages a DurableWorkflow Resource (" + edgev1.DurableWorkflowURL + ") binding a durable workflow class exported by a ModuleWorker.",
			specAttrs: map[string]schema.Attribute{
				"worker":     tfprovider.RefAttr("Reference to the ModuleWorker Resource that exports the durable workflow class. Forces replacement."),
				"class_name": tfprovider.StringAttr(true, "ECMAScript class identifier exported by the ModuleWorker (1..64 characters, non-reserved). Forces replacement."),
			},
		},
		&edgeForm{
			typeSuffix:  "container",
			formURL:     edgev1.ContainerURL,
			description: "Manages a Container Resource (" + edgev1.ContainerURL + ") running an HTTP OCI container workload on a Takoform v1 Host.",
			specAttrs: map[string]schema.Attribute{
				"image":             tfprovider.StringAttr(true, "Digest-pinned OCI image reference with an explicit registry host (for example ghcr.io/example/api@sha256:<64-hex>, 1..512 characters). Updated in place."),
				"http_port":         tfprovider.IntAttr(true, "Container HTTP listener port (1..65535). Updated in place."),
				"health_path":       tfprovider.StringAttr(true, "Absolute HTTP health probe path starting with '/' (1..2048 characters). Updated in place."),
				"workload_revision": tfprovider.StringAttr(true, "Caller-chosen workload revision identifier (1..128 ASCII letters, digits, '.', '_', or '-'). Updated in place."),
				"environment": schema.MapAttribute{
					Optional:    true,
					Computed:    true,
					ElementType: types.StringType,
					Default:     mapdefault.StaticValue(types.MapValueMust(types.StringType, map[string]attr.Value{})),
					Description: "Public non-secret environment variables injected into the container (at most 64 entries; must not collide with required_sensitive_vars or reserved CLOUDFLARE_/TAKOFORM_ prefixes). Updated in place.",
				},
				"required_sensitive_vars": tfprovider.SetAttr(false, true, "Names of secret environment variables supplied at apply time via private_inputs_wo (uppercase ASCII identifiers, at most 64 names). Values never enter state. Updated in place."),
				"outbound_internet": schema.BoolAttribute{
					Optional:    true,
					Computed:    true,
					Default:     booldefault.StaticBool(false),
					Description: "Whether outbound internet access is enabled for the container (default false). Updated in place.",
				},
			},
			privateInputs: tfprovider.PrivateInputsPolicy{
				Supported:       true,
				ReplaceOnChange: false,
				RequiredKeys:    extractRequiredSensitiveVars,
				Validate:        validateEdgePrivateInputs(edgev1.ContainerURL),
			},
		},
		&edgeForm{
			typeSuffix:  "container_service",
			formURL:     edgev1.ContainerServiceURL,
			description: "Manages a ContainerService Resource (" + edgev1.ContainerServiceURL + ") running a standalone serverless OCI HTTP service on a Takoform v1 Host.",
			specAttrs: map[string]schema.Attribute{
				"image":       tfprovider.StringAttr(true, "Digest-pinned OCI image reference with an explicit registry host (for example ghcr.io/example/backend@sha256:<64-hex>, 1..512 characters). Updated in place."),
				"port":        tfprovider.IntAttr(true, "Container HTTP listener port (1..65535). The runtime supplies PORT and the container listens on 0.0.0.0. Updated in place."),
				"health_path": tfprovider.StringAttr(true, "Absolute HTTP health probe path starting with '/' (1..2048 characters). Updated in place."),
				"environment": schema.MapAttribute{
					Optional:    true,
					Computed:    true,
					ElementType: types.StringType,
					Default:     mapdefault.StaticValue(types.MapValueMust(types.StringType, map[string]attr.Value{})),
					Description: "Public non-secret environment variables injected into the service (at most 64 entries; must not collide with required_sensitive_vars or reserved PORT/CLOUDFLARE_/TAKOFORM_ names). Updated in place.",
				},
				"required_sensitive_vars": tfprovider.SetAttr(false, true, "Names of secret environment variables supplied at apply time via private_inputs_wo (uppercase ASCII identifiers, at most 64 names; cannot use PORT or CLOUDFLARE_/TAKOFORM_ prefixes). Values never enter state. Updated in place."),
				"ingress": schema.StringAttribute{
					Optional:    true,
					Computed:    true,
					Default:     stringdefault.StaticString("private"),
					Description: "Service ingress mode: \"public\" (Host assigns a stable HTTPS url output) or \"private\" (default; no public URL). Updated in place.",
				},
				"outbound_internet": schema.BoolAttribute{
					Optional:    true,
					Computed:    true,
					Default:     booldefault.StaticBool(false),
					Description: "Whether outbound public internet access is enabled for the service (default false). Updated in place.",
				},
				"scale": schema.SingleNestedAttribute{
					Optional:    true,
					Computed:    true,
					Default:     objectdefault.StaticValue(containerServiceDefaultScaleObject()),
					Description: "Autoscaling, per-instance concurrency, and request timeout settings. Updated in place.",
					Attributes: map[string]schema.Attribute{
						"min_instances": schema.Int64Attribute{
							Optional:    true,
							Computed:    true,
							Default:     int64default.StaticInt64(0),
							Description: "Minimum warm instances kept ready (0..100, default 0 for scale-to-zero). Updated in place.",
						},
						"max_instances": schema.Int64Attribute{
							Optional:    true,
							Computed:    true,
							Default:     int64default.StaticInt64(2),
							Description: "Maximum concurrent instances allowed (1..1000, default 2; must be greater than or equal to min_instances). Updated in place.",
						},
						"concurrency": schema.Int64Attribute{
							Optional:    true,
							Computed:    true,
							Default:     int64default.StaticInt64(8),
							Description: "Maximum concurrent requests routed to one instance (1..1000, default 8). Updated in place.",
						},
						"request_timeout_seconds": schema.Int64Attribute{
							Optional:    true,
							Computed:    true,
							Default:     int64default.StaticInt64(300),
							Description: "Maximum request duration in seconds (1..3600, default 300). Updated in place.",
						},
					},
				},
			},
			privateInputs: tfprovider.PrivateInputsPolicy{
				Supported:       true,
				ReplaceOnChange: false,
				RequiredKeys:    extractRequiredSensitiveVars,
				Validate:        validateEdgePrivateInputs(edgev1.ContainerServiceURL),
			},
			derivedOutputs: containerServiceDerivedOutputs(),
		},
	}
}
