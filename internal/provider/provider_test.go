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
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/takos-inc/takoform-provider-sdk-go/hostv1"
	"github.com/takos-inc/takoform-provider-sdk-go/tfprovider"

	"github.com/takos-inc/terraform-provider-edge/internal/edgev2"
)

func TestProviderSurfaceIsExact11EdgeForms(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	p := New("2.0.0-test")()

	var metaResp fwprovider.MetadataResponse
	p.Metadata(ctx, fwprovider.MetadataRequest{}, &metaResp)
	if metaResp.TypeName != "edge" {
		t.Fatalf("TypeName = %q, want %q", metaResp.TypeName, "edge")
	}
	if metaResp.Version != "2.0.0-test" {
		t.Fatalf("Version = %q, want %q", metaResp.Version, "2.0.0-test")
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
	if len(resources) != 11 {
		t.Fatalf("Resources count = %d, want 11", len(resources))
	}

	wantTypes := map[string]bool{
		"edge_worker":           true,
		"edge_custom_domain":    true,
		"edge_sqlite_database":  true,
		"edge_sqlite_migration": true,
		"edge_kv_namespace":     true,
		"edge_object_bucket":    true,
		"edge_queue":            true,
		"edge_queue_consumer":   true,
		"edge_cron_trigger":     true,
		"edge_actor_namespace":  true,
		"edge_container":        true,
	}
	emptySpecTypes := map[string]bool{
		"edge_kv_namespace": true,
	}
	privateInputTypes := map[string]bool{
		"edge_worker":    true,
		"edge_container": true,
	}
	addressOutputTypes := map[string]bool{
		"edge_worker":        true,
		"edge_custom_domain": true,
	}
	urlOnlyOutputTypes := map[string]bool{
		"edge_container": true,
	}

	seen := map[string]bool{}
	for _, factory := range resources {
		res := factory()
		var rMeta resource.MetadataResponse
		res.Metadata(ctx, resource.MetadataRequest{}, &rMeta)
		typeName := rMeta.TypeName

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
		} else if urlOnlyOutputTypes[typeName] {
			if hasHostname || !hasURL {
				t.Errorf("%s should expose derived url output without hostname", typeName)
			}
		} else if hasHostname || hasURL {
			t.Errorf("%s should not expose derived hostname/url outputs", typeName)
		}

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

	forms := edgeForms()
	if len(forms) != len(edgev2.URLs()) {
		t.Fatalf("edgeForms count = %d, catalog count = %d", len(forms), len(edgev2.URLs()))
	}
	for _, f := range forms {
		wantName, ok := edgev2.TerraformTypeName(f.FormURL())
		if !ok {
			t.Errorf("FormURL %q not in edgev2 catalog", f.FormURL())
		}
		if gotName := "edge_" + f.TypeSuffix(); gotName != wantName {
			t.Errorf("form %s type name = %q, catalog wants %q", f.FormURL(), gotName, wantName)
		}
	}
}

func TestAll11FormsWireRoundTripPartialValidationAndReplaceSemantics(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	ref := func(uid string) map[string]any { return map[string]any{"resourceUid": uid} }
	digest := strings.Repeat("a", 64)
	manifest := map[string]any{"url": "https://artifacts.example.com/manifest.json", "sha256": digest}

	richSpecs := map[string]map[string]any{
		edgev2.KVNamespaceURL:    {},
		edgev2.SQLiteDatabaseURL: {"locationHint": "wnam"},
		edgev2.ObjectBucketURL:   {"locationHint": "enam"},
		edgev2.SQLiteMigrationURL: {
			"database":    ref("db-1"),
			"manifest":    manifest,
			"ledgerTable": "_app_migrations",
		},
		edgev2.QueueURL: {
			"messageRetentionSeconds": 604800,
		},
		edgev2.QueueConsumerURL: {
			"queue":                  ref("queue-1"),
			"worker":                 ref("worker-1"),
			"deadLetterQueue":        ref("queue-dlq"),
			"maxBatchSize":           25,
			"maxBatchTimeoutSeconds": 10,
			"maxRetries":             5,
			"retryDelaySeconds":      60,
			"maxConcurrency":         8,
		},
		edgev2.CronTriggerURL: {
			"worker": ref("worker-1"),
			"cron":   "*/15 * * * *",
		},
		edgev2.ActorNamespaceURL: {
			"className": "ChatRoom",
		},
		edgev2.CustomDomainURL: {
			"hostname":      "API.Example.COM",
			"target":        ref("worker-1"),
			"tlsMinVersion": "1.3",
		},
		edgev2.WorkerURL: {
			"compatibilityDate":  "2026-12-01",
			"compatibilityFlags": []any{"nodejs_compat", "enable_request_signal"},
			"code":               map[string]any{"manifest": manifest},
			"assets": map[string]any{
				"manifest":         manifest,
				"binding":          "ASSETS",
				"runWorkerFirst":   true,
				"htmlHandling":     "drop-trailing-slash",
				"notFoundHandling": "single-page-application",
			},
			"vars":            map[string]any{"APP_ENV": "production"},
			"requiredSecrets": []any{"SECRET_B", "SECRET_A"},
			"bindings": map[string]any{
				"sqlite":       map[string]any{"DB": ref("db-1")},
				"kv":           map[string]any{"CACHE": ref("kv-1")},
				"buckets":      map[string]any{"UPLOADS": ref("bkt-1")},
				"queues":       map[string]any{"JOBS": ref("q-1")},
				"actors":       map[string]any{"ROOMS": ref("act-1")},
				"actorClients": map[string]any{"OTHER_ROOMS": ref("act-2")},
				"services":     map[string]any{"BACKEND": ref("ctr-1")},
			},
		},
		edgev2.ContainerURL: {
			"image":    "ghcr.io/example/backend@sha256:" + digest,
			"exposure": "public",
			"port":     8080,
			"cpu":      0.5,
			"memoryMb": 1024,
			"diskMb":   2048,
			"healthCheck": map[string]any{
				"path":                  "/healthz",
				"timeoutSeconds":        10,
				"startupTimeoutSeconds": 90,
			},
			"scaling": map[string]any{
				"minInstances": 0,
				"maxInstances": 4,
			},
			"shutdownGraceSeconds": 45,
			"ephemeralInstance":    true,
			"egress":               "allowlist",
			"egressAllowlist":      []any{"api.stripe.com", "1.1.1.1"},
			"env":                  map[string]any{"NODE_ENV": "production"},
			"requiredSecrets":      []any{"DATABASE_URL"},
			"registryAuthSecret":   "REGISTRY_AUTH",
		},
	}

	for _, f := range edgeForms() {
		f := f
		t.Run("edge_"+f.TypeSuffix(), func(t *testing.T) {
			t.Parallel()
			input, ok := richSpecs[f.FormURL()]
			if !ok {
				t.Fatalf("missing test fixture for %s", f.FormURL())
			}

			wantNormalized, err := edgev2.NormalizeSpec(f.FormURL(), input)
			if err != nil {
				t.Fatalf("edgev2.NormalizeSpec failed: %v", err)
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
			if edgev2.SupportsUpdate(f.FormURL()) {
				if err := f.ValidateUpdate(gotWire, gotWire); err != nil {
					t.Fatalf("ValidateUpdate(unchanged) failed: %v", err)
				}
			}
			if err := f.ValidatePartial(ctx, stateVal); err != nil {
				t.Fatalf("ValidatePartial(known) failed: %v", err)
			}

			for attrName := range f.SpecAttributes() {
				wireKey := f.WireKeyForAttr(attrName)
				if got, want := f.FieldRequiresReplace(wireKey), edgev2.SpecFieldRequiresReplace(f.FormURL(), wireKey); got != want {
					t.Errorf("FieldRequiresReplace(%q) = %v, want %v", wireKey, got, want)
				}
			}
		})
	}
}

func TestDerivedOutputsValidationAndExtraction(t *testing.T) {
	t.Parallel()

	formBySuffix := map[string]tfprovider.TypedForm{}
	for _, f := range edgeForms() {
		formBySuffix[f.TypeSuffix()] = f
	}

	for _, suffix := range []string{"worker", "custom_domain"} {
		outputs := formBySuffix[suffix].DerivedOutputs()
		if len(outputs) != 2 {
			t.Fatalf("%s DerivedOutputs len = %d, want 2", suffix, len(outputs))
		}
		for _, urlStr := range []string{"https://api.example.com", "https://api.example.com/"} {
			res := hostv1.Resource{Output: map[string]any{"hostname": "api.example.com", "url": urlStr}}
			if err := outputs[0].Validate(res); err != nil {
				t.Fatalf("%s Validate(%q) error: %v", suffix, urlStr, err)
			}
		}
		for _, bad := range []map[string]any{
			{"hostname": "api.example.com"},
			{"hostname": "API.example.com", "url": "https://API.example.com"},
			{"hostname": "api.example.com.", "url": "https://api.example.com."},
			{"hostname": "api.local", "url": "https://api.local"},
			{"hostname": "api.example.com", "url": "http://api.example.com"},
		} {
			if err := outputs[0].Validate(hostv1.Resource{Output: bad}); err == nil {
				t.Errorf("%s accepted invalid address output %+v", suffix, bad)
			}
		}
	}

	ctrURLOut := formBySuffix["container"].DerivedOutputs()[0]
	pubRes := hostv1.Resource{
		Spec:      map[string]any{"exposure": "public"},
		Confirmed: &hostv1.ConfirmedState{Generation: 1, Spec: map[string]any{"exposure": "public"}},
		Output:    map[string]any{"containerId": "ctr_1", "url": "https://ctr-1.apps.example.com"},
	}
	if err := ctrURLOut.Validate(pubRes); err != nil {
		t.Fatalf("Container public Validate error: %v", err)
	}
	if got := ctrURLOut.Extract(pubRes).(types.String).ValueString(); got != "https://ctr-1.apps.example.com" {
		t.Fatalf("Container Extract = %q", got)
	}

	privRes := hostv1.Resource{
		Spec:      map[string]any{"exposure": "private"},
		Confirmed: &hostv1.ConfirmedState{Generation: 1, Spec: map[string]any{"exposure": "private"}},
		Output:    map[string]any{"containerId": "ctr_2"},
	}
	if err := ctrURLOut.Validate(privRes); err != nil {
		t.Fatalf("Container private Validate error: %v", err)
	}
	if !ctrURLOut.Extract(privRes).IsNull() {
		t.Fatal("Container private Extract should be null")
	}

	// Private container exposing url must fail; confirmed public missing url must fail.
	if err := ctrURLOut.Validate(hostv1.Resource{
		Spec:      map[string]any{"exposure": "private"},
		Confirmed: &hostv1.ConfirmedState{Generation: 1, Spec: map[string]any{"exposure": "private"}},
		Output:    map[string]any{"url": "https://leak.example.com"},
	}); err == nil {
		t.Fatal("private Container accepted output.url")
	}
	if err := ctrURLOut.Validate(hostv1.Resource{
		Spec:      map[string]any{"exposure": "public"},
		Confirmed: &hostv1.ConfirmedState{Generation: 1, Spec: map[string]any{"exposure": "public"}},
		Output:    map[string]any{"containerId": "ctr_1"},
	}); err == nil {
		t.Fatal("confirmed public Container accepted missing output.url")
	}
}

func TestHostnameSemanticEqualityAndPlanModifier(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	a := hostnameSemanticStringValue{StringValue: types.StringValue("API.Example.COM")}
	b := hostnameSemanticStringValue{StringValue: types.StringValue("api.example.com")}
	c := hostnameSemanticStringValue{StringValue: types.StringValue("other.example.com")}

	eq, diags := a.StringSemanticEquals(ctx, b)
	if diags.HasError() || !eq {
		t.Fatalf("expected case-insensitive semantic equality, got (%v, %v)", eq, diags)
	}
	eq, diags = a.StringSemanticEquals(ctx, c)
	if diags.HasError() || eq {
		t.Fatalf("expected semantic inequality, got (%v, %v)", eq, diags)
	}

	var resp planmodifier.StringResponse
	resp.PlanValue = types.StringValue("api.example.com")
	hostnameSemanticPlanModifier{}.PlanModifyString(ctx, planmodifier.StringRequest{
		StateValue: types.StringValue("API.Example.COM"),
		PlanValue:  types.StringValue("api.example.com"),
	}, &resp)
	if resp.PlanValue.ValueString() != "API.Example.COM" {
		t.Fatalf("PlanModifyString = %q, want preserved state %q", resp.PlanValue.ValueString(), "API.Example.COM")
	}
}

func TestPrivateInputsPoliciesInPlace(t *testing.T) {
	t.Parallel()
	for _, f := range edgeForms() {
		policy := f.PrivateInputs()
		switch f.FormURL() {
		case edgev2.WorkerURL, edgev2.ContainerURL:
			if !policy.Supported || policy.ReplaceOnChange {
				t.Errorf("%s policy = %+v, want Supported=true ReplaceOnChange=false", f.TypeSuffix(), policy)
			}
		default:
			if policy.Supported {
				t.Errorf("%s unexpectedly supports private inputs", f.TypeSuffix())
			}
			continue
		}
		keys, err := policy.RequiredKeys(map[string]any{"requiredSecrets": []any{"B_KEY", "A_KEY"}})
		if err != nil || !slices.Equal(keys, []string{"A_KEY", "B_KEY"}) {
			t.Fatalf("%s RequiredKeys = (%v, %v)", f.TypeSuffix(), keys, err)
		}
	}
}

func TestValidatePartialWithUnknownValues(t *testing.T) {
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

	domainForm := formBySuffix["custom_domain"]
	domainAttrs := domainForm.SpecAttributes()
	domainAttrTypes := map[string]attr.Type{
		"hostname":        domainAttrs["hostname"].GetType(),
		"target":          domainAttrs["target"].GetType(),
		"tls_min_version": domainAttrs["tls_min_version"].GetType(),
	}
	validDom := types.ObjectValueMust(domainAttrTypes, map[string]attr.Value{
		"hostname":        hostnameSemanticStringValue{StringValue: types.StringValue("API.Example.COM")},
		"target":          unknownRef,
		"tls_min_version": types.StringValue("1.3"),
	})
	if err := domainForm.ValidatePartial(ctx, validDom); err != nil {
		t.Fatalf("ValidatePartial(CustomDomain) rejected valid partial spec: %v", err)
	}
	badDom := types.ObjectValueMust(domainAttrTypes, map[string]attr.Value{
		"hostname":        hostnameSemanticStringValue{StringValue: types.StringValue("bad.local")},
		"target":          unknownRef,
		"tls_min_version": types.StringValue("1.2"),
	})
	if err := domainForm.ValidatePartial(ctx, badDom); err == nil {
		t.Fatal("ValidatePartial(CustomDomain) accepted .local hostname")
	}
}
