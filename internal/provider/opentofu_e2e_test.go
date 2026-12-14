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

	"github.com/takos-inc/terraform-provider-edge/internal/edgev1"
)

func TestOpenTofuEndToEndAll19EdgeFormsWriteOnlyRotationImportAndDestroy(t *testing.T) {
	tofuBin, err := exec.LookPath("tofu")
	if err != nil {
		t.Skip("tofu binary not found in PATH; skipping real OpenTofu E2E test")
	}

	const (
		bearerToken = "edge-e2e-fakehost-token"

		workerSecretV1 = "EDGE_WORKER_SECRET_V1_NEVER_IN_STATE"
		workerSecretV2 = "EDGE_WORKER_SECRET_V2_NEVER_IN_STATE"
		ctrSecretV1    = "EDGE_CONTAINER_SECRET_V1_NEVER_IN_STATE"
		ctrSecretV2    = "EDGE_CONTAINER_SECRET_V2_NEVER_IN_STATE"
		svcSecretV1    = "EDGE_CONTAINER_SERVICE_SECRET_V1_NEVER_IN_STATE"
		svcSecretV2    = "EDGE_CONTAINER_SERVICE_SECRET_V2_NEVER_IN_STATE"
	)

	// 1. Build the real terraform-provider-edge binary from root main.go.
	binDir := t.TempDir()
	providerBin := filepath.Join(binDir, "terraform-provider-edge")
	buildCmd := exec.Command("go", "build", "-o", providerBin, "../..")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("go build terraform-provider-edge failed: %v\n%s", err, out)
	}

	// 2. Start FakeHost advertising all 19 Edge Forms 1.0.0.
	host := testkit.NewFakeHost(t,
		testkit.WithToken(bearerToken),
		testkit.WithName("Edge E2E FakeHost"),
		testkit.WithOutputGenerator(func(form, name, uid string, spec map[string]any, _ map[string]string) (map[string]any, map[string]any, *hostv1.OperationError) {
			switch form {
			case edgev1.WorkerEndpointURL:
				h := name + ".workers.e2e.example"
				return map[string]any{"ready": true}, map[string]any{
					"hostname": h,
					"url":      "https://" + h + "/",
				}, nil
			case edgev1.WorkerCustomDomainURL:
				rawHost, _ := spec["hostname"].(string)
				h, _ := edgev1.CanonicalCustomDomainHostname(rawHost)
				return map[string]any{"tls": "active"}, map[string]any{
					"hostname": h,
					"url":      "https://" + h + "/",
				}, nil
			case edgev1.ContainerServiceURL:
				ingress, _ := spec["ingress"].(string)
				if ingress == "public" {
					return map[string]any{"exists": true, "ready": true, "ingress": "public"}, map[string]any{
						"url": "https://" + name + ".apps.e2e.example",
					}, nil
				}
				return map[string]any{"exists": true, "ready": true, "ingress": "private"}, map[string]any{}, nil
			default:
				return map[string]any{"status": "ready"}, map[string]any{"uid": uid}, nil
			}
		}),
	)

	mutableForms := map[string]bool{
		edgev1.AtLeastOnceQueueURL:  true,
		edgev1.ContainerURL:         true,
		edgev1.ContainerServiceURL:  true,
		edgev1.QueueConsumerURL:     true,
		edgev1.WorkerCronTriggerURL: true,
		edgev1.WorkerDeploymentURL:  true,
	}
	for _, formURL := range edgev1.URLs() {
		host.RegisterForm(hostv1.FormSupport{
			Form:          formURL,
			Update:        mutableForms[formURL],
			PrivateInputs: edgev1.SupportsPrivateInputs(formURL),
		})
	}

	// 3. Configure OpenTofu dev_overrides for registry.terraform.io/takos-inc/edge.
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
		workerVer    string
		workerSecret string
		ctrVer       string
		ctrSecret    string
		svcVer       string
		svcSecret    string
		svcMaxInst   int
		varsJSON     string
		customHost   string
		cronExpr     string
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

# 1. edge_kv_namespace
resource "edge_kv_namespace" "cache" {
  name = "e2e-cache"
}

# 2. edge_object_bucket
resource "edge_object_bucket" "uploads" {
  name = "e2e-uploads"
}

# 3. edge_sqlite_database
resource "edge_sqlite_database" "main" {
  name = "e2e-db"
}

# 4. edge_sqlite_migration_set
resource "edge_sqlite_migration_set" "v1" {
  name = "e2e-migrations-v1"
  spec = {
    artifact = {
      url    = "https://artifacts.example.com/migrations-v1.tgz"
      sha256 = "1111111111111111111111111111111111111111111111111111111111111111"
    }
  }
}

# 5. edge_sqlite_migration_application
resource "edge_sqlite_migration_application" "v1" {
  name = "e2e-migrations-apply-v1"
  spec = {
    database      = { resource_uid = edge_sqlite_database.main.id }
    migration_set = { resource_uid = edge_sqlite_migration_set.v1.id }
  }
}

# 6. edge_at_least_once_queue (primary + DLQ)
resource "edge_at_least_once_queue" "jobs" {
  name = "e2e-jobs"
  spec = {
    delivery_delay_seconds    = 5
    message_retention_seconds = 345600
  }
}

resource "edge_at_least_once_queue" "jobs_dlq" {
  name = "e2e-jobs-dlq"
  spec = {
    message_retention_seconds = 604800
  }
}

# 7. edge_static_asset_bundle
resource "edge_static_asset_bundle" "web" {
  name = "e2e-web-assets"
  spec = {
    artifact = {
      url    = "https://artifacts.example.com/web-v1.tgz"
      sha256 = "2222222222222222222222222222222222222222222222222222222222222222"
    }
  }
}

# 8. edge_worker_bundle
resource "edge_worker_bundle" "code" {
  name = "e2e-worker-code"
  spec = {
    artifact = {
      url    = "https://artifacts.example.com/worker-v1.tgz"
      sha256 = "3333333333333333333333333333333333333333333333333333333333333333"
    }
  }
}

# 9. edge_module_worker (main + service target)
resource "edge_module_worker" "api" {
  name = "e2e-api"
}

resource "edge_module_worker" "auth" {
  name = "e2e-auth"
}

# 10. edge_actor_namespace
resource "edge_actor_namespace" "rooms" {
  name = "e2e-rooms"
  spec = {
    worker     = { resource_uid = edge_module_worker.api.id }
    class_name = "ChatRoom"
  }
}

# 11. edge_durable_workflow
resource "edge_durable_workflow" "onboarding" {
  name = "e2e-onboarding"
  spec = {
    worker     = { resource_uid = edge_module_worker.api.id }
    class_name = "OnboardingWorkflow"
  }
}

# 12. edge_container (Write-Only secrets rotated in place)
resource "edge_container" "backend" {
  name = "e2e-backend"
  spec = {
    image             = "ghcr.io/example/backend:1.0.0@sha256:4444444444444444444444444444444444444444444444444444444444444444"
    http_port         = 8080
    health_path       = "/healthz"
    workload_revision = "rev-1"
    environment = {
      LOG_LEVEL = "info"
    }
    required_sensitive_vars = ["DB_PASSWORD"]
    outbound_internet       = false
  }
  private_inputs_wo = {
    DB_PASSWORD = %q
  }
  private_inputs_wo_version = %q
}

# 13. edge_worker_version (ALL 8 binding types + assets + vars_json + Write-Only secrets replaced on rotation)
resource "edge_worker_version" "v1" {
  name = "e2e-api-v1"
  spec = {
    worker                  = { resource_uid = edge_module_worker.api.id }
    bundle                  = { resource_uid = edge_worker_bundle.code.id }
    handlers                = ["fetch", "scheduled", "queue"]
    vars_json               = %q
    required_sensitive_vars = ["API_SECRET"]
    kv_bindings             = [{ name = "CACHE", resource = { resource_uid = edge_kv_namespace.cache.id } }]
    bucket_bindings         = [{ name = "UPLOADS", resource = { resource_uid = edge_object_bucket.uploads.id } }]
    sqlite_bindings         = [{ name = "DB", resource = { resource_uid = edge_sqlite_database.main.id } }]
    queue_producer_bindings = [{ name = "JOBS", resource = { resource_uid = edge_at_least_once_queue.jobs.id } }]
    service_bindings        = [{ name = "AUTH", resource = { resource_uid = edge_module_worker.auth.id } }]
    actor_bindings          = [{ name = "ROOMS", resource = { resource_uid = edge_actor_namespace.rooms.id } }]
    workflow_bindings       = [{ name = "ONBOARDING", resource = { resource_uid = edge_durable_workflow.onboarding.id } }]
    container_bindings      = [{ name = "BACKEND", resource = { resource_uid = edge_container.backend.id } }]
    assets = {
      bundle             = { resource_uid = edge_static_asset_bundle.web.id }
      run_worker_first   = true
      not_found_handling = "single_page_application"
    }
  }
  private_inputs_wo = {
    API_SECRET = %q
  }
  private_inputs_wo_version = %q
}

# 14. edge_worker_deployment
resource "edge_worker_deployment" "live" {
  name = "e2e-api-live"
  spec = {
    worker = { resource_uid = edge_module_worker.api.id }
    versions = [
      {
        worker_version = { resource_uid = edge_worker_version.v1.id }
        weight         = 10000
      }
    ]
  }
}

# 15. edge_worker_endpoint
resource "edge_worker_endpoint" "api" {
  name = "e2e-api-endpoint"
  spec = {
    worker = { resource_uid = edge_module_worker.api.id }
  }
}

# 16. edge_worker_cron_trigger
resource "edge_worker_cron_trigger" "nightly" {
  name = "e2e-api-cron"
  spec = {
    worker = { resource_uid = edge_module_worker.api.id }
    cron   = %q
  }
}

# 17. edge_queue_consumer
resource "edge_queue_consumer" "jobs" {
  name = "e2e-jobs-consumer"
  spec = {
    queue                     = { resource_uid = edge_at_least_once_queue.jobs.id }
    worker                    = { resource_uid = edge_module_worker.api.id }
    max_batch_size            = 10
    max_batch_timeout_seconds = 5
    max_concurrency           = 4
    max_retries               = 3
    retry_delay_seconds       = 30
    dead_letter_queue         = { resource_uid = edge_at_least_once_queue.jobs_dlq.id }
  }
}

# 18. edge_worker_custom_domain
resource "edge_worker_custom_domain" "api" {
  name = "e2e-api-domain"
  spec = {
    worker   = { resource_uid = edge_module_worker.api.id }
    hostname = %q
  }
}

# 19. edge_container_service (public with Write-Only secrets rotated in place + private minimal default)
resource "edge_container_service" "public_api" {
  name = "e2e-public-svc"
  spec = {
    image       = "ghcr.io/example/service@sha256:5555555555555555555555555555555555555555555555555555555555555555"
    port        = 8080
    health_path = "/healthz"
    environment = {
      NODE_ENV = "production"
    }
    required_sensitive_vars = ["SERVICE_SECRET"]
    ingress                 = "public"
    outbound_internet       = true
    scale = {
      min_instances           = 0
      max_instances           = %d
      concurrency             = 16
      request_timeout_seconds = 300
    }
  }
  private_inputs_wo = {
    SERVICE_SECRET = %q
  }
  private_inputs_wo_version = %q
}

resource "edge_container_service" "private_worker" {
  name = "e2e-private-svc"
  spec = {
    image       = "ghcr.io/example/internal@sha256:6666666666666666666666666666666666666666666666666666666666666666"
    port        = 8080
    health_path = "/healthz"
  }
}

output "worker_id"              { value = edge_module_worker.api.id }
output "worker_version_id"      { value = edge_worker_version.v1.id }
output "container_id"           { value = edge_container.backend.id }
output "container_generation"   { value = edge_container.backend.generation }
output "cron_id"                { value = edge_worker_cron_trigger.nightly.id }
output "cron_generation"        { value = edge_worker_cron_trigger.nightly.generation }
output "endpoint_id"            { value = edge_worker_endpoint.api.id }
output "endpoint_hostname"      { value = edge_worker_endpoint.api.hostname }
output "endpoint_url"           { value = edge_worker_endpoint.api.url }
output "custom_domain_id"       { value = edge_worker_custom_domain.api.id }
output "custom_domain_hostname" { value = edge_worker_custom_domain.api.hostname }
output "custom_domain_url"      { value = edge_worker_custom_domain.api.url }
output "public_svc_id"          { value = edge_container_service.public_api.id }
output "public_svc_generation"  { value = edge_container_service.public_api.generation }
output "public_svc_url"         { value = edge_container_service.public_api.url }
output "private_svc_id"         { value = edge_container_service.private_worker.id }
output "private_svc_url"        { value = edge_container_service.private_worker.url }
`, p.ctrSecret, p.ctrVer, p.varsJSON, p.workerSecret, p.workerVer, p.cronExpr, p.customHost, p.svcMaxInst, p.svcSecret, p.svcVer)
	}

	mainTF := filepath.Join(workDir, "main.tf")
	p1 := stackParams{
		workerVer:    "1",
		workerSecret: workerSecretV1,
		ctrVer:       "1",
		ctrSecret:    ctrSecretV1,
		svcVer:       "1",
		svcSecret:    svcSecretV1,
		svcMaxInst:   2,
		varsJSON:     `{"Z_FLAG": true, "A_COUNT": 1}`,
		customHost:   "API.Example.COM.",
		cronExpr:     "0 3 * * *",
	}
	if err := os.WriteFile(mainTF, []byte(renderFullStack(p1)), 0o600); err != nil {
		t.Fatal(err)
	}

	// 4. Initial apply creating ALL 18 Edge Form resource types!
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
	if outs1["endpoint_hostname"] != "e2e-api-endpoint.workers.e2e.example" ||
		outs1["endpoint_url"] != "https://e2e-api-endpoint.workers.e2e.example/" {
		t.Fatalf("unexpected endpoint outputs: %+v", outs1)
	}
	if outs1["custom_domain_hostname"] != "api.example.com" ||
		outs1["custom_domain_url"] != "https://api.example.com/" {
		t.Fatalf("unexpected custom domain outputs: %+v", outs1)
	}
	if outs1["public_svc_url"] != "https://e2e-public-svc.apps.e2e.example" {
		t.Fatalf("unexpected public_svc_url output: %+v", outs1["public_svc_url"])
	}
	if outs1["private_svc_url"] != nil {
		t.Fatalf("expected nil private_svc_url, got: %#v", outs1["private_svc_url"])
	}

	// Verify all 19 Form URLs were actually created on the FakeHost!
	createdForms := map[string]bool{}
	for _, r := range host.Resources() {
		createdForms[r.Form] = true
	}
	for _, formURL := range edgev1.URLs() {
		if !createdForms[formURL] {
			t.Fatalf("Form %s was not created on FakeHost", formURL)
		}
	}

	workerVerIDv1 := outs1["worker_version_id"].(string)
	ctrIDv1 := outs1["container_id"].(string)
	svcIDv1 := outs1["public_svc_id"].(string)
	privateSvcID := outs1["private_svc_id"].(string)
	cronIDv1 := outs1["cron_id"].(string)

	// Verify FakeHost received exact v1 Write-Only secrets!
	if got, ok := host.LastPrivateInputs(workerVerIDv1); !ok || got["API_SECRET"] != workerSecretV1 {
		t.Fatalf("FakeHost worker_version v1 secrets = %+v (%v)", got, ok)
	}
	if got, ok := host.LastPrivateInputs(ctrIDv1); !ok || got["DB_PASSWORD"] != ctrSecretV1 {
		t.Fatalf("FakeHost container v1 secrets = %+v (%v)", got, ok)
	}
	if got, ok := host.LastPrivateInputs(svcIDv1); !ok || got["SERVICE_SECRET"] != svcSecretV1 {
		t.Fatalf("FakeHost container_service v1 secrets = %+v (%v)", got, ok)
	}

	// Verify terraform.tfstate NEVER contains any secret and private_inputs_wo is always null!
	assertCleanState := func(dir, label string, secrets ...string) {
		t.Helper()
		stateBytes, err := os.ReadFile(filepath.Join(dir, "terraform.tfstate"))
		if err != nil {
			t.Fatalf("%s: read terraform.tfstate: %v", label, err)
		}
		stateStr := string(stateBytes)
		for _, secret := range secrets {
			if strings.Contains(stateStr, secret) {
				t.Fatalf("%s: SECURITY VIOLATION: secret %q leaked into terraform.tfstate!", label, secret)
			}
		}
		var doc struct {
			Resources []struct {
				Type      string `json:"type"`
				Name      string `json:"name"`
				Instances []struct {
					Attributes map[string]any `json:"attributes"`
				} `json:"instances"`
			} `json:"resources"`
		}
		if err := json.Unmarshal(stateBytes, &doc); err != nil {
			t.Fatalf("%s: parse state: %v", label, err)
		}
		for _, r := range doc.Resources {
			for _, inst := range r.Instances {
				if val, exists := inst.Attributes["private_inputs_wo"]; exists && val != nil {
					t.Fatalf("%s: %s.%s stored non-null private_inputs_wo: %#v", label, r.Type, r.Name, val)
				}
			}
		}
	}
	assertCleanState(workDir, "after initial apply", workerSecretV1, ctrSecretV1, svcSecretV1)

	// 5. Verify zero drift with `tofu plan -detailed-exitcode` (exit 0).
	if out, code := runTofuIn(workDir, "plan", "-detailed-exitcode", "-no-color"); code != 0 {
		t.Fatalf("expected zero drift (exit 0), got exit %d:\n%s", code, out)
	}

	// 6. Verify semantic equality: reorder vars_json keys & normalize hostname spelling -> STILL zero drift!
	pSemantic := p1
	pSemantic.varsJSON = `{"A_COUNT":1.0,"Z_FLAG":true}`
	pSemantic.customHost = "api.example.com"
	if err := os.WriteFile(mainTF, []byte(renderFullStack(pSemantic)), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, code := runTofuIn(workDir, "plan", "-detailed-exitcode", "-no-color"); code != 0 {
		t.Fatalf("expected zero drift on semantically equivalent vars_json & hostname, got exit %d:\n%s", code, out)
	}

	// 7. Rotate private_inputs_wo_version on edge_worker_version (replace!), edge_container (in-place!),
	//    and edge_container_service (in-place with scale update!), plus update edge_worker_cron_trigger.spec.cron in place!
	p2 := pSemantic
	p2.workerVer = "2"
	p2.workerSecret = workerSecretV2
	p2.ctrVer = "2"
	p2.ctrSecret = ctrSecretV2
	p2.svcVer = "2"
	p2.svcSecret = svcSecretV2
	p2.svcMaxInst = 5
	p2.cronExpr = "15 4 * * *"
	if err := os.WriteFile(mainTF, []byte(renderFullStack(p2)), 0o600); err != nil {
		t.Fatal(err)
	}

	planFile := filepath.Join(workDir, "rotate.tfplan")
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

	// edge_worker_version MUST replace (create_before_destroy => ["create", "delete"]).
	wvActions := actionsByAddr["edge_worker_version.v1"]
	if !slices.Equal(wvActions, []string{"create", "delete"}) && !slices.Equal(wvActions, []string{"delete", "create"}) {
		t.Fatalf("edge_worker_version.v1 rotation actions = %v, want replace", wvActions)
	}
	// edge_container MUST update in place!
	if got := actionsByAddr["edge_container.backend"]; !slices.Equal(got, []string{"update"}) {
		t.Fatalf("edge_container.backend rotation actions = %v, want [update]", got)
	}
	// edge_container_service MUST update in place!
	if got := actionsByAddr["edge_container_service.public_api"]; !slices.Equal(got, []string{"update"}) {
		t.Fatalf("edge_container_service.public_api rotation actions = %v, want [update]", got)
	}
	// edge_worker_cron_trigger MUST update in place!
	if got := actionsByAddr["edge_worker_cron_trigger.nightly"]; !slices.Equal(got, []string{"update"}) {
		t.Fatalf("edge_worker_cron_trigger.nightly actions = %v, want [update]", got)
	}
	// edge_worker_deployment MUST update in place to reference the replaced worker_version!
	if got := actionsByAddr["edge_worker_deployment.live"]; !slices.Equal(got, []string{"update"}) {
		t.Fatalf("edge_worker_deployment.live actions = %v, want [update]", got)
	}

	// Apply rotation plan!
	if out, code := runTofuIn(workDir, "apply", "-auto-approve", "-no-color", planFile); code != 0 {
		t.Fatalf("rotation apply failed (exit %d):\n%s", code, out)
	}

	outs2 := readOutputs(workDir)
	workerVerIDv2 := outs2["worker_version_id"].(string)
	ctrIDv2 := outs2["container_id"].(string)
	ctrGen2 := outs2["container_generation"].(float64)
	svcIDv2 := outs2["public_svc_id"].(string)
	svcGen2 := outs2["public_svc_generation"].(float64)
	cronIDv2 := outs2["cron_id"].(string)
	cronGen2 := outs2["cron_generation"].(float64)

	if workerVerIDv2 == workerVerIDv1 {
		t.Fatalf("edge_worker_version was not replaced on secret rotation: id stayed %q", workerVerIDv2)
	}
	if ctrIDv2 != ctrIDv1 || ctrGen2 != 2 {
		t.Fatalf("edge_container was not updated in place: id=%q (want %q) gen=%v (want 2)", ctrIDv2, ctrIDv1, ctrGen2)
	}
	if svcIDv2 != svcIDv1 || svcGen2 != 2 {
		t.Fatalf("edge_container_service was not updated in place: id=%q (want %q) gen=%v (want 2)", svcIDv2, svcIDv1, svcGen2)
	}
	if outs2["public_svc_url"] != "https://e2e-public-svc.apps.e2e.example" {
		t.Fatalf("public_svc_url changed unexpectedly after in-place update: %+v", outs2["public_svc_url"])
	}
	if cronIDv2 != cronIDv1 || cronGen2 != 2 {
		t.Fatalf("edge_worker_cron_trigger was not updated in place: id=%q (want %q) gen=%v (want 2)", cronIDv2, cronIDv1, cronGen2)
	}
	if got, ok := host.LastPrivateInputs(workerVerIDv2); !ok || got["API_SECRET"] != workerSecretV2 {
		t.Fatalf("FakeHost worker_version v2 secrets = %+v (%v)", got, ok)
	}
	if got, ok := host.LastPrivateInputs(ctrIDv2); !ok || got["DB_PASSWORD"] != ctrSecretV2 {
		t.Fatalf("FakeHost container v2 secrets = %+v (%v)", got, ok)
	}
	if got, ok := host.LastPrivateInputs(svcIDv2); !ok || got["SERVICE_SECRET"] != svcSecretV2 {
		t.Fatalf("FakeHost container_service v2 secrets = %+v (%v)", got, ok)
	}

	assertCleanState(workDir, "after rotation", workerSecretV1, workerSecretV2, ctrSecretV1, ctrSecretV2, svcSecretV1, svcSecretV2)

	// Verify zero drift again after rotation!
	if out, code := runTofuIn(workDir, "plan", "-detailed-exitcode", "-no-color"); code != 0 {
		t.Fatalf("expected zero drift after rotation (exit 0), got exit %d:\n%s", code, out)
	}

	// 8. Pure-UID `tofu import` in a separate workspace + zero-drift plan!
	importDir := t.TempDir()
	importHCL := `terraform {
  required_providers {
    edge = {
      source = "registry.terraform.io/takos-inc/edge"
    }
  }
}

provider "edge" {}

resource "edge_module_worker" "api" {
  name = "e2e-api"
}

resource "edge_worker_endpoint" "api" {
  name = "e2e-api-endpoint"
  spec = {
    worker = { resource_uid = edge_module_worker.api.id }
  }
}

resource "edge_worker_custom_domain" "api" {
  name = "e2e-api-domain"
  spec = {
    worker   = { resource_uid = edge_module_worker.api.id }
    hostname = "API.Example.COM."
  }
}

resource "edge_container" "backend" {
  name = "e2e-backend"
  spec = {
    image             = "ghcr.io/example/backend:1.0.0@sha256:4444444444444444444444444444444444444444444444444444444444444444"
    http_port         = 8080
    health_path       = "/healthz"
    workload_revision = "rev-1"
    environment = {
      LOG_LEVEL = "info"
    }
    required_sensitive_vars = ["DB_PASSWORD"]
    outbound_internet       = false
  }
}

resource "edge_container_service" "public_api" {
  name = "e2e-public-svc"
  spec = {
    image       = "ghcr.io/example/service@sha256:5555555555555555555555555555555555555555555555555555555555555555"
    port        = 8080
    health_path = "/healthz"
    environment = {
      NODE_ENV = "production"
    }
    required_sensitive_vars = ["SERVICE_SECRET"]
    ingress                 = "public"
    outbound_internet       = true
    scale = {
      min_instances           = 0
      max_instances           = 5
      concurrency             = 16
      request_timeout_seconds = 300
    }
  }
}

resource "edge_container_service" "private_worker" {
  name = "e2e-private-svc"
  spec = {
    image       = "ghcr.io/example/internal@sha256:6666666666666666666666666666666666666666666666666666666666666666"
    port        = 8080
    health_path = "/healthz"
  }
}
`
	if err := os.WriteFile(filepath.Join(importDir, "main.tf"), []byte(importHCL), 0o600); err != nil {
		t.Fatal(err)
	}

	imports := [][2]string{
		{"edge_module_worker.api", outs2["worker_id"].(string)},
		{"edge_worker_endpoint.api", outs2["endpoint_id"].(string)},
		{"edge_worker_custom_domain.api", outs2["custom_domain_id"].(string)},
		{"edge_container.backend", ctrIDv2},
		{"edge_container_service.public_api", svcIDv2},
		{"edge_container_service.private_worker", privateSvcID},
	}
	for _, imp := range imports {
		if out, code := runTofuIn(importDir, "import", "-no-color", imp[0], imp[1]); code != 0 {
			t.Fatalf("tofu import %s %s failed (exit %d):\n%s", imp[0], imp[1], code, out)
		}
	}
	assertCleanState(importDir, "after pure-UID import", workerSecretV1, workerSecretV2, ctrSecretV1, ctrSecretV2, svcSecretV1, svcSecretV2)
	if out, code := runTofuIn(importDir, "plan", "-detailed-exitcode", "-no-color"); code != 0 {
		t.Fatalf("expected zero drift after pure-UID import (exit 0), got exit %d:\n%s", code, out)
	}

	// 9. Destroy full stack cleanly in primary workspace!
	if out, code := runTofuIn(workDir, "destroy", "-auto-approve", "-no-color"); code != 0 {
		t.Fatalf("tofu destroy failed (exit %d):\n%s", code, out)
	}
	if remaining := host.Resources(); len(remaining) != 0 {
		t.Fatalf("expected 0 remaining resources on FakeHost after destroy, got %d: %+v", len(remaining), remaining)
	}
}
