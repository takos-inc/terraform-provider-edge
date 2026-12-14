package edgev1

import (
	"reflect"
	"strings"
	"testing"
)

func TestContainerServiceSpecNormalizationAndDefaults(t *testing.T) {
	t.Parallel()

	image := "ghcr.io/example/backend:1.0.0@sha256:" + strings.Repeat("a", 64)
	got, err := NormalizeSpec(ContainerServiceURL, map[string]any{
		"image":      image,
		"port":       8080,
		"healthPath": "/healthz",
	})
	if err != nil {
		t.Fatalf("normalize minimal ContainerService: %v", err)
	}
	want := map[string]any{
		"image":                 image,
		"port":                  8080,
		"healthPath":            "/healthz",
		"environment":           map[string]any{},
		"requiredSensitiveVars": []any{},
		"ingress":               "private",
		"outboundInternet":      false,
		"scale": map[string]any{
			"minInstances":          0,
			"maxInstances":          2,
			"concurrency":           8,
			"requestTimeoutSeconds": 300,
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("normalized minimal ContainerService = %#v, want %#v", got, want)
	}

	// Explicit public configuration with partial scale and unsorted requiredSensitiveVars.
	gotFull, err := NormalizeSpec(ContainerServiceURL, map[string]any{
		"image":                 image,
		"port":                  3000,
		"healthPath":            "/ready/%E6%AD%A3",
		"environment":           map[string]any{"NODE_ENV": "production", "LOG_LEVEL": "info"},
		"requiredSensitiveVars": []string{"SESSION_SECRET", "DATABASE_URL"},
		"ingress":               "public",
		"outboundInternet":      true,
		"scale": map[string]any{
			"minInstances": 1,
			"maxInstances": 5,
		},
	})
	if err != nil {
		t.Fatalf("normalize full ContainerService: %v", err)
	}
	wantFull := map[string]any{
		"image":                 image,
		"port":                  3000,
		"healthPath":            "/ready/%E6%AD%A3",
		"environment":           map[string]any{"NODE_ENV": "production", "LOG_LEVEL": "info"},
		"requiredSensitiveVars": []any{"DATABASE_URL", "SESSION_SECRET"},
		"ingress":               "public",
		"outboundInternet":      true,
		"scale": map[string]any{
			"minInstances":          1,
			"maxInstances":          5,
			"concurrency":           8,
			"requestTimeoutSeconds": 300,
		},
	}
	if !reflect.DeepEqual(gotFull, wantFull) {
		t.Fatalf("normalized full ContainerService = %#v, want %#v", gotFull, wantFull)
	}

	// Boundary values at exact schema extrema.
	gotBounds, err := NormalizeSpec(ContainerServiceURL, map[string]any{
		"image":      "localhost:5000/ns/svc@sha256:" + strings.Repeat("f", 64),
		"port":       65535,
		"healthPath": "/",
		"scale": map[string]any{
			"minInstances":          100,
			"maxInstances":          1000,
			"concurrency":           1000,
			"requestTimeoutSeconds": 3600,
		},
	})
	if err != nil {
		t.Fatalf("normalize boundary ContainerService: %v", err)
	}
	scale := gotBounds["scale"].(map[string]any)
	if scale["minInstances"] != 100 || scale["maxInstances"] != 1000 || scale["concurrency"] != 1000 || scale["requestTimeoutSeconds"] != 3600 {
		t.Fatalf("unexpected boundary scale = %#v", scale)
	}

	// minInstances == maxInstances == 1 is valid.
	if _, err := NormalizeSpec(ContainerServiceURL, map[string]any{
		"image":      image,
		"port":       1,
		"healthPath": "/",
		"scale": map[string]any{
			"minInstances":          1,
			"maxInstances":          1,
			"concurrency":           1,
			"requestTimeoutSeconds": 1,
		},
	}); err != nil {
		t.Fatalf("rejected valid lower-bound scale: %v", err)
	}
}

func TestContainerServiceSpecRejectsInvalidInputs(t *testing.T) {
	t.Parallel()

	digest := strings.Repeat("a", 64)
	base := map[string]any{
		"image":      "ghcr.io/example/backend@sha256:" + digest,
		"port":       8080,
		"healthPath": "/healthz",
	}

	for _, tc := range []struct {
		name  string
		field string
		value any
	}{
		{"unpinned image", "image", "ghcr.io/example/backend:latest"},
		{"implicit registry", "image", "backend@sha256:" + digest},
		{"ipv4 registry", "image", "127.0.0.1/backend@sha256:" + digest},
		{"port zero", "port", 0},
		{"port overflow", "port", 65536},
		{"port float", "port", 8080.5},
		{"port string", "port", "8080"},
		{"health relative", "healthPath", "healthz"},
		{"health query", "healthPath", "/healthz?ok=1"},
		{"health traversal", "healthPath", "/%2e%2e"},
		{"health control", "healthPath", "/%00"},
		{"reserved PORT env", "environment", map[string]any{"PORT": "8080"}},
		{"reserved TAKOFORM env", "environment", map[string]any{"TAKOFORM_TOKEN": "x"}},
		{"reserved CLOUDFLARE env", "environment", map[string]any{"CLOUDFLARE_ID": "x"}},
		{"NUL in env value", "environment", map[string]any{"APP": "a\x00b"}},
		{"oversized env value", "environment", map[string]any{"APP": strings.Repeat("界", 4097)}},
		{"null env", "environment", nil},
		{"reserved PORT secret", "requiredSensitiveVars", []string{"PORT"}},
		{"reserved TAKOFORM secret", "requiredSensitiveVars", []string{"TAKOFORM_SECRET"}},
		{"reserved CLOUDFLARE secret", "requiredSensitiveVars", []string{"CLOUDFLARE_KEY"}},
		{"lowercase secret", "requiredSensitiveVars", []string{"db_url"}},
		{"duplicate secret", "requiredSensitiveVars", []string{"DB_URL", "DB_URL"}},
		{"invalid ingress workspace", "ingress", "workspace"},
		{"invalid ingress none", "ingress", "none"},
		{"empty ingress", "ingress", ""},
		{"null ingress", "ingress", nil},
		{"non-string ingress", "ingress", true},
		{"null outboundInternet", "outboundInternet", nil},
		{"string outboundInternet", "outboundInternet", "true"},
		{"null scale", "scale", nil},
		{"unknown scale key", "scale", map[string]any{"cpu": 1}},
		{"negative minInstances", "scale", map[string]any{"minInstances": -1}},
		{"minInstances above 100", "scale", map[string]any{"minInstances": 101, "maxInstances": 200}},
		{"maxInstances zero", "scale", map[string]any{"maxInstances": 0}},
		{"maxInstances above 1000", "scale", map[string]any{"maxInstances": 1001}},
		{"minInstances exceeds explicit maxInstances", "scale", map[string]any{"minInstances": 5, "maxInstances": 4}},
		{"minInstances exceeds default maxInstances", "scale", map[string]any{"minInstances": 3}},
		{"concurrency zero", "scale", map[string]any{"concurrency": 0}},
		{"concurrency above 1000", "scale", map[string]any{"concurrency": 1001}},
		{"timeout zero", "scale", map[string]any{"requestTimeoutSeconds": 0}},
		{"timeout above 3600", "scale", map[string]any{"requestTimeoutSeconds": 3601}},
		{"unknown Container field httpPort", "httpPort", 8080},
		{"unknown Container field workloadRevision", "workloadRevision", "rev-1"},
		{"unknown field cpu", "cpu", 1},
		{"unknown field memoryMiB", "memoryMiB", 512},
		{"unknown field privateInputs", "privateInputs", map[string]any{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spec := mergeEdgeSpec(base, map[string]any{tc.field: tc.value})
			if _, err := NormalizeSpec(ContainerServiceURL, spec); err == nil {
				t.Fatalf("accepted invalid %s (%#v)", tc.field, tc.value)
			}
		})
	}

	// Environment and requiredSensitiveVars collision must be rejected.
	colliding := mergeEdgeSpec(base, map[string]any{
		"environment":           map[string]any{"DATABASE_URL": "visible"},
		"requiredSensitiveVars": []string{"DATABASE_URL"},
	})
	if _, err := NormalizeSpec(ContainerServiceURL, colliding); err == nil {
		t.Fatal("accepted a variable declared in both environment and requiredSensitiveVars")
	}

	// More than 64 environment entries must be rejected.
	tooManyEnv := make(map[string]any, 65)
	for i := range 65 {
		tooManyEnv["VAR_"+strings.Repeat("A", 1)+string(rune('A'+i/26))+string(rune('A'+i%26))] = "v"
	}
	if _, err := NormalizeSpec(ContainerServiceURL, mergeEdgeSpec(base, map[string]any{"environment": tooManyEnv})); err == nil {
		t.Fatal("accepted more than 64 environment entries")
	}
}

func TestContainerServiceReferencesAndInPlaceUpdates(t *testing.T) {
	t.Parallel()

	digestA := strings.Repeat("a", 64)
	digestB := strings.Repeat("b", 64)
	before := map[string]any{
		"image":            "ghcr.io/example/backend@sha256:" + digestA,
		"port":             8080,
		"healthPath":       "/healthz",
		"ingress":          "private",
		"outboundInternet": false,
		"scale": map[string]any{
			"minInstances":          0,
			"maxInstances":          2,
			"concurrency":           8,
			"requestTimeoutSeconds": 300,
		},
	}
	after := map[string]any{
		"image":                 "ghcr.io/example/backend@sha256:" + digestB,
		"port":                  9000,
		"healthPath":            "/ready",
		"environment":           map[string]any{"NODE_ENV": "production"},
		"requiredSensitiveVars": []string{"DATABASE_URL"},
		"ingress":               "public",
		"outboundInternet":      true,
		"scale": map[string]any{
			"minInstances":          1,
			"maxInstances":          10,
			"concurrency":           20,
			"requestTimeoutSeconds": 600,
		},
	}

	refs, err := ExtractReferences(ContainerServiceURL, before)
	if err != nil {
		t.Fatalf("ExtractReferences error: %v", err)
	}
	if len(refs) != 0 {
		t.Fatalf("ExtractReferences = %#v, want empty", refs)
	}

	replace, err := RequiresReplace(ContainerServiceURL, before, after)
	if err != nil {
		t.Fatalf("RequiresReplace error: %v", err)
	}
	if replace {
		t.Fatal("RequiresReplace = true, want false (all ContainerService fields update in place)")
	}
	if err := ValidateUpdate(ContainerServiceURL, before, after); err != nil {
		t.Fatalf("ValidateUpdate rejected in-place update: %v", err)
	}
}
