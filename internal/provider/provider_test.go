package provider

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	fwprovider "github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/takos-inc/takoform-provider-sdk-go/hostv1"
	"github.com/takos-inc/takoform-provider-sdk-go/tfprovider"

	"github.com/takos-inc/terraform-provider-edge/internal/edgev1"
)

func TestProviderSurfaceIsExact18EdgeForms(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	p := New("1.0.0-test")()

	var metaResp fwprovider.MetadataResponse
	p.Metadata(ctx, fwprovider.MetadataRequest{}, &metaResp)
	if metaResp.TypeName != "edge" {
		t.Fatalf("TypeName = %q, want %q", metaResp.TypeName, "edge")
	}
	if metaResp.Version != "1.0.0-test" {
		t.Fatalf("Version = %q, want %q", metaResp.Version, "1.0.0-test")
	}

	var schemaResp fwprovider.SchemaResponse
	p.Schema(ctx, fwprovider.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("provider Schema diagnostics: %v", schemaResp.Diagnostics)
	}
	for _, attrName := range []string{"endpoint", "host_api_root", "token", "token_file", "settlement_allowance_id", "allow_insecure_loopback"} {
		if _, ok := schemaResp.Schema.Attributes[attrName]; !ok {
			t.Errorf("provider schema missing expected attribute %q", attrName)
		}
	}

	if ds := p.DataSources(ctx); len(ds) != 0 {
		t.Fatalf("DataSources count = %d, want 0", len(ds))
	}

	resources := p.Resources(ctx)
	if len(resources) != 18 {
		t.Fatalf("Resources count = %d, want 18", len(resources))
	}

	wantTypes := map[string]bool{
		"edge_module_worker":                true,
		"edge_worker_bundle":                true,
		"edge_worker_version":               true,
		"edge_worker_deployment":            true,
		"edge_worker_endpoint":              true,
		"edge_worker_cron_trigger":          true,
		"edge_worker_custom_domain":         true,
		"edge_static_asset_bundle":          true,
		"edge_kv_namespace":                 true,
		"edge_object_bucket":                true,
		"edge_sqlite_database":              true,
		"edge_sqlite_migration_set":         true,
		"edge_sqlite_migration_application": true,
		"edge_at_least_once_queue":          true,
		"edge_queue_consumer":               true,
		"edge_actor_namespace":              true,
		"edge_durable_workflow":             true,
		"edge_container":                    true,
	}
	emptySpecTypes := map[string]bool{
		"edge_module_worker":   true,
		"edge_kv_namespace":    true,
		"edge_object_bucket":   true,
		"edge_sqlite_database": true,
	}
	privateInputTypes := map[string]bool{
		"edge_worker_version": true,
		"edge_container":      true,
	}
	addressOutputTypes := map[string]bool{
		"edge_worker_endpoint":      true,
		"edge_worker_custom_domain": true,
	}

	seen := map[string]bool{}
	for _, factory := range resources {
		res := factory()
		var rMeta resource.MetadataResponse
		res.Metadata(ctx, resource.MetadataRequest{}, &rMeta)
		typeName := rMeta.TypeName

		if strings.HasPrefix(typeName, "edge_edge_") {
			t.Errorf("resource type %q stutters with edge_edge_", typeName)
		}
		if typeName == "edge_resource" {
			t.Errorf("provider must not expose generic edge_resource")
		}
		if !wantTypes[typeName] {
			t.Errorf("unexpected resource type %q", typeName)
		}
		if seen[typeName] {
			t.Errorf("duplicate resource type %q", typeName)
		}
		seen[typeName] = true

		var rSchema resource.SchemaResponse
		res.Schema(ctx, resource.SchemaRequest{}, &rSchema)
		if rSchema.Diagnostics.HasError() {
			t.Errorf("%s schema diagnostics: %v", typeName, rSchema.Diagnostics)
			continue
		}
		if rSchema.Schema.Version != 1 {
			t.Errorf("%s schema version = %d, want 1", typeName, rSchema.Schema.Version)
		}

		_, hasSpec := rSchema.Schema.Attributes["spec"]
		if emptySpecTypes[typeName] && hasSpec {
			t.Errorf("%s should not have spec attribute", typeName)
		}
		if !emptySpecTypes[typeName] && !hasSpec {
			t.Errorf("%s missing required spec attribute", typeName)
		}

		_, hasWO := rSchema.Schema.Attributes["private_inputs_wo"]
		_, hasWOVer := rSchema.Schema.Attributes["private_inputs_wo_version"]
		if privateInputTypes[typeName] {
			if !hasWO || !hasWOVer {
				t.Errorf("%s missing Write-Only private_inputs_wo attributes", typeName)
			}
		} else if hasWO || hasWOVer {
			t.Errorf("%s should not expose private_inputs_wo attributes", typeName)
		}

		_, hasHostname := rSchema.Schema.Attributes["hostname"]
		_, hasURL := rSchema.Schema.Attributes["url"]
		if addressOutputTypes[typeName] {
			if !hasHostname || !hasURL {
				t.Errorf("%s missing derived hostname/url outputs", typeName)
			}
		} else if hasHostname || hasURL {
			t.Errorf("%s should not expose derived hostname/url outputs", typeName)
		}

		// Verify matching docs and examples exist on disk.
		suffix := strings.TrimPrefix(typeName, "edge_")
		docPath := filepath.Join("..", "..", "docs", "resources", suffix+".md")
		if _, err := os.Stat(docPath); err != nil {
			t.Errorf("missing documentation file %s: %v", docPath, err)
		}
		exPath := filepath.Join("..", "..", "examples", "resources", typeName, "resource.tf")
		if _, err := os.Stat(exPath); err != nil {
			t.Errorf("missing example file %s: %v", exPath, err)
		}
	}

	if len(seen) != len(wantTypes) {
		t.Fatalf("seen %d resources, want %d", len(seen), len(wantTypes))
	}

	// Verify 1:1 alignment with edgev1 catalog.
	forms := edgeForms()
	if len(forms) != len(edgev1.URLs()) {
		t.Fatalf("edgeForms count = %d, catalog count = %d", len(forms), len(edgev1.URLs()))
	}
	for _, f := range forms {
		wantName, ok := edgev1.TerraformTypeName(f.FormURL())
		if !ok {
			t.Errorf("FormURL %q not in edgev1 catalog", f.FormURL())
		}
		if gotName := "edge_" + f.TypeSuffix(); gotName != wantName {
			t.Errorf("form %s type name = %q, catalog wants %q", f.FormURL(), gotName, wantName)
		}
	}
}

func TestAll18FormsWireRoundTripPartialValidationAndReplaceSemantics(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	ref := func(uid string) map[string]any { return map[string]any{"resourceUid": uid} }
	digest := strings.Repeat("a", 64)
	artifact := map[string]any{"url": "https://artifacts.example.com/pkg.tgz", "sha256": digest}

	richSpecs := map[string]map[string]any{
		edgev1.ModuleWorkerURL:    {},
		edgev1.EdgeKVNamespaceURL: {},
		edgev1.ObjectBucketURL:    {},
		edgev1.SQLiteDatabaseURL:  {},
		edgev1.WorkerBundleURL:    {"artifact": artifact},
		edgev1.StaticAssetBundleURL: {
			"artifact": artifact,
		},
		edgev1.SQLiteMigrationSetURL: {
			"artifact": artifact,
		},
		edgev1.SQLiteMigrationApplicationURL: {
			"database":     ref("db-1"),
			"migrationSet": ref("mig-1"),
		},
		edgev1.WorkerEndpointURL: {
			"worker": ref("worker-1"),
		},
		edgev1.WorkerCronTriggerURL: {
			"worker": ref("worker-1"),
			"cron":   "*/15 * * * *",
		},
		edgev1.WorkerCustomDomainURL: {
			"worker":   ref("worker-1"),
			"hostname": "API.Example.COM.",
		},
		edgev1.ActorNamespaceURL: {
			"worker":    ref("worker-1"),
			"className": "ChatRoom",
		},
		edgev1.DurableWorkflowURL: {
			"worker":    ref("worker-1"),
			"className": "OrderWorkflow",
		},
		edgev1.AtLeastOnceQueueURL: {
			"deliveryDelaySeconds":    30,
			"messageRetentionSeconds": 86400,
		},
		edgev1.QueueConsumerURL: {
			"queue":                  ref("queue-1"),
			"worker":                 ref("worker-1"),
			"maxBatchSize":           25,
			"maxBatchTimeoutSeconds": 10,
			"maxConcurrency":         8,
			"maxRetries":             5,
			"retryDelaySeconds":      60,
			"deadLetterQueue":        ref("queue-dlq"),
		},
		edgev1.WorkerDeploymentURL: {
			"worker": ref("worker-1"),
			"versions": []any{
				map[string]any{"workerVersion": ref("ver-2"), "weight": 2500},
				map[string]any{"workerVersion": ref("ver-1"), "weight": 7500},
			},
		},
		edgev1.ContainerURL: {
			"image":                 "ghcr.io/example/backend:1.0.0@sha256:" + digest,
			"httpPort":              8080,
			"healthPath":            "/healthz",
			"workloadRevision":      "rev-1",
			"environment":           map[string]any{"LOG_LEVEL": "debug"},
			"requiredSensitiveVars": []any{"DB_URL", "API_KEY"},
			"outboundInternet":      true,
		},
		edgev1.WorkerVersionURL: {
			"worker":                ref("worker-1"),
			"bundle":                ref("bundle-1"),
			"handlers":              []any{"scheduled", "fetch", "queue"},
			"vars":                  map[string]any{"APP_ENV": "prod", "RETRIES": 3, "NESTED": map[string]any{"OK": true}},
			"requiredSensitiveVars": []any{"SECRET_B", "SECRET_A"},
			"kvBindings":            []any{map[string]any{"name": "CACHE", "resource": ref("kv-1")}},
			"bucketBindings":        []any{map[string]any{"name": "UPLOADS", "resource": ref("bucket-1")}},
			"sqliteBindings":        []any{map[string]any{"name": "DB", "resource": ref("db-1")}},
			"queueProducerBindings": []any{map[string]any{"name": "JOBS", "resource": ref("queue-1")}},
			"serviceBindings":       []any{map[string]any{"name": "AUTH", "resource": ref("worker-2")}},
			"actorBindings":         []any{map[string]any{"name": "ROOMS", "resource": ref("actor-1")}},
			"workflowBindings":      []any{map[string]any{"name": "FLOW", "resource": ref("wf-1")}},
			"containerBindings":     []any{map[string]any{"name": "API", "resource": ref("ctr-1")}},
			"assets": map[string]any{
				"bundle":           ref("assets-1"),
				"runWorkerFirst":   true,
				"notFoundHandling": "single_page_application",
			},
		},
	}

	forms := edgeForms()
	for _, f := range forms {
		f := f
		t.Run("edge_"+f.TypeSuffix(), func(t *testing.T) {
			t.Parallel()
			input, ok := richSpecs[f.FormURL()]
			if !ok {
				t.Fatalf("missing test fixture for %s", f.FormURL())
			}

			wantNormalized, err := edgev1.NormalizeSpec(f.FormURL(), input)
			if err != nil {
				t.Fatalf("edgev1.NormalizeSpec failed: %v", err)
			}

			stateVal, err := f.WireToState(ctx, input)
			if err != nil {
				t.Fatalf("WireToState failed: %v", err)
			}
			gotWire, err := f.PlanToWire(ctx, stateVal)
			if err != nil {
				t.Fatalf("PlanToWire failed: %v", err)
			}
			if !tfprovider.JSONEqual(gotWire, wantNormalized) {
				t.Fatalf("wire round-trip mismatch:\ngot:  %#v\nwant: %#v", gotWire, wantNormalized)
			}

			if err := f.ValidateCreate(gotWire); err != nil {
				t.Fatalf("ValidateCreate failed: %v", err)
			}
			if err := f.ValidateUpdate(gotWire, gotWire); err != nil {
				t.Fatalf("ValidateUpdate(unchanged) failed: %v", err)
			}
			if err := f.ValidatePartial(ctx, stateVal); err != nil {
				t.Fatalf("ValidatePartial(known) failed: %v", err)
			}

			// Verify every spec attribute maps to the exact wire key and replace flag.
			for attrName := range f.SpecAttributes() {
				wireKey := f.WireKeyForAttr(attrName)
				if attrName == "vars_json" && wireKey != "vars" {
					t.Errorf("WireKeyForAttr(vars_json) = %q, want vars", wireKey)
				}
				if got, want := f.FieldRequiresReplace(wireKey), edgev1.SpecFieldRequiresReplace(f.FormURL(), wireKey); got != want {
					t.Errorf("FieldRequiresReplace(%q) = %v, want %v", wireKey, got, want)
				}
			}
		})
	}
}

func TestValidatePartialWithUnknownReferences(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	formBySuffix := map[string]tfprovider.TypedForm{}
	for _, f := range edgeForms() {
		formBySuffix[f.TypeSuffix()] = f
	}

	unknownRefType := types.ObjectType{AttrTypes: map[string]attr.Type{"resource_uid": types.StringType}}
	unknownRef := types.ObjectValueMust(unknownRefType.AttrTypes, map[string]attr.Value{
		"resource_uid": types.StringUnknown(),
	})

	// WorkerCronTrigger: valid cron with unknown worker passes; invalid cron fails.
	cronForm := formBySuffix["worker_cron_trigger"]
	cronAttrs := cronForm.SpecAttributes()
	cronAttrTypes := map[string]attr.Type{
		"worker": cronAttrs["worker"].GetType(),
		"cron":   cronAttrs["cron"].GetType(),
	}
	validCronObj := types.ObjectValueMust(cronAttrTypes, map[string]attr.Value{
		"worker": unknownRef,
		"cron":   types.StringValue("*/5 * * * *"),
	})
	if err := cronForm.ValidatePartial(ctx, validCronObj); err != nil {
		t.Fatalf("ValidatePartial rejected valid cron with unknown worker: %v", err)
	}
	badCronObj := types.ObjectValueMust(cronAttrTypes, map[string]attr.Value{
		"worker": unknownRef,
		"cron":   types.StringValue("not-a-cron"),
	})
	if err := cronForm.ValidatePartial(ctx, badCronObj); err == nil {
		t.Fatalf("ValidatePartial accepted invalid cron with unknown worker")
	}

	// WorkerCustomDomain: uppercase trailing dot with unknown worker passes; invalid host fails.
	domainForm := formBySuffix["worker_custom_domain"]
	domainAttrs := domainForm.SpecAttributes()
	domainAttrTypes := map[string]attr.Type{
		"worker":   domainAttrs["worker"].GetType(),
		"hostname": domainAttrs["hostname"].GetType(),
	}
	validDomainObj := types.ObjectValueMust(domainAttrTypes, map[string]attr.Value{
		"worker":   unknownRef,
		"hostname": hostnameSemanticStringValue{StringValue: types.StringValue("API.Example.COM.")},
	})
	if err := domainForm.ValidatePartial(ctx, validDomainObj); err != nil {
		t.Fatalf("ValidatePartial rejected valid hostname with unknown worker: %v", err)
	}
	badDomainObj := types.ObjectValueMust(domainAttrTypes, map[string]attr.Value{
		"worker":   unknownRef,
		"hostname": hostnameSemanticStringValue{StringValue: types.StringValue("127.0.0.1")},
	})
	if err := domainForm.ValidatePartial(ctx, badDomainObj); err == nil {
		t.Fatalf("ValidatePartial accepted IPv4 literal hostname")
	}
}

func TestDerivedAddressOutputsValidationAndExtraction(t *testing.T) {
	t.Parallel()

	for _, suffix := range []string{"worker_endpoint", "worker_custom_domain"} {
		t.Run(suffix, func(t *testing.T) {
			var form tfprovider.TypedForm
			for _, f := range edgeForms() {
				if f.TypeSuffix() == suffix {
					form = f
					break
				}
			}
			if form == nil {
				t.Fatalf("missing form %s", suffix)
			}
			outputs := form.DerivedOutputs()
			if len(outputs) != 2 {
				t.Fatalf("DerivedOutputs len = %d, want 2", len(outputs))
			}

			// Empty output -> valid, extracts null.
			emptyRes := hostv1.Resource{Output: map[string]any{}}
			for _, out := range outputs {
				if err := out.Validate(emptyRes); err != nil {
					t.Fatalf("Validate(empty) error: %v", err)
				}
				if !out.Extract(emptyRes).IsNull() {
					t.Errorf("Extract(empty) for %s should be null", out.Name)
				}
			}

			// Valid canonical output -> valid, extracts exact strings.
			validRes := hostv1.Resource{Output: map[string]any{
				"hostname": "api.example.com",
				"url":      "https://api.example.com/",
			}}
			got := map[string]string{}
			for _, out := range outputs {
				if err := out.Validate(validRes); err != nil {
					t.Fatalf("Validate(valid) error: %v", err)
				}
				got[out.Name] = out.Extract(validRes).(types.String).ValueString()
			}
			if got["hostname"] != "api.example.com" || got["url"] != "https://api.example.com/" {
				t.Fatalf("extracted derived outputs = %+v", got)
			}

			// Invalid outputs MUST be rejected.
			invalidOutputs := []map[string]any{
				{"hostname": "api.example.com"},
				{"url": "https://api.example.com/"},
				{"hostname": "API.example.com", "url": "https://API.example.com/"},
				{"hostname": "api.example.com.", "url": "https://api.example.com./"},
				{"hostname": "api.example.com", "url": "https://api.example.com"},
				{"hostname": "api.example.com", "url": "http://api.example.com/"},
				{"hostname": "api.example.com", "url": "https://other.example.com/"},
				{"hostname": "127.0.0.1", "url": "https://127.0.0.1/"},
			}
			for _, bad := range invalidOutputs {
				if err := outputs[0].Validate(hostv1.Resource{Output: bad}); err == nil {
					t.Errorf("Validate unexpectedly accepted invalid output %+v", bad)
				}
			}
		})
	}
}

func TestHostnameSemanticEqualityAndPlanModifier(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	a := hostnameSemanticStringValue{StringValue: types.StringValue("API.Example.COM.")}
	b := hostnameSemanticStringValue{StringValue: types.StringValue("api.example.com")}
	c := hostnameSemanticStringValue{StringValue: types.StringValue("other.example.com")}

	eq, diags := a.StringSemanticEquals(ctx, b)
	if diags.HasError() || !eq {
		t.Fatalf("expected semantic equality for %q == %q, got (%v, %v)", a.ValueString(), b.ValueString(), eq, diags)
	}
	eq, diags = a.StringSemanticEquals(ctx, c)
	if diags.HasError() || eq {
		t.Fatalf("expected semantic inequality for %q != %q, got (%v, %v)", a.ValueString(), c.ValueString(), eq, diags)
	}

	var resp planmodifier.StringResponse
	resp.PlanValue = types.StringValue("api.example.com")
	hostnameSemanticPlanModifier{}.PlanModifyString(ctx, planmodifier.StringRequest{
		StateValue: types.StringValue("API.Example.COM."),
		PlanValue:  types.StringValue("api.example.com"),
	}, &resp)
	if resp.PlanValue.ValueString() != "API.Example.COM." {
		t.Fatalf("PlanModifyString = %q, want preserved state %q", resp.PlanValue.ValueString(), "API.Example.COM.")
	}

	// Different hostname must NOT be overwritten by prior state.
	resp2 := planmodifier.StringResponse{PlanValue: types.StringValue("other.example.com")}
	hostnameSemanticPlanModifier{}.PlanModifyString(ctx, planmodifier.StringRequest{
		StateValue: types.StringValue("API.Example.COM."),
		PlanValue:  types.StringValue("other.example.com"),
	}, &resp2)
	if resp2.PlanValue.ValueString() != "other.example.com" {
		t.Fatalf("PlanModifyString overwrote distinct hostname: got %q", resp2.PlanValue.ValueString())
	}
}

func TestVarsJSONSemanticEqualityAndPlanModifier(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	var wv tfprovider.TypedForm
	for _, f := range edgeForms() {
		if f.TypeSuffix() == "worker_version" {
			wv = f
			break
		}
	}
	varsAttr, ok := wv.SpecAttributes()["vars_json"].(schema.StringAttribute)
	if !ok {
		t.Fatalf("vars_json attribute missing or wrong type")
	}
	if varsAttr.CustomType == nil || len(varsAttr.PlanModifiers) == 0 {
		t.Fatalf("vars_json must configure CustomType and JSONSemanticPlanModifier")
	}

	left, diags := varsAttr.CustomType.ValueFromString(ctx, types.StringValue(`{"B": 2, "A": 1.0}`))
	if diags.HasError() {
		t.Fatal(diags)
	}
	right, diags := varsAttr.CustomType.ValueFromString(ctx, types.StringValue(`{"A":1,"B":2}`))
	if diags.HasError() {
		t.Fatal(diags)
	}
	semLeft := left.(tfprovider.JSONSemanticStringValue)
	eq, diags := semLeft.StringSemanticEquals(ctx, right)
	if diags.HasError() || !eq {
		t.Fatalf("expected vars_json semantic equality, got (%v, %v)", eq, diags)
	}

	resp := planmodifier.StringResponse{PlanValue: types.StringValue(`{"A":1,"B":2}`)}
	varsAttr.PlanModifiers[0].PlanModifyString(ctx, planmodifier.StringRequest{
		StateValue: types.StringValue(`{"B": 2, "A": 1.0}`),
		PlanValue:  types.StringValue(`{"A":1,"B":2}`),
	}, &resp)
	if resp.PlanValue.ValueString() != `{"B": 2, "A": 1.0}` {
		t.Fatalf("vars_json plan modifier did not preserve state spelling: got %q", resp.PlanValue.ValueString())
	}
}

func TestPrivateInputsPolicies(t *testing.T) {
	t.Parallel()

	for _, f := range edgeForms() {
		policy := f.PrivateInputs()
		switch f.FormURL() {
		case edgev1.WorkerVersionURL:
			if !policy.Supported || !policy.ReplaceOnChange {
				t.Errorf("WorkerVersion policy = %+v, want Supported=true ReplaceOnChange=true", policy)
			}
		case edgev1.ContainerURL:
			if !policy.Supported || policy.ReplaceOnChange {
				t.Errorf("Container policy = %+v, want Supported=true ReplaceOnChange=false", policy)
			}
		default:
			if policy.Supported {
				t.Errorf("%s unexpectedly supports private inputs", f.TypeSuffix())
			}
			continue
		}

		keys, err := policy.RequiredKeys(map[string]any{"requiredSensitiveVars": []any{"A_SECRET", "B_SECRET"}})
		if err != nil || !slices.Equal(keys, []string{"A_SECRET", "B_SECRET"}) {
			t.Fatalf("%s RequiredKeys = (%v, %v)", f.TypeSuffix(), keys, err)
		}
		if err := policy.Validate(map[string]any{"requiredSensitiveVars": []any{"A_SECRET"}}, map[string]string{"A_SECRET": "ok"}); err != nil {
			t.Errorf("%s Validate(valid) failed: %v", f.TypeSuffix(), err)
		}
		if err := policy.Validate(map[string]any{"requiredSensitiveVars": []any{"A_SECRET"}}, map[string]string{"A_SECRET": ""}); err == nil {
			t.Errorf("%s Validate accepted empty secret value", f.TypeSuffix())
		}
		if err := policy.Validate(map[string]any{"requiredSensitiveVars": []any{"A_SECRET"}}, map[string]string{"A_SECRET": "bad\x00val"}); err == nil {
			t.Errorf("%s Validate accepted NUL byte in secret value", f.TypeSuffix())
		}
	}
}
