# terraform-provider-edge (`takos-inc/edge`)

OpenTofu and Terraform provider (Plugin Protocol v6) for all **19 Edge Forms `1.0.0`** (`https://edge.forms.takoform.com/forms/<Kind>/1.0.0/`) on any compatible **Takoform v1** (`takoform.com/v1`) Host.

- **Published registry release:** `v1.0.1` ([Terraform Registry](https://registry.terraform.io/providers/takos-inc/edge/latest) · [OpenTofu Registry](https://search.opentofu.org/provider/takos-inc/edge/latest); `edge_container_service` is added on `main` for the next release)
- **SDK & composition:** Built on [`takos-inc/takoform-provider-sdk-go`](https://github.com/takos-inc/takoform-provider-sdk-go) (`v1.0.1`). Shares the `TAKOFORM_*` environment contract with [`takos-inc/takoform`](https://github.com/takos-inc/terraform-provider-takoform) (generic `takoform_resource` and Host/Offering/Resource data sources) and composes with third-party providers via plain string UIDs.

## Requirements

- **OpenTofu `>= 1.11.0`** or **Terraform `>= 1.11.0`** (required for Write-Only `private_inputs_wo`)
- **Go `>= 1.25.0`** (building from source)

## Quick Start

```hcl
terraform {
  required_version = ">= 1.11.0"

  required_providers {
    edge = {
      source  = "takos-inc/edge"
      version = ">= 1.0.1, < 2.0"
    }
  }
}

# Reads TAKOFORM_ENDPOINT, TAKOFORM_TOKEN (or TAKOFORM_TOKEN_FILE),
# and TAKOFORM_ALLOWANCE_ID (required for metered Offerings such as Takoserver) from the environment.
provider "edge" {}

variable "api_secret" {
  type      = string
  sensitive = true
  ephemeral = true
}

resource "edge_kv_namespace" "cache" {
  name = "api-cache"
}

resource "edge_module_worker" "api" {
  name = "api"
}

resource "edge_worker_bundle" "v1" {
  name = "api-bundle-v1"

  spec = {
    # Takoserver requires a direct HTTP 200 strict JSON manifest (zero redirects,
    # identity encoding; not a .tgz tarball), with sha256 matching the manifest bytes.
    artifact = {
      url    = "https://artifacts.example.com/api-v1/worker-manifest.json"
      sha256 = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
    }
  }
}

resource "edge_worker_version" "v1" {
  # Include the version tag in name when using create_before_destroy = true
  # so the replacement WorkerVersion can coexist with the prior revision.
  name = "api-v1"

  spec = {
    worker                  = { resource_uid = edge_module_worker.api.id }
    bundle                  = { resource_uid = edge_worker_bundle.v1.id }
    handlers                = ["fetch"]
    vars_json               = jsonencode({ LOG_LEVEL = "info" })
    required_sensitive_vars = ["API_SECRET"]
    kv_bindings = [
      {
        name     = "CACHE"
        resource = { resource_uid = edge_kv_namespace.cache.id }
      }
    ]
  }

  # Write-Only secrets: delivered directly to the Host on apply,
  # never written to state, and redacted from all diagnostics.
  private_inputs_wo = {
    API_SECRET = var.api_secret
  }
  private_inputs_wo_version = "1"

  lifecycle {
    create_before_destroy = true
  }
}

resource "edge_worker_deployment" "live" {
  name = "api-live"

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

resource "edge_worker_endpoint" "api" {
  name = "api-endpoint"

  spec = {
    worker = { resource_uid = edge_module_worker.api.id }
  }

  # Ensure an active WorkerDeployment exists before creating the endpoint,
  # and destroy the endpoint before destroying the deployment.
  depends_on = [edge_worker_deployment.live]
}

output "api_url" {
  value = edge_worker_endpoint.api.url
}
```

> **Note for Takoserver (`https://api.takoserver.com`):**
> - **Allowance required:** Takoserver meters Edge Forms against an organization Settlement Allowance, including the `$1.50/month` free personal org credit. Create or look up an Allowance in Takoserver and export `TAKOFORM_ALLOWANCE_ID` before running `tofu apply`.
> - **Direct HTTP 200 JSON manifests:** `edge_worker_bundle`, `edge_sqlite_migration_set`, and `edge_static_asset_bundle` URLs must point to direct HTTP 200 strict JSON manifests (`worker-manifest.json`, `schema-manifest.json`, `assets-manifest.json`) with zero 3xx redirects and `identity` encoding (not `.tgz` tarballs).

```sh
export TAKOFORM_ENDPOINT="https://api.takoserver.com"
export TAKOFORM_TOKEN="<bearer-token>"
export TAKOFORM_ALLOWANCE_ID="<allowance-id>"
export TF_VAR_api_secret="<secret-value>"

tofu init
tofu plan
tofu apply
```

## Unified Environment Configuration

All Takoform SDK-based providers (`takos-inc/edge`, `takos-inc/takoform`, and third-party Form providers) share identical environment variables so a single Host requires zero repeated `provider` blocks:

| Attribute | Environment Variable | Description |
| --- | --- | --- |
| `endpoint` | `TAKOFORM_ENDPOINT` | Exact Host origin (e.g. `https://api.takoserver.com`). Required via attribute or env. |
| `host_api_root` | `TAKOFORM_HOST_API_ROOT` | Optional exact API base URL without trailing slash (must match Discovery `baseUrl`). |
| `token` | `TAKOFORM_TOKEN` | Static Bearer token (mutually exclusive with `token_file`). |
| `token_file` | `TAKOFORM_TOKEN_FILE` | Path to a `0600` regular file re-read on every request (POSIX only). |
| `settlement_allowance_id` | `TAKOFORM_ALLOWANCE_ID` | Default Settlement Allowance ID for metered/included Offerings (required on Takoserver, including the `$1.50/month` free personal org credit; never injected for `free` Offerings). |
| `allow_insecure_loopback` | `TAKOFORM_ALLOW_INSECURE_LOOPBACK` | Opt-in `http://` for loopback endpoints only (`127.0.0.1`, `[::1]`, `localhost`). |

## Resources (19 Edge Forms `1.0.0`)

| Resource | Edge Form `1.0.0` | Mutability & Notes |
| --- | --- | --- |
| `edge_module_worker` | `ModuleWorker` | Identity only (empty spec) |
| `edge_worker_bundle` | `WorkerBundle` | Immutable artifact spec |
| `edge_worker_version` | `WorkerVersion` | Immutable spec + Write-Only `private_inputs_wo` (rotations force replace) |
| `edge_worker_deployment` | `WorkerDeployment` | `spec.versions` mutable in place; `spec.worker` forces replace |
| `edge_worker_endpoint` | `WorkerEndpoint` | Immutable spec; outputs `hostname` and `url` |
| `edge_worker_cron_trigger` | `WorkerCronTrigger` | `spec.cron` mutable in place; `spec.worker` forces replace |
| `edge_worker_custom_domain` | `WorkerCustomDomain` | Immutable spec (semantic DNS equality); outputs `hostname` and `url` |
| `edge_static_asset_bundle` | `StaticAssetBundle` | Immutable artifact spec |
| `edge_kv_namespace` | `EdgeKVNamespace` | Identity only (empty spec) |
| `edge_object_bucket` | `ObjectBucket` | Identity only (empty spec) |
| `edge_sqlite_database` | `SQLiteDatabase` | Identity only (empty spec) |
| `edge_sqlite_migration_set` | `SQLiteMigrationSet` | Immutable artifact spec |
| `edge_sqlite_migration_application` | `SQLiteMigrationApplication` | Immutable spec |
| `edge_at_least_once_queue` | `AtLeastOnceQueue` | Mutable in place |
| `edge_queue_consumer` | `QueueConsumer` | Tuning & `dead_letter_queue` mutable in place; `worker` & `queue` force replace |
| `edge_actor_namespace` | `ActorNamespace` | Immutable spec |
| `edge_durable_workflow` | `DurableWorkflow` | Immutable spec |
| `edge_container` | `Container` | All spec fields + Write-Only `private_inputs_wo` mutable in place |
| `edge_container_service` | `ContainerService` | Standalone serverless OCI HTTP service; all spec fields + Write-Only `private_inputs_wo` mutable in place; outputs `url` for public ingress |

## Multi-Provider Composition

Takoform v1 Resource references are plain string UIDs and all SDK providers read `TAKOFORM_*`, so `takos-inc/edge` works in one HCL graph alongside `takos-inc/takoform`, `cloudflare/cloudflare`, `hashicorp/aws`, and `hashicorp/random`:

- [`examples/worker-app/main.tf`](examples/worker-app/main.tf) — Edge Worker + storage + queue + cron + container stack
- [`examples/multi-provider/main.tf`](examples/multi-provider/main.tf) — `takos-inc/edge`, `takos-inc/takoform`, `cloudflare/cloudflare`, and `hashicorp/random`
- [`docs/index.md`](docs/index.md) — Registry provider and resource reference

## Development

```sh
gofmt -l .
go vet ./...
go test -race -count=1 ./...
```

## License

[MIT](LICENSE) — Copyright (c) 2026 Takos Inc.
