package edgev2

import (
	"slices"
	"strings"
	"testing"
)

func TestCatalogSurface11FormsAnd9Meters(t *testing.T) {
	t.Parallel()
	if got := len(URLs()); got != 11 {
		t.Fatalf("URLs len = %d, want 11", got)
	}
	if got := len(MeterURLs()); got != 9 {
		t.Fatalf("MeterURLs len = %d, want 9", got)
	}
	wantMeters := []string{
		"https://edge.forms.takoform.com/meters/edge-requests/2.0.0",
		"https://edge.forms.takoform.com/meters/compute-cpu-ms/2.0.0",
		"https://edge.forms.takoform.com/meters/container-milli-vcpu-seconds/2.0.0",
		"https://edge.forms.takoform.com/meters/container-memory-mib-seconds/2.0.0",
		"https://edge.forms.takoform.com/meters/actor-active-mib-seconds/2.0.0",
		"https://edge.forms.takoform.com/meters/storage-byte-seconds/2.0.0",
		"https://edge.forms.takoform.com/meters/storage-reads/2.0.0",
		"https://edge.forms.takoform.com/meters/storage-writes/2.0.0",
		"https://edge.forms.takoform.com/meters/egress-bytes/2.0.0",
	}
	if !slices.Equal(MeterURLs(), wantMeters) {
		t.Fatalf("MeterURLs = %v, want %v", MeterURLs(), wantMeters)
	}
	for _, m := range wantMeters {
		if !IsMeterURL(m) {
			t.Errorf("IsMeterURL(%q) = false", m)
		}
	}
	for _, u := range URLs() {
		kind, ok := KindForURL(u)
		if !ok {
			t.Fatalf("KindForURL(%q) not found", u)
		}
		roundTrip, ok := URLForKind(kind)
		if !ok || roundTrip != u {
			t.Fatalf("URLForKind(%q) = %q, want %q", kind, roundTrip, u)
		}
		tfType, ok := TerraformTypeName(u)
		if !ok || !strings.HasPrefix(tfType, "edge_") {
			t.Fatalf("TerraformTypeName(%q) = %q (%v)", u, tfType, ok)
		}
		suffix, ok := TerraformTypeSuffix(u)
		if !ok || "edge_"+suffix != tfType {
			t.Fatalf("TerraformTypeSuffix(%q) = %q (%v)", u, suffix, ok)
		}
	}
}

func TestWorkerNormalizationValidationAndReferences(t *testing.T) {
	t.Parallel()
	digest := strings.Repeat("a", 64)
	ref := func(uid string) map[string]any { return map[string]any{"resourceUid": uid} }
	manifest := map[string]any{"url": "https://cdn.example.com/v2/manifest.json", "sha256": digest}

	spec := map[string]any{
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
		"requiredSecrets": []any{"Z_SECRET", "A_SECRET"},
		"bindings": map[string]any{
			"sqlite":       map[string]any{"DB": ref("db-1")},
			"kv":           map[string]any{"CACHE": ref("kv-1")},
			"buckets":      map[string]any{"FILES": ref("bkt-1")},
			"queues":       map[string]any{"JOBS": ref("q-1")},
			"actors":       map[string]any{"ROOMS": ref("act-1")},
			"actorClients": map[string]any{"OTHER_ROOMS": ref("act-2")},
			"services":     map[string]any{"API": ref("ctr-1")},
		},
	}

	norm, err := NormalizeSpec(WorkerURL, spec)
	if err != nil {
		t.Fatalf("NormalizeSpec(Worker) failed: %v", err)
	}
	if got := norm["compatibilityFlags"].([]any); !slices.Equal(got, []any{"enable_request_signal", "nodejs_compat"}) {
		t.Fatalf("compatibilityFlags not sorted: %v", got)
	}
	if got := norm["requiredSecrets"].([]any); !slices.Equal(got, []any{"A_SECRET", "Z_SECRET"}) {
		t.Fatalf("requiredSecrets not sorted: %v", got)
	}

	refs, err := ExtractReferences(WorkerURL, spec)
	if err != nil {
		t.Fatalf("ExtractReferences(Worker) failed: %v", err)
	}
	if len(refs) != 7 {
		t.Fatalf("ExtractReferences len = %d, want 7 (%+v)", len(refs), refs)
	}

	// Pure static Worker (no code, assets only) succeeds.
	staticSpec := map[string]any{
		"compatibilityDate": "2026-12-01",
		"assets": map[string]any{
			"manifest":         manifest,
			"notFoundHandling": "404-page",
		},
	}
	normStatic, err := NormalizeSpec(WorkerURL, staticSpec)
	if err != nil {
		t.Fatalf("static Worker failed: %v", err)
	}
	assetsOut := normStatic["assets"].(map[string]any)
	if assetsOut["htmlHandling"] != "auto-trailing-slash" || assetsOut["runWorkerFirst"] != false {
		t.Fatalf("static Worker defaults unexpected: %+v", assetsOut)
	}

	// Empty bindings object and empty binding categories are omitted during normalization.
	normEmptyBindings, err := NormalizeSpec(WorkerURL, map[string]any{
		"compatibilityDate": "2026-12-01",
		"assets":            map[string]any{"manifest": manifest},
		"bindings":          map[string]any{"kv": map[string]any{}},
	})
	if err != nil {
		t.Fatalf("static Worker with empty bindings failed: %v", err)
	}
	if _, hasBindings := normEmptyBindings["bindings"]; hasBindings {
		t.Fatalf("empty bindings should be omitted from normalized Worker spec: %+v", normEmptyBindings)
	}
	if reqSecrets, ok := normEmptyBindings["requiredSecrets"].([]any); !ok || len(reqSecrets) != 0 {
		t.Fatalf("omitted Worker requiredSecrets should materialize to []: %+v", normEmptyBindings["requiredSecrets"])
	}

	// SQLiteDatabase & ObjectBucket locationHint accepts [A-Za-z0-9_-]{1,32} and rejects dots.
	for _, formURL := range []string{SQLiteDatabaseURL, ObjectBucketURL} {
		if norm, err := NormalizeSpec(formURL, map[string]any{"locationHint": "us_east-1"}); err != nil || norm["locationHint"] != "us_east-1" {
			t.Fatalf("NormalizeSpec(%s, valid locationHint) = %+v, %v", formURL, norm, err)
		}
		for _, badHint := range []string{"us.east", "a.b", "", strings.Repeat("a", 33), "us/east"} {
			if _, err := NormalizeSpec(formURL, map[string]any{"locationHint": badHint}); err == nil {
				t.Errorf("NormalizeSpec(%s) unexpectedly accepted locationHint %q", formURL, badHint)
			}
		}
	}

	// Unexpected null values on optional wire fields must be rejected.
	nullSpecs := []struct {
		formURL string
		spec    map[string]any
	}{
		{SQLiteDatabaseURL, map[string]any{"locationHint": nil}},
		{ObjectBucketURL, map[string]any{"locationHint": nil}},
		{SQLiteMigrationURL, map[string]any{"database": ref("db-1"), "manifest": manifest, "ledgerTable": nil}},
		{CustomDomainURL, map[string]any{"hostname": "api.example.com", "target": ref("wrk-1"), "tlsMinVersion": nil}},
		{QueueURL, map[string]any{"messageRetentionSeconds": nil}},
		{QueueConsumerURL, map[string]any{"queue": ref("q-1"), "worker": ref("wrk-1"), "deadLetterQueue": nil}},
		{QueueConsumerURL, map[string]any{"queue": ref("q-1"), "worker": ref("wrk-1"), "maxRetries": nil}},
		{QueueConsumerURL, map[string]any{"queue": ref("q-1"), "worker": ref("wrk-1"), "maxConcurrency": nil}},
		{WorkerURL, map[string]any{"compatibilityDate": "2026-12-01", "code": nil, "assets": map[string]any{"manifest": manifest}}},
		{WorkerURL, map[string]any{"compatibilityDate": "2026-12-01", "code": map[string]any{"manifest": manifest}, "assets": nil}},
		{WorkerURL, map[string]any{"compatibilityDate": "2026-12-01", "code": map[string]any{"manifest": manifest}, "assets": map[string]any{"manifest": manifest, "binding": nil}}},
		{WorkerURL, map[string]any{"compatibilityDate": "2026-12-01", "code": map[string]any{"manifest": manifest}, "vars": nil}},
		{WorkerURL, map[string]any{"compatibilityDate": "2026-12-01", "code": map[string]any{"manifest": manifest}, "bindings": nil}},
		{WorkerURL, map[string]any{"compatibilityDate": "2026-12-01", "code": map[string]any{"manifest": manifest}, "bindings": map[string]any{"kv": nil}}},
	}
	for i, tc := range nullSpecs {
		if _, err := NormalizeSpec(tc.formURL, tc.spec); err == nil {
			t.Errorf("nullSpecs[%d] (%s) unexpectedly passed NormalizeSpec: %+v", i, tc.formURL, tc.spec)
		}
		if err := ValidatePartialSpec(tc.formURL, tc.spec); err == nil {
			t.Errorf("nullSpecs[%d] (%s) unexpectedly passed ValidatePartialSpec: %+v", i, tc.formURL, tc.spec)
		}
	}

	// Negative Worker cases.
	badSpecs := []map[string]any{
		{"compatibilityDate": "2026-12-01"},
		{"compatibilityDate": "2026-02-30", "code": map[string]any{"manifest": manifest}},
		{"compatibilityDate": "2026-12-01", "code": map[string]any{"manifest": manifest}, "unknown": true},
		{"compatibilityDate": "2026-12-01", "assets": map[string]any{"manifest": manifest, "binding": "ASSETS"}},
		{"compatibilityDate": "2026-12-01", "assets": map[string]any{"manifest": manifest, "runWorkerFirst": true}},
		{"compatibilityDate": "2026-12-01", "assets": map[string]any{"manifest": manifest, "notFoundHandling": "single_page_application"}},
		{"compatibilityDate": "2026-12-01", "assets": map[string]any{"manifest": manifest, "htmlHandling": "invalid"}},
		{"compatibilityDate": "2026-12-01", "code": map[string]any{"manifest": manifest}, "requiredSecrets": []any{"TAKOFORM_KEY"}},
		{"compatibilityDate": "2026-12-01", "code": map[string]any{"manifest": manifest}, "requiredSecrets": []any{"CLOUDFLARE_TOKEN"}},
		{"compatibilityDate": "2026-12-01", "code": map[string]any{"manifest": manifest}, "vars": map[string]any{"DUP": "1"}, "requiredSecrets": []any{"DUP"}},
		{"compatibilityDate": "2026-12-01", "code": map[string]any{"manifest": manifest}, "assets": map[string]any{"manifest": manifest, "binding": "DB"}, "bindings": map[string]any{"sqlite": map[string]any{"DB": ref("db-1")}}},
		{"compatibilityDate": "2026-12-01", "assets": map[string]any{"manifest": manifest}, "bindings": map[string]any{"kv": map[string]any{"K": ref("kv-1")}}},
		{"compatibilityDate": "2026-12-01", "code": map[string]any{"manifest": manifest}, "compatibilityFlags": []any{"nodejs_compat", "nodejs_compat"}},
	}
	for i, bad := range badSpecs {
		if _, err := NormalizeSpec(WorkerURL, bad); err == nil {
			t.Errorf("badSpecs[%d] unexpectedly succeeded: %+v", i, bad)
		}
	}
}

func TestCustomDomainSQLiteQueueActorAndMutability(t *testing.T) {
	t.Parallel()
	digest := strings.Repeat("b", 64)
	ref := func(uid string) map[string]any { return map[string]any{"resourceUid": uid} }
	manifest := map[string]any{"url": "https://cdn.example.com/migrations.json", "sha256": digest}

	// CustomDomain: uppercase canonicalizes; trailing dot and reserved suffixes fail.
	normDom, err := NormalizeSpec(CustomDomainURL, map[string]any{
		"hostname": "API.Example.COM",
		"target":   ref("wrk-1"),
	})
	if err != nil {
		t.Fatalf("CustomDomain failed: %v", err)
	}
	if normDom["hostname"] != "api.example.com" || normDom["tlsMinVersion"] != "1.2" {
		t.Fatalf("CustomDomain norm = %+v", normDom)
	}
	for _, badHost := range []string{"api.example.com.", "localhost", "a.localhost", "foo.local", "foo.internal", "foo.invalid", "foo.test", "foo.example", "127.0.0.1", "*.example.com"} {
		if _, err := NormalizeSpec(CustomDomainURL, map[string]any{"hostname": badHost, "target": ref("wrk-1")}); err == nil {
			t.Errorf("CustomDomain accepted disallowed hostname %q", badHost)
		}
	}
	// CustomDomain target & tlsMinVersion update in place; hostname forces replace.
	if err := ValidateUpdate(CustomDomainURL,
		map[string]any{"hostname": "api.example.com", "target": ref("wrk-1"), "tlsMinVersion": "1.2"},
		map[string]any{"hostname": "api.example.com", "target": ref("wrk-2"), "tlsMinVersion": "1.3"},
	); err != nil {
		t.Fatalf("CustomDomain in-place target/tls update rejected: %v", err)
	}
	if err := ValidateUpdate(CustomDomainURL,
		map[string]any{"hostname": "api.example.com", "target": ref("wrk-1")},
		map[string]any{"hostname": "api2.example.com", "target": ref("wrk-1")},
	); err == nil {
		t.Fatalf("CustomDomain hostname change should require replace")
	}

	// SQLiteMigration: default ledgerTable materialized; manifest updates in place; database/ledgerTable immutable.
	normMig, err := NormalizeSpec(SQLiteMigrationURL, map[string]any{
		"database": ref("db-1"),
		"manifest": manifest,
	})
	if err != nil || normMig["ledgerTable"] != "_takoform_migrations" {
		t.Fatalf("SQLiteMigration norm = %+v (%v)", normMig, err)
	}
	if err := ValidateUpdate(SQLiteMigrationURL, normMig, map[string]any{
		"database": ref("db-1"),
		"manifest": map[string]any{"url": "https://cdn.example.com/migrations-v2.json", "sha256": strings.Repeat("c", 64)},
	}); err != nil {
		t.Fatalf("SQLiteMigration manifest update failed: %v", err)
	}
	if err := ValidateUpdate(SQLiteMigrationURL, normMig, map[string]any{
		"database":    ref("db-1"),
		"manifest":    manifest,
		"ledgerTable": "_other_migrations",
	}); err == nil {
		t.Fatalf("SQLiteMigration ledgerTable change should require replace")
	}

	// ActorNamespace: Layer-0 leaf with className only, zero outgoing references, immutable.
	normActor, err := NormalizeSpec(ActorNamespaceURL, map[string]any{"className": "SessionRoom"})
	if err != nil || normActor["className"] != "SessionRoom" {
		t.Fatalf("ActorNamespace norm = %+v (%v)", normActor, err)
	}
	refs, err := ExtractReferences(ActorNamespaceURL, normActor)
	if err != nil || len(refs) != 0 {
		t.Fatalf("ActorNamespace refs = %+v (%v), want 0", refs, err)
	}
	if _, err := NormalizeSpec(ActorNamespaceURL, map[string]any{"className": "class"}); err == nil {
		t.Fatalf("ActorNamespace accepted reserved JS keyword")
	}

	// QueueConsumer: DLQ cannot equal queue; tuning mutable; queue/worker immutable.
	if _, err := NormalizeSpec(QueueConsumerURL, map[string]any{
		"queue":           ref("q-1"),
		"worker":          ref("wrk-1"),
		"deadLetterQueue": ref("q-1"),
	}); err == nil {
		t.Fatalf("QueueConsumer accepted self-referencing DLQ")
	}
	if err := ValidateUpdate(QueueConsumerURL,
		map[string]any{"queue": ref("q-1"), "worker": ref("wrk-1"), "maxRetries": 3},
		map[string]any{"queue": ref("q-1"), "worker": ref("wrk-1"), "maxRetries": 5, "deadLetterQueue": ref("q-dlq")},
	); err != nil {
		t.Fatalf("QueueConsumer in-place tuning update failed: %v", err)
	}

	// Immutable forms reject ValidateUpdate.
	for _, imm := range []string{KVNamespaceURL, SQLiteDatabaseURL, ObjectBucketURL, ActorNamespaceURL} {
		if SupportsUpdate(imm) {
			t.Errorf("SupportsUpdate(%s) = true, want false", imm)
		}
	}
}

func TestPrivateInputsFullReplacementAndCollisions(t *testing.T) {
	t.Parallel()
	workerSpec := map[string]any{"requiredSecrets": []any{"API_KEY", "SIGNING_KEY"}}
	if err := ValidatePrivateInputs(WorkerURL, workerSpec, map[string]string{
		"API_KEY":     "secret-1",
		"SIGNING_KEY": "",
	}); err != nil {
		t.Fatalf("ValidatePrivateInputs(Worker) rejected valid secrets (incl. empty value per common.md): %v", err)
	}
	// Missing key on full replacement must fail.
	if err := ValidatePrivateInputs(WorkerURL, workerSpec, map[string]string{"API_KEY": "only-one"}); err == nil {
		t.Fatalf("ValidatePrivateInputs(Worker) accepted partial secret map")
	}
	// Oversized or NUL byte must fail.
	if err := ValidatePrivateInputs(WorkerURL, workerSpec, map[string]string{
		"API_KEY":     strings.Repeat("x", maxSecretValueBytes+1),
		"SIGNING_KEY": "ok",
	}); err == nil {
		t.Fatalf("ValidatePrivateInputs(Worker) accepted oversized secret")
	}
	if err := ValidatePrivateInputs(WorkerURL, workerSpec, map[string]string{
		"API_KEY":     "bad\x00value",
		"SIGNING_KEY": "ok",
	}); err == nil {
		t.Fatalf("ValidatePrivateInputs(Worker) accepted NUL byte")
	}

	// Container combines requiredSecrets and registryAuthSecret.
	ctrSpec := map[string]any{
		"requiredSecrets":    []any{"DB_PASSWORD"},
		"registryAuthSecret": "DOCKER_AUTH",
	}
	keys, err := RequiredPrivateInputKeys(ContainerURL, ctrSpec)
	if err != nil || !slices.Equal(keys, []string{"DB_PASSWORD", "DOCKER_AUTH"}) {
		t.Fatalf("Container RequiredPrivateInputKeys = %v (%v)", keys, err)
	}
	if err := ValidatePrivateInputs(ContainerURL, ctrSpec, map[string]string{
		"DB_PASSWORD": "pw",
		"DOCKER_AUTH": `{"username":"robot","password":"secret-password"}`,
	}); err != nil {
		t.Fatalf("ValidatePrivateInputs(Container username/password) failed: %v", err)
	}
	if err := ValidatePrivateInputs(ContainerURL, ctrSpec, map[string]string{
		"DB_PASSWORD": "pw",
		"DOCKER_AUTH": `{"bearer":"tok-123"}`,
	}); err != nil {
		t.Fatalf("ValidatePrivateInputs(Container bearer) failed: %v", err)
	}
	badRegPayloads := []string{
		"plain-secret-must-not-echo",
		`{}`,
		`{"username":"only-user"}`,
		`{"password":"only-pass"}`,
		`{"bearer":"tok","username":"u"}`,
		`{"username":"u","password":"p","extra":"x"}`,
		`{"bearer":123}`,
		`{"bearer":"a","bearer":"b"}`,
		`{"bearer":"a"} {}`,
	}
	for _, bad := range badRegPayloads {
		err := ValidatePrivateInputs(ContainerURL, ctrSpec, map[string]string{
			"DB_PASSWORD": "pw",
			"DOCKER_AUTH": bad,
		})
		if err == nil {
			t.Errorf("ValidatePrivateInputs(Container) accepted invalid registryAuthSecret %q", bad)
			continue
		}
		if strings.Contains(err.Error(), "plain-secret-must-not-echo") || strings.Contains(err.Error(), "only-user") {
			t.Errorf("ValidatePrivateInputs error leaked secret payload: %v", err)
		}
	}
	if err := ValidatePrivateInputs(KVNamespaceURL, map[string]any{}, map[string]string{"A": "1"}); err == nil {
		t.Fatalf("KVNamespace unexpectedly accepted privateInputs")
	}
}
