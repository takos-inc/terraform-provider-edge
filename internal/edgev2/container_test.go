package edgev2

import (
	"slices"
	"strings"
	"testing"
)

func TestContainerSpecValidationAndImmutability(t *testing.T) {
	t.Parallel()
	digest := strings.Repeat("d", 64)
	validImage := "ghcr.io/example/api@sha256:" + digest

	baseSpec := map[string]any{
		"image":    validImage,
		"exposure": "public",
		"port":     8080,
		"cpu":      0.5,
		"memoryMb": 512,
		"healthCheck": map[string]any{
			"path": "/healthz",
		},
		"egress":          "allowlist",
		"egressAllowlist": []any{"API.Stripe.COM", "1.1.1.1", "8.8.8.0/24"},
		"env": map[string]any{
			"LOG_LEVEL":             "info",
			"TAKOFORM_ENDPOINT":     "https://host.example",
			"CLOUDFLARE_ACCOUNT_ID": "acct-public",
		},
		"requiredSecrets": []any{"DATABASE_URL"},
	}

	norm, err := NormalizeSpec(ContainerURL, baseSpec)
	if err != nil {
		t.Fatalf("NormalizeSpec(Container) failed: %v", err)
	}
	if norm["diskMb"] != 1024 || norm["shutdownGraceSeconds"] != 30 || norm["ephemeralInstance"] != false {
		t.Fatalf("unexpected Container defaults: %+v", norm)
	}
	scaling, ok := norm["scaling"].(map[string]any)
	if !ok || scaling["minInstances"] != 0 || scaling["maxInstances"] != 1 {
		t.Fatalf("unexpected Container scaling default: %+v", norm["scaling"])
	}
	if got := norm["egressAllowlist"].([]any); !slices.Equal(got, []any{"1.1.1.1", "8.8.8.0/24", "api.stripe.com"}) {
		t.Fatalf("egressAllowlist not normalized/sorted: %v", got)
	}

	// In-place update succeeds for image, cpu, shutdownGraceSeconds, ephemeralInstance, egress.
	updated := map[string]any{
		"image":                "ghcr.io/example/api:v2@sha256:" + digest,
		"exposure":             "public",
		"port":                 9000,
		"cpu":                  2.0,
		"memoryMb":             2048,
		"diskMb":               4096,
		"healthCheck":          map[string]any{"path": "/ready", "timeoutSeconds": 10, "startupTimeoutSeconds": 120},
		"scaling":              map[string]any{"minInstances": 0, "maxInstances": 5},
		"shutdownGraceSeconds": 120,
		"ephemeralInstance":    true,
		"egress":               "none",
		"registryAuthSecret":   "REG_AUTH",
	}
	if err := ValidateUpdate(ContainerURL, baseSpec, updated); err != nil {
		t.Fatalf("Container in-place update rejected: %v", err)
	}

	// Changing exposure MUST force replace.
	flippedExposure := map[string]any{
		"image":       validImage,
		"exposure":    "private",
		"port":        8080,
		"cpu":         0.5,
		"memoryMb":    512,
		"healthCheck": map[string]any{"path": "/healthz"},
		"egress":      "none",
	}
	if !SpecFieldRequiresReplace(ContainerURL, "exposure") {
		t.Fatal("SpecFieldRequiresReplace(Container, exposure) must be true")
	}
	if err := ValidateUpdate(ContainerURL, baseSpec, flippedExposure); err == nil {
		t.Fatal("ValidateUpdate accepted exposure change in place")
	}

	// Bad Container specs.
	makeSpec := func(overrides map[string]any) map[string]any {
		out := map[string]any{
			"image":       validImage,
			"exposure":    "private",
			"port":        8080,
			"cpu":         1,
			"memoryMb":    512,
			"healthCheck": map[string]any{"path": "/healthz"},
			"egress":      "none",
		}
		for k, v := range overrides {
			out[k] = v
		}
		return out
	}

	badCases := []struct {
		name string
		spec map[string]any
	}{
		{"tag-only image", makeSpec(map[string]any{"image": "ghcr.io/example/api:latest"})},
		{"localhost registry", makeSpec(map[string]any{"image": "localhost:5000/api@sha256:" + digest})},
		{"invalid cpu", makeSpec(map[string]any{"cpu": 0.75})},
		{"memory too low", makeSpec(map[string]any{"memoryMb": 64})},
		{"min > max scaling", makeSpec(map[string]any{"scaling": map[string]any{"minInstances": 3, "maxInstances": 2}})},
		{"ephemeralInstance with minInstances > 0", makeSpec(map[string]any{"ephemeralInstance": true, "scaling": map[string]any{"minInstances": 1, "maxInstances": 2}})},
		{"shutdownGrace too low", makeSpec(map[string]any{"shutdownGraceSeconds": 4})},
		{"shutdownGrace too high", makeSpec(map[string]any{"shutdownGraceSeconds": 901})},
		{"allowlist missing", makeSpec(map[string]any{"egress": "allowlist"})},
		{"allowlist present when none", makeSpec(map[string]any{"egress": "none", "egressAllowlist": []any{"api.stripe.com"}})},
		{"allowlist metadata IP", makeSpec(map[string]any{"egress": "allowlist", "egressAllowlist": []any{"169.254.169.254"}})},
		{"allowlist loopback", makeSpec(map[string]any{"egress": "allowlist", "egressAllowlist": []any{"127.0.0.1"}})},
		{"allowlist RFC1918", makeSpec(map[string]any{"egress": "allowlist", "egressAllowlist": []any{"10.0.0.0/8"}})},
		{"allowlist CGNAT", makeSpec(map[string]any{"egress": "allowlist", "egressAllowlist": []any{"100.64.0.1"}})},
		{"allowlist ULA", makeSpec(map[string]any{"egress": "allowlist", "egressAllowlist": []any{"fd00:ec2::254"}})},
		{"allowlist 0.0.0.0/0", makeSpec(map[string]any{"egress": "allowlist", "egressAllowlist": []any{"0.0.0.0/0"}})},
		{"allowlist 0.0.0.0/8", makeSpec(map[string]any{"egress": "allowlist", "egressAllowlist": []any{"0.1.2.3"}})},
		{"allowlist ::/128", makeSpec(map[string]any{"egress": "allowlist", "egressAllowlist": []any{"::"}})},
		{"allowlist ::ffff:0:0/96", makeSpec(map[string]any{"egress": "allowlist", "egressAllowlist": []any{"::ffff:93.184.216.34"}})},
		{"allowlist local domain", makeSpec(map[string]any{"egress": "allowlist", "egressAllowlist": []any{"service.internal"}})},
		{"env collides requiredSecrets", makeSpec(map[string]any{"env": map[string]any{"SECRET": "1"}, "requiredSecrets": []any{"SECRET"}})},
		{"env collides registryAuthSecret", makeSpec(map[string]any{"env": map[string]any{"REG_AUTH": "1"}, "registryAuthSecret": "REG_AUTH"})},
		{"requiredSecrets collides registryAuthSecret", makeSpec(map[string]any{"requiredSecrets": []any{"REG_AUTH"}, "registryAuthSecret": "REG_AUTH"})},
		{"reserved requiredSecrets prefix", makeSpec(map[string]any{"requiredSecrets": []any{"TAKOFORM_TOKEN"}})},
		{"reserved registryAuthSecret prefix", makeSpec(map[string]any{"registryAuthSecret": "CLOUDFLARE_AUTH"})},
		{"null diskMb", makeSpec(map[string]any{"diskMb": nil})},
		{"null scaling", makeSpec(map[string]any{"scaling": nil})},
		{"null shutdownGraceSeconds", makeSpec(map[string]any{"shutdownGraceSeconds": nil})},
		{"null ephemeralInstance", makeSpec(map[string]any{"ephemeralInstance": nil})},
		{"null egressAllowlist when none", makeSpec(map[string]any{"egress": "none", "egressAllowlist": nil})},
		{"null env", makeSpec(map[string]any{"env": nil})},
		{"null registryAuthSecret", makeSpec(map[string]any{"registryAuthSecret": nil})},
	}
	for _, tc := range badCases {
		if _, err := NormalizeSpec(ContainerURL, tc.spec); err == nil {
			t.Errorf("case %q unexpectedly passed NormalizeSpec", tc.name)
		}
		if err := ValidatePartialSpec(ContainerURL, tc.spec); err == nil {
			t.Errorf("case %q unexpectedly passed ValidatePartialSpec", tc.name)
		}
	}
}
