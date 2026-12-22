package provider_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/takos-inc/takoform-provider-sdk-go/hostv1"
	"github.com/takos-inc/takoform-provider-sdk-go/testkit"
	"github.com/takos-inc/takoform-provider-sdk-go/tfprovider"

	"github.com/takos-inc/terraform-provider-edge/internal/edgev2"
)

func TestOpenTofuEndToEndAll11EdgeFormsV2AcyclicDAGRotationImportAndDestroy(t *testing.T) {
	tofuBin, err := exec.LookPath("tofu")
	if err != nil {
		t.Skip("tofu binary not found in PATH; skipping real OpenTofu E2E test")
	}

	const (
		bearerToken = "edge-v2-e2e-fakehost-token"

		workerSecretV1 = "EDGE_V2_WORKER_SECRET_V1_NEVER_IN_STATE"
		workerSecretV2 = "EDGE_V2_WORKER_SECRET_V2_NEVER_IN_STATE"
		ctrSecretV1    = "EDGE_V2_CONTAINER_SECRET_V1_NEVER_IN_STATE"
		ctrSecretV2    = "EDGE_V2_CONTAINER_SECRET_V2_NEVER_IN_STATE"
		regSecretV1    = `{"username":"robot","password":"EDGE_V2_REGISTRY_AUTH_V1_NEVER_IN_STATE"}`
		regSecretV2    = `{"bearer":"EDGE_V2_REGISTRY_AUTH_V2_NEVER_IN_STATE"}`
	)

	binDir := t.TempDir()
	providerBin := filepath.Join(binDir, "terraform-provider-edge")
	buildCmd := exec.Command("go", "build", "-o", providerBin, "../..")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("go build terraform-provider-edge failed: %v\n%s", err, out)
	}

	host := testkit.NewFakeHost(t,
		testkit.WithToken(bearerToken),
		testkit.WithName("Edge v2 E2E FakeHost"),
		testkit.WithOutputGenerator(func(form, name, uid string, spec map[string]any, _ map[string]string) (map[string]any, map[string]any, *hostv1.OperationError) {
			switch form {
			case edgev2.WorkerURL:
				h := name + ".workers.example.com"
				return map[string]any{"exists": true, "ready": true, "activeRevision": "rev-1"}, map[string]any{
					"hostname": h,
					"url":      "https://" + h,
				}, nil
			case edgev2.CustomDomainURL:
				rawHost, _ := spec["hostname"].(string)
				h, _ := edgev2.CanonicalCustomDomainHostname(rawHost)
				return map[string]any{"exists": true, "ready": true, "hostname": h, "dnsVerified": true, "tlsReady": true, "tlsStatus": "active"}, map[string]any{
					"hostname": h,
					"url":      "https://" + h,
					"dnsRecords": []any{
						map[string]any{"type": "CNAME", "name": h, "value": "edge.example.com", "purpose": "routing"},
					},
				}, nil
			case edgev2.ContainerURL:
				exposure, _ := spec["exposure"].(string)
				if exposure == "public" {
					return map[string]any{"exists": true, "ready": true, "exposure": "public", "runningInstances": 1}, map[string]any{
						"containerId": uid,
						"url":         "https://" + name + ".apps.example.com",
					}, nil
				}
				return map[string]any{"exists": true, "ready": true, "exposure": "private", "runningInstances": 0}, map[string]any{
					"containerId": uid,
				}, nil
			default:
				return map[string]any{"exists": true}, map[string]any{"id": uid}, nil
			}
		}),
	)

	for _, formURL := range edgev2.URLs() {
		host.RegisterForm(hostv1.FormSupport{
			Form:          formURL,
			Update:        edgev2.SupportsUpdate(formURL),
			PrivateInputs: edgev2.SupportsPrivateInputs(formURL),
		})
	}

	workDir := t.TempDir()
	cliCfgPath := filepath.Join(workDir, "dev.tfrc")
	cliCfg := fmt.Sprintf(`provider_installation {
  dev_overrides {
    "registry.terraform.io/takos-inc/edge" = %q
  }
  direct {}
}
`, binDir)
	if err := os.WriteFile(cliCfgPath, []byte(cliCfg), 0o600); err != nil {
		t.Fatal(err)
	}

	makeEnv := func() []string {
		return append(os.Environ(),
			"TF_CLI_CONFIG_FILE="+cliCfgPath,
			tfprovider.EnvEndpoint+"="+host.URL(),
			tfprovider.EnvToken+"="+bearerToken,
			tfprovider.EnvAllowInsecureLoopback+"=true",
		)
	}

	runTofuIn := func(dir string, args ...string) (string, int) {
		t.Helper()
		cmd := exec.Command(tofuBin, args...)
		cmd.Dir = dir
		cmd.Env = makeEnv()
		out, err := cmd.CombinedOutput()
		if err == nil {
			return string(out), 0
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return string(out), exitErr.ExitCode()
		}
		t.Fatalf("tofu %v exec error: %v\n%s", args, err, out)
		return "", -1
	}

	type stackParams struct {
		workerVer      string
		workerSecret   string
		workerAppEnv   string
		ctrVer         string
		ctrSecret      string
		regSecret      string
		ctrMaxInst     int
		ctrGraceSecs   int
		customHost     string
		customTLSMin   string
		cronExpr       string
		publicExposure string
	}

	renderFullStack := func(p stackParams) string {
		return fmt.Sprintf(`terraform {
  required_providers {
    edge = {
      source = "registry.terraform.io/takos-inc/edge"
    }
  }
}

provider "edge" {}

# Layer 0: Leaf stateful & container resources (0 outgoing references -> strict acyclic DAG)
resource "edge_kv_namespace" "cache" {
  name = "v2-cache"
}

resource "edge_object_bucket" "uploads" {
  name = "v2-uploads"
  spec = {
    location_hint = "wnam"
  }
}

resource "edge_sqlite_database" "main" {
  name = "v2-db"
  spec = {}
}

resource "edge_queue" "jobs" {
  name = "v2-jobs"
  spec = {
    message_retention_seconds = 345600
  }
}

resource "edge_queue" "jobs_dlq" {
  name = "v2-jobs-dlq"
  spec = {
    message_retention_seconds = 604800
  }
}

# Acyclic ActorNamespace: created BEFORE Worker without referencing Worker!
resource "edge_actor_namespace" "rooms" {
  name = "v2-rooms"
  spec = {
    class_name = "ChatRoom"
  }
}

resource "edge_container" "backend" {
  name = "v2-backend"
  spec = {
    image     = "ghcr.io/example/backend@sha256:4444444444444444444444444444444444444444444444444444444444444444"
    exposure  = %q
    port      = 8080
    cpu       = 0.5
    memory_mb = 512
    disk_mb   = 1024
    health_check = {
      path                    = "/healthz"
      timeout_seconds         = 5
      startup_timeout_seconds = 60
    }
    scaling = {
      min_instances = 0
      max_instances = %d
    }
    shutdown_grace_seconds = %d
    ephemeral_instance     = false
    egress                 = "allowlist"
    egress_allowlist       = ["api.stripe.com", "1.1.1.1"]
    env = {
      LOG_LEVEL = "info"
    }
    required_secrets     = ["DB_PASSWORD"]
    registry_auth_secret = "REGISTRY_AUTH"
  }
  private_inputs_wo = {
    DB_PASSWORD   = %q
    REGISTRY_AUTH = %q
  }
  private_inputs_wo_version = %q
}

resource "edge_container" "private_sidecar" {
  name = "v2-sidecar"
  spec = {
    image     = "ghcr.io/example/sidecar@sha256:5555555555555555555555555555555555555555555555555555555555555555"
    exposure  = "private"
    port      = 9000
    cpu       = 0.25
    memory_mb = 256
    health_check = {
      path = "/ready"
    }
    egress = "none"
  }
}

# Layer 1: Worker (binds Layer 0 resources including owned ActorNamespace and services!)
resource "edge_worker" "api" {
  name = "v2-api"
  spec = {
    compatibility_date  = "2026-12-01"
    compatibility_flags = ["nodejs_compat", "enable_request_signal"]
    code = {
      manifest = {
        url    = "https://artifacts.example.com/api-v2/worker-manifest.json"
        sha256 = "1111111111111111111111111111111111111111111111111111111111111111"
      }
    }
    assets = {
      manifest = {
        url    = "https://artifacts.example.com/api-v2/assets-manifest.json"
        sha256 = "2222222222222222222222222222222222222222222222222222222222222222"
      }
      binding            = "ASSETS"
      run_worker_first   = true
      html_handling      = "auto-trailing-slash"
      not_found_handling = "single-page-application"
    }
    vars = {
      APP_ENV = %q
    }
    required_secrets = ["API_SECRET"]
    bindings = {
      sqlite   = { DB = { resource_uid = edge_sqlite_database.main.id } }
      kv       = { CACHE = { resource_uid = edge_kv_namespace.cache.id } }
      buckets  = { UPLOADS = { resource_uid = edge_object_bucket.uploads.id } }
      queues   = { JOBS = { resource_uid = edge_queue.jobs.id } }
      actors   = { ROOMS = { resource_uid = edge_actor_namespace.rooms.id } }
      services = { SIDECAR = { resource_uid = edge_container.private_sidecar.id } }
    }
  }
  private_inputs_wo = {
    API_SECRET = %q
  }
  private_inputs_wo_version = %q
}

# Second Worker demonstrating cross-worker actor_clients + Worker-to-Worker service binding
resource "edge_worker" "client" {
  name = "v2-client"
  spec = {
    compatibility_date = "2026-12-01"
    code = {
      manifest = {
        url    = "https://artifacts.example.com/client-v2/worker-manifest.json"
        sha256 = "6666666666666666666666666666666666666666666666666666666666666666"
      }
    }
    bindings = {
      actor_clients = { ROOMS = { resource_uid = edge_actor_namespace.rooms.id } }
      services      = { API = { resource_uid = edge_worker.api.id } }
    }
  }
}

# Layer 2: Migrations, Domains, Cron, QueueConsumer
resource "edge_sqlite_migration" "schema" {
  name = "v2-schema"
  spec = {
    database = { resource_uid = edge_sqlite_database.main.id }
    manifest = {
      url    = "https://artifacts.example.com/schema-v2/schema-manifest.json"
      sha256 = "3333333333333333333333333333333333333333333333333333333333333333"
    }
  }
}

resource "edge_custom_domain" "api" {
  name = "v2-api-domain"
  spec = {
    hostname        = %q
    target          = { resource_uid = edge_worker.api.id }
    tls_min_version = %q
  }
}

resource "edge_cron_trigger" "nightly" {
  name = "v2-nightly"
  spec = {
    worker = { resource_uid = edge_worker.api.id }
    cron   = %q
  }
}

resource "edge_queue_consumer" "jobs" {
  name = "v2-jobs-consumer"
  spec = {
    queue                     = { resource_uid = edge_queue.jobs.id }
    worker                    = { resource_uid = edge_worker.api.id }
    dead_letter_queue         = { resource_uid = edge_queue.jobs_dlq.id }
    max_batch_size            = 10
    max_batch_timeout_seconds = 5
    max_retries               = 3
    retry_delay_seconds       = 30
    max_concurrency           = 4
  }
}

output "worker_id"              { value = edge_worker.api.id }
output "worker_generation"      { value = edge_worker.api.generation }
output "worker_hostname"        { value = edge_worker.api.hostname }
output "worker_url"             { value = edge_worker.api.url }
output "actor_id"               { value = edge_actor_namespace.rooms.id }
output "container_id"           { value = edge_container.backend.id }
output "container_generation"   { value = edge_container.backend.generation }
output "container_url"          { value = edge_container.backend.url }
output "sidecar_url"            { value = edge_container.private_sidecar.url }
output "custom_domain_id"       { value = edge_custom_domain.api.id }
output "custom_domain_hostname" { value = edge_custom_domain.api.hostname }
output "custom_domain_url"      { value = edge_custom_domain.api.url }
output "cron_id"                { value = edge_cron_trigger.nightly.id }
output "cron_generation"        { value = edge_cron_trigger.nightly.generation }
`, p.publicExposure, p.ctrMaxInst, p.ctrGraceSecs, p.ctrSecret, p.regSecret, p.ctrVer, p.workerAppEnv, p.workerSecret, p.workerVer, p.customHost, p.customTLSMin, p.cronExpr)
	}

	mainTF := filepath.Join(workDir, "main.tf")
	p1 := stackParams{
		workerVer:      "1",
		workerSecret:   workerSecretV1,
		workerAppEnv:   "staging",
		ctrVer:         "1",
		ctrSecret:      ctrSecretV1,
		regSecret:      regSecretV1,
		ctrMaxInst:     2,
		ctrGraceSecs:   30,
		customHost:     "API.Example.COM",
		customTLSMin:   "1.2",
		cronExpr:       "0 3 * * *",
		publicExposure: "public",
	}
	if err := os.WriteFile(mainTF, []byte(renderFullStack(p1)), 0o600); err != nil {
		t.Fatal(err)
	}

	// 1. Single-pass apply creating ALL 11 Edge Form 2.0.0 types (proving zero ActorNamespace<->Worker cycle!).
	if out, code := runTofuIn(workDir, "apply", "-auto-approve", "-no-color"); code != 0 {
		t.Fatalf("initial tofu apply failed (exit %d):\n%s", code, out)
	}

	readOutputs := func(dir string) map[string]any {
		t.Helper()
		raw, code := runTofuIn(dir, "output", "-json")
		if code != 0 {
			t.Fatalf("tofu output -json failed (exit %d):\n%s", code, raw)
		}
		var parsed map[string]struct {
			Value any `json:"value"`
		}
		if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
			t.Fatalf("parse outputs: %v\n%s", err, raw)
		}
		out := make(map[string]any, len(parsed))
		for k, v := range parsed {
			out[k] = v.Value
		}
		return out
	}

	outs1 := readOutputs(workDir)
	if outs1["worker_hostname"] != "v2-api.workers.example.com" || outs1["worker_url"] != "https://v2-api.workers.example.com" {
		t.Fatalf("unexpected worker outputs: %+v", outs1)
	}
	if outs1["custom_domain_hostname"] != "api.example.com" || outs1["custom_domain_url"] != "https://api.example.com" {
		t.Fatalf("unexpected custom domain outputs: %+v", outs1)
	}
	if outs1["container_url"] != "https://v2-backend.apps.example.com" {
		t.Fatalf("unexpected container_url: %+v", outs1["container_url"])
	}
	if outs1["sidecar_url"] != nil {
		t.Fatalf("expected nil sidecar_url, got %#v", outs1["sidecar_url"])
	}

	// Verify all 11 Form URLs were created on FakeHost and Worker compatibilityFlags arrived sorted.
	createdForms := map[string]bool{}
	for _, r := range host.Resources() {
		createdForms[r.Form] = true
		if r.Form == edgev2.WorkerURL && r.Name == "v2-api" {
			gotFlags, _ := r.Spec["compatibilityFlags"].([]any)
			if !slices.Equal(gotFlags, []any{"enable_request_signal", "nodejs_compat"}) {
				t.Fatalf("FakeHost worker compatibilityFlags = %v, want sorted [enable_request_signal nodejs_compat]", gotFlags)
			}
		}
	}
	for _, formURL := range edgev2.URLs() {
		if !createdForms[formURL] {
			t.Fatalf("Form %s was not created on FakeHost", formURL)
		}
	}

	workerID := outs1["worker_id"].(string)
	ctrID := outs1["container_id"].(string)
	cronID := outs1["cron_id"].(string)

	if got, ok := host.LastPrivateInputs(workerID); !ok || got["API_SECRET"] != workerSecretV1 {
		t.Fatalf("FakeHost worker v1 secrets = %+v (%v)", got, ok)
	}
	if got, ok := host.LastPrivateInputs(ctrID); !ok || got["DB_PASSWORD"] != ctrSecretV1 || got["REGISTRY_AUTH"] != regSecretV1 {
		t.Fatalf("FakeHost container v1 secrets = %+v (%v)", got, ok)
	}

	assertCleanState := func(dir, label string, secrets ...string) {
		t.Helper()
		stateBytes, err := os.ReadFile(filepath.Join(dir, "terraform.tfstate"))
		if err != nil {
			t.Fatalf("%s: read terraform.tfstate: %v", label, err)
		}
		stateStr := string(stateBytes)
		for _, secret := range secrets {
			if strings.Contains(stateStr, secret) {
				t.Fatalf("%s: secret leaked into terraform.tfstate!", label)
			}
		}
	}
	assertCleanState(workDir, "after initial apply", workerSecretV1, ctrSecretV1, regSecretV1, "EDGE_V2_REGISTRY_AUTH_V1_NEVER_IN_STATE")

	// 2. Zero drift on semantic hostname casing equivalence (`API.Example.COM` -> `api.example.com`).
	pSemantic := p1
	pSemantic.customHost = "api.example.com"
	if err := os.WriteFile(mainTF, []byte(renderFullStack(pSemantic)), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, code := runTofuIn(workDir, "plan", "-detailed-exitcode", "-no-color"); code != 0 {
		t.Fatalf("expected zero drift on semantic hostname casing, got exit %d:\n%s", code, out)
	}

	// 3. In-place blue/green Worker update + secret rotation, Container in-place secret/scale/grace rotation, CustomDomain TLS update, Cron update!
	p2 := pSemantic
	p2.workerVer = "2"
	p2.workerSecret = workerSecretV2
	p2.workerAppEnv = "production"
	p2.ctrVer = "2"
	p2.ctrSecret = ctrSecretV2
	p2.regSecret = regSecretV2
	p2.ctrMaxInst = 5
	p2.ctrGraceSecs = 90
	p2.customTLSMin = "1.3"
	p2.cronExpr = "15 4 * * *"
	if err := os.WriteFile(mainTF, []byte(renderFullStack(p2)), 0o600); err != nil {
		t.Fatal(err)
	}

	planFile := filepath.Join(workDir, "update.tfplan")
	if out, code := runTofuIn(workDir, "plan", "-detailed-exitcode", "-out="+planFile, "-no-color"); code != 2 {
		t.Fatalf("expected plan changes (exit 2), got exit %d:\n%s", code, out)
	}
	planShowJSON, code := runTofuIn(workDir, "show", "-json", planFile)
	if code != 0 {
		t.Fatalf("tofu show -json failed (exit %d):\n%s", code, planShowJSON)
	}
	var planDoc struct {
		ResourceChanges []struct {
			Address string `json:"address"`
			Change  struct {
				Actions []string `json:"actions"`
			} `json:"change"`
		} `json:"resource_changes"`
	}
	if err := json.Unmarshal([]byte(planShowJSON), &planDoc); err != nil {
		t.Fatalf("parse plan JSON: %v", err)
	}
	actionsByAddr := map[string][]string{}
	for _, rc := range planDoc.ResourceChanges {
		actionsByAddr[rc.Address] = rc.Change.Actions
	}
	for _, addr := range []string{"edge_worker.api", "edge_container.backend", "edge_custom_domain.api", "edge_cron_trigger.nightly"} {
		if got := actionsByAddr[addr]; !slices.Equal(got, []string{"update"}) {
			t.Fatalf("%s actions = %v, want [update]", addr, got)
		}
	}

	if out, code := runTofuIn(workDir, "apply", "-auto-approve", "-no-color", planFile); code != 0 {
		t.Fatalf("in-place update apply failed (exit %d):\n%s", code, out)
	}
	outs2 := readOutputs(workDir)
	if outs2["worker_id"] != workerID || outs2["worker_generation"].(float64) != 2 {
		t.Fatalf("edge_worker was not updated in place: %+v", outs2)
	}
	if outs2["container_id"] != ctrID || outs2["container_generation"].(float64) != 2 {
		t.Fatalf("edge_container was not updated in place: %+v", outs2)
	}
	if outs2["cron_id"] != cronID || outs2["cron_generation"].(float64) != 2 {
		t.Fatalf("edge_cron_trigger was not updated in place: %+v", outs2)
	}
	if got, ok := host.LastPrivateInputs(workerID); !ok || got["API_SECRET"] != workerSecretV2 {
		t.Fatalf("FakeHost worker v2 secrets = %+v (%v)", got, ok)
	}
	if got, ok := host.LastPrivateInputs(ctrID); !ok || got["DB_PASSWORD"] != ctrSecretV2 || got["REGISTRY_AUTH"] != regSecretV2 {
		t.Fatalf("FakeHost container v2 secrets = %+v (%v)", got, ok)
	}
	assertCleanState(workDir, "after in-place rotation", workerSecretV1, workerSecretV2, ctrSecretV1, ctrSecretV2, regSecretV1, regSecretV2, "EDGE_V2_REGISTRY_AUTH_V1_NEVER_IN_STATE", "EDGE_V2_REGISTRY_AUTH_V2_NEVER_IN_STATE")

	// 4. Verify changing Container exposure forces replacement.
	p3 := p2
	p3.publicExposure = "private"
	if err := os.WriteFile(mainTF, []byte(renderFullStack(p3)), 0o600); err != nil {
		t.Fatal(err)
	}
	expPlanFile := filepath.Join(workDir, "exposure.tfplan")
	if out, code := runTofuIn(workDir, "plan", "-detailed-exitcode", "-out="+expPlanFile, "-no-color"); code != 2 {
		t.Fatalf("expected exposure replace plan (exit 2), got exit %d:\n%s", code, out)
	}
	expShowJSON, code := runTofuIn(workDir, "show", "-json", expPlanFile)
	if code != 0 {
		t.Fatalf("tofu show -json failed: %s", expShowJSON)
	}
	var expDoc struct {
		ResourceChanges []struct {
			Address string `json:"address"`
			Change  struct {
				Actions []string `json:"actions"`
			} `json:"change"`
		} `json:"resource_changes"`
	}
	if err := json.Unmarshal([]byte(expShowJSON), &expDoc); err != nil {
		t.Fatal(err)
	}
	for _, rc := range expDoc.ResourceChanges {
		if rc.Address == "edge_container.backend" {
			if !slices.Equal(rc.Change.Actions, []string{"delete", "create"}) && !slices.Equal(rc.Change.Actions, []string{"create", "delete"}) {
				t.Fatalf("edge_container.backend exposure change actions = %v, want replace", rc.Change.Actions)
			}
		}
	}
	// Restore p2 before destroy/import.
	if err := os.WriteFile(mainTF, []byte(renderFullStack(p2)), 0o600); err != nil {
		t.Fatal(err)
	}

	// 5. Pure-UID import + zero-drift plan.
	importDir := t.TempDir()
	importHCL := `terraform {
  required_providers {
    edge = {
      source = "registry.terraform.io/takos-inc/edge"
    }
  }
}

provider "edge" {}

resource "edge_actor_namespace" "rooms" {
  name = "v2-rooms"
  spec = {
    class_name = "ChatRoom"
  }
}

resource "edge_custom_domain" "api" {
  name = "v2-api-domain"
  spec = {
    hostname        = "api.example.com"
    target          = { resource_uid = "` + workerID + `" }
    tls_min_version = "1.3"
  }
}
`
	if err := os.WriteFile(filepath.Join(importDir, "main.tf"), []byte(importHCL), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, imp := range [][2]string{
		{"edge_actor_namespace.rooms", outs2["actor_id"].(string)},
		{"edge_custom_domain.api", outs2["custom_domain_id"].(string)},
	} {
		if out, code := runTofuIn(importDir, "import", "-no-color", imp[0], imp[1]); code != 0 {
			t.Fatalf("tofu import %s failed (exit %d):\n%s", imp[0], code, out)
		}
	}
	if out, code := runTofuIn(importDir, "plan", "-detailed-exitcode", "-no-color"); code != 0 {
		t.Fatalf("expected zero drift after import, got exit %d:\n%s", code, out)
	}

	// 6. Clean single-pass destroy leaving 0 resources on FakeHost.
	if out, code := runTofuIn(workDir, "destroy", "-auto-approve", "-no-color"); code != 0 {
		t.Fatalf("tofu destroy failed (exit %d):\n%s", code, out)
	}
	if remaining := host.Resources(); len(remaining) != 0 {
		t.Fatalf("expected 0 remaining resources after destroy, got %d", len(remaining))
	}
}
