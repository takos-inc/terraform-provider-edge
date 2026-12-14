---
page_title: "Edge Provider"
description: |-
  Manage all 19 Takoform Edge Forms 1.0.0 (edge.forms.takoform.com) on any compatible Takoform v1 (takoform.com/v1) Host with OpenTofu or Terraform.
---

# Edge Provider

The `edge` provider (`takos-inc/edge`, published on
[Terraform Registry](https://registry.terraform.io/providers/takos-inc/edge/latest)
and [OpenTofu Registry](https://search.opentofu.org/provider/takos-inc/edge/latest))
provides typed OpenTofu and Terraform resources for all **19 Edge Forms `1.0.0`**
(`https://edge.forms.takoform.com/forms/<Kind>/1.0.0/`) against any compatible
**Takoform v1** (`takoform.com/v1`) Host over Plugin Protocol v6.

The Host executes workloads, manages placement, enforces credentials, and
handles Settlement. This provider handles typed HCL schemas, plan-time
validation, Write-Only secret delivery (`private_inputs_wo`), generation-fenced
updates, pure-UID import, and zero-drift state tracking.

For arbitrary Takoform v1 Forms (`takoform_resource`) and read-only data sources
(`data.takoform_host`, `data.takoform_offering`, `data.takoform_resource`), pair
with [`takos-inc/takoform`](https://registry.terraform.io/providers/takos-inc/takoform/latest)
([OpenTofu Registry](https://search.opentofu.org/provider/takos-inc/takoform/latest)).
Both providers read the same `TAKOFORM_*` environment variables.

## Example Usage

```hcl
terraform {
  required_version = ">= 1.11.0"

  required_providers {
    edge = {
      source  = "takos-inc/edge"
      version = ">= 1.0.1, < 2.0"
    }
    takoform = {
      source  = "takos-inc/takoform"
      version = ">= 1.0.1, < 2.0"
    }
  }
}

# Both providers share TAKOFORM_ENDPOINT, TAKOFORM_TOKEN, and TAKOFORM_ALLOWANCE_ID.
provider "edge" {}
provider "takoform" {}

resource "edge_module_worker" "api" {
  name = "api"
}

resource "edge_kv_namespace" "cache" {
  name = "api-cache"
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
  name = "api-v1"

  spec = {
    worker   = { resource_uid = edge_module_worker.api.id }
    bundle   = { resource_uid = edge_worker_bundle.v1.id }
    handlers = ["fetch"]
    kv_bindings = [
      {
        name     = "CACHE"
        resource = { resource_uid = edge_kv_namespace.cache.id }
      }
    ]
  }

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
    worker = {
      resource_uid = edge_module_worker.api.id
    }
  }

  # Ensure an active WorkerDeployment exists before creating the endpoint,
  # and destroy the endpoint before destroying the deployment.
  depends_on = [edge_worker_deployment.live]
}

output "api_url" {
  value = edge_worker_endpoint.api.url
}
```

Initialize, plan, and apply with OpenTofu or Terraform (Takoserver at
`https://api.takoserver.com` meters Edge Forms against an organization
Allowance, including the `$1.50/month` free personal org credit, so export
`TAKOFORM_ALLOWANCE_ID` alongside `TAKOFORM_ENDPOINT` and `TAKOFORM_TOKEN`):

```sh
export TAKOFORM_ENDPOINT="https://api.takoserver.com"
export TAKOFORM_TOKEN="<bearer-token>"
export TAKOFORM_ALLOWANCE_ID="<allowance-id>"

tofu init
tofu plan
tofu apply
```

## Authentication & Discovery

On configure, the provider reads `GET /.well-known/takoform` from `endpoint`,
verifies `api == "takoform.com/v1"`, and routes API calls to the discovered
`baseUrl` (which must share the exact origin of `endpoint`).

Supply your Bearer credential through one of two mutually exclusive paths:

1. **Static Bearer token (`TAKOFORM_TOKEN` or `token`)**: Suitable for CI,
   local shells, and Windows. Prefer `TAKOFORM_TOKEN` to keep tokens out of HCL
   and `.tfvars` files.
2. **Rotated token file (`TAKOFORM_TOKEN_FILE` or `token_file`)**: Suitable for
   runners rotating credentials via atomic file replacement. The file is
   re-opened on every authenticated request, must be a `0600` regular file owned
   by the provider process user without symlinks or whitespace, and is supported
   on POSIX platforms.

### Local Loopback Development

Non-loopback endpoints strictly require HTTPS. For local development against a
loopback Host (for example `http://127.0.0.1:8787` or `http://[::1]:8787`), set
`allow_insecure_loopback = true` or `TAKOFORM_ALLOW_INSECURE_LOOPBACK=true`:

```hcl
provider "edge" {
  endpoint                = "http://127.0.0.1:8787"
  allow_insecure_loopback = true
}
```

## Schema

### Optional

- `endpoint` (String) Exact Takoform v1 Host origin (for example
  `https://host.example`) with no path, query, fragment, or userinfo. Required
  via this attribute or `TAKOFORM_ENDPOINT`.
- `host_api_root` (String) Exact Host API base URL without a trailing slash,
  sharing the same origin as `endpoint`. When set, must match Discovery
  `baseUrl`. May also be set via `TAKOFORM_HOST_API_ROOT`.
- `token` (String, Sensitive) Static Bearer token. May also be set via
  `TAKOFORM_TOKEN`. Mutually exclusive with `token_file` /
  `TAKOFORM_TOKEN_FILE`.
- `token_file` (String) Path to a private `0600` regular file containing a
  Bearer token, re-read on every authenticated Host request (POSIX only). May
  also be set via `TAKOFORM_TOKEN_FILE`. Mutually exclusive with `token` /
  `TAKOFORM_TOKEN`.
- `settlement_allowance_id` (String) Default Settlement Allowance ID used for
  paid (`metered` or `included`) Offerings when a resource omits `allowance_id`.
  Required on metered Hosts such as Takoserver (`https://api.takoserver.com`),
  including when staying within the `$1.50/month` free personal org credit.
  Never injected for `free` Offerings. May also be set via
  `TAKOFORM_ALLOWANCE_ID`.
- `allow_insecure_loopback` (Boolean) When `true`, allows plain `http://` only
  for explicit IPv4, IPv6, or `localhost` loopback endpoints. Non-loopback
  endpoints always require HTTPS. May also be set via
  `TAKOFORM_ALLOW_INSECURE_LOOPBACK`.

## Write-Only `private_inputs_wo` (Secrets)

[`edge_worker_version`](resources/worker_version.md),
[`edge_container`](resources/container.md), and
[`edge_container_service`](resources/container_service.md) deliver runtime secrets using
OpenTofu/Terraform 1.11+ **Write-Only** attributes:

1. Declare only secret **names** in `spec.required_sensitive_vars` (uppercase
   ASCII identifiers `^[A-Z][A-Z0-9_]{0,63}$`, at most 64 names).
2. Pass secret **values** in `private_inputs_wo` (`map(string)`, `WriteOnly`,
   `Sensitive`) paired with a non-empty `private_inputs_wo_version` string
   (`1..128` UTF-8 characters, for example `"1"` or `"2026-12-07"`).
3. Secret values are delivered directly to the Host in the `privateInputs`
   request field, **never written to state** (`private_inputs_wo` is always
   `null` in state), and redacted as `[REDACTED]` from all diagnostics.
4. Rotate secrets by updating `private_inputs_wo` and bumping
   `private_inputs_wo_version`:
   - On `edge_worker_version`, bumping `private_inputs_wo_version` forces
     replacement (use `lifecycle { create_before_destroy = true }` for
     zero-downtime swaps).
   - On `edge_container` and `edge_container_service`, bumping
     `private_inputs_wo_version` updates secrets **in place** without replacing
     the resource.

```hcl
variable "db_url" {
  type      = string
  sensitive = true
  ephemeral = true
}

resource "edge_container" "api" {
  name = "api-backend"

  spec = {
    image                   = "ghcr.io/example/api@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
    http_port               = 8080
    health_path             = "/healthz"
    workload_revision       = "rev-1"
    required_sensitive_vars = ["DATABASE_URL"]
  }

  private_inputs_wo = {
    DATABASE_URL = var.db_url
  }
  private_inputs_wo_version = "1"
}
```

## Settlement (`offering_id`, `offering_revision`, `allowance_id`)

On Hosts advertising the Takoform v1 **Settlement Profile**, every resource
exposes optional, computed `offering_id`, `offering_revision`, and
`allowance_id` attributes:

- When `offering_id` is omitted and the Host advertises exactly one active
  Offering for the Form, the provider auto-selects it.
- For `metered` or `included` Offerings, `allowance_id` falls back to provider
  `settlement_allowance_id` (`TAKOFORM_ALLOWANCE_ID`).
- For `free` Offerings, omit `allowance_id`; the provider never injects a
  default Allowance for `free` Offerings.
- Changes to billing attributes apply **in place** via
  `POST {root}/resources/{uid}/billing`.

## Resources (19 Edge Forms `1.0.0`)

| Resource | Exact Form URL | Update Behavior |
| --- | --- | --- |
| [`edge_module_worker`](resources/module_worker.md) | `https://edge.forms.takoform.com/forms/ModuleWorker/1.0.0/` | Identity only (empty spec) |
| [`edge_worker_bundle`](resources/worker_bundle.md) | `https://edge.forms.takoform.com/forms/WorkerBundle/1.0.0/` | Immutable spec (forces replace) |
| [`edge_worker_version`](resources/worker_version.md) | `https://edge.forms.takoform.com/forms/WorkerVersion/1.0.0/` | Immutable spec & `private_inputs_wo` (forces replace) |
| [`edge_worker_deployment`](resources/worker_deployment.md) | `https://edge.forms.takoform.com/forms/WorkerDeployment/1.0.0/` | `spec.versions` mutable in place; `spec.worker` forces replace |
| [`edge_worker_endpoint`](resources/worker_endpoint.md) | `https://edge.forms.takoform.com/forms/WorkerEndpoint/1.0.0/` | Immutable spec; outputs `hostname` and `url` |
| [`edge_worker_cron_trigger`](resources/worker_cron_trigger.md) | `https://edge.forms.takoform.com/forms/WorkerCronTrigger/1.0.0/` | `spec.cron` mutable in place; `spec.worker` forces replace |
| [`edge_worker_custom_domain`](resources/worker_custom_domain.md) | `https://edge.forms.takoform.com/forms/WorkerCustomDomain/1.0.0/` | Immutable spec (semantic DNS equality); outputs `hostname` and `url` |
| [`edge_static_asset_bundle`](resources/static_asset_bundle.md) | `https://edge.forms.takoform.com/forms/StaticAssetBundle/1.0.0/` | Immutable spec (forces replace) |
| [`edge_kv_namespace`](resources/kv_namespace.md) | `https://edge.forms.takoform.com/forms/EdgeKVNamespace/1.0.0/` | Identity only (empty spec) |
| [`edge_object_bucket`](resources/object_bucket.md) | `https://edge.forms.takoform.com/forms/ObjectBucket/1.0.0/` | Identity only (empty spec) |
| [`edge_sqlite_database`](resources/sqlite_database.md) | `https://edge.forms.takoform.com/forms/SQLiteDatabase/1.0.0/` | Identity only (empty spec) |
| [`edge_sqlite_migration_set`](resources/sqlite_migration_set.md) | `https://edge.forms.takoform.com/forms/SQLiteMigrationSet/1.0.0/` | Immutable spec (forces replace) |
| [`edge_sqlite_migration_application`](resources/sqlite_migration_application.md) | `https://edge.forms.takoform.com/forms/SQLiteMigrationApplication/1.0.0/` | Immutable spec (forces replace) |
| [`edge_at_least_once_queue`](resources/at_least_once_queue.md) | `https://edge.forms.takoform.com/forms/AtLeastOnceQueue/1.0.0/` | Spec mutable in place |
| [`edge_queue_consumer`](resources/queue_consumer.md) | `https://edge.forms.takoform.com/forms/QueueConsumer/1.0.0/` | Tuning & `dead_letter_queue` mutable in place; `worker` & `queue` force replace |
| [`edge_actor_namespace`](resources/actor_namespace.md) | `https://edge.forms.takoform.com/forms/ActorNamespace/1.0.0/` | Immutable spec (forces replace) |
| [`edge_durable_workflow`](resources/durable_workflow.md) | `https://edge.forms.takoform.com/forms/DurableWorkflow/1.0.0/` | Immutable spec (forces replace) |
| [`edge_container`](resources/container.md) | `https://edge.forms.takoform.com/forms/Container/1.0.0/` | Spec & `private_inputs_wo` mutable in place |
| [`edge_container_service`](resources/container_service.md) | `https://edge.forms.takoform.com/forms/ContainerService/1.0.0/` | Standalone serverless OCI HTTP service; spec & `private_inputs_wo` mutable in place; outputs `url` for public ingress |

## Importing Existing Resources

Every resource supports pure-UID import using its Host-issued Resource UID:

```sh
tofu import edge_module_worker.api <resource_uid>
tofu import edge_worker_version.v1 <resource_uid>
```

On import, the provider validates that the Resource's exact Form URL matches
the Terraform resource type and adopts all public attributes without reading or
storing secret values.
