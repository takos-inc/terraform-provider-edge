---
page_title: "edge_container Resource - edge"
description: |-
  Manages a Takoform Edge Container 2.0.0 Resource running a digest-pinned Linux OCI workload behind private or public HTTP ingress.
---

# edge_container (Resource)

Manages a `Container` Resource (`https://edge.forms.takoform.com/forms/Container/2.0.0/`).
Runs a digest-pinned Linux OCI container behind managed HTTP ingress, exposed
either privately to bound `Worker` services (`exposure = "private"`) or
publicly over HTTPS (`exposure = "public"`). All fields except `exposure` update
in place with health-gated rolling replacement.

## Example Usage

```hcl
resource "edge_container" "backend" {
  name = "app-backend"

  spec = {
    image                  = "ghcr.io/example/backend@sha256:4444444444444444444444444444444444444444444444444444444444444444"
    exposure               = "private"
    port                   = 8080
    cpu                    = 0.5
    memory_mb              = 512
    disk_mb                = 1024
    shutdown_grace_seconds = 30
    ephemeral_instance     = false
    health_check = {
      path                    = "/healthz"
      timeout_seconds         = 5
      startup_timeout_seconds = 60
    }
    scaling = {
      min_instances = 0
      max_instances = 4
    }
    egress = "none"
    env = {
      LOG_LEVEL = "info"
    }
    required_secrets = ["DATABASE_URL"]
  }

  private_inputs_wo = {
    DATABASE_URL = var.database_url
  }
  private_inputs_wo_version = "1"
}
```

## Schema

### Required

- `name` (String) Immutable Resource name.
- `spec` (Object):
  - `image` (String, Required) Digest-pinned OCI reference (`<registry>/<repo>@sha256:<64-hex>`).
  - `exposure` (String, Required, Forces replacement) `"private"` or `"public"`.
  - `port` (Number, Required) Container HTTP port (`1..65535`).
  - `cpu` (Number, Required) Allocated vCPU count: `0.25`, `0.5`, `1`, `2`, or `4`.
  - `memory_mb` (Number, Required) Memory limit in MiB (`128..16384`).
  - `disk_mb` (Number, Optional) Ephemeral writable disk in MiB (`256..20480`, default `1024`).
  - `health_check` (Object, Required) `{ path, timeout_seconds (1..30, default 5), startup_timeout_seconds (5..300, default 60) }`.
  - `scaling` (Object, Optional) `{ min_instances (0..10, default 0), max_instances (1..100, default 1) }`.
  - `shutdown_grace_seconds` (Number, Optional) Graceful `SIGTERM` drain window (`5..900`, default `30`).
  - `ephemeral_instance` (Boolean, Optional) Enforces per-request fresh process and rootfs isolation; requires `scaling.min_instances = 0` (default `false`).
  - `egress` (String, Required) `"none"`, `"internet"`, or `"allowlist"`.
  - `egress_allowlist` (Set of String, Optional) `1..64` public DNS hostnames or public unicast IPs/CIDRs; required when `egress = "allowlist"` and omitted otherwise.
  - `env` (Map of String, Optional) Up to 128 plain environment variables (each value at most 5120 UTF-8 bytes).
  - `required_secrets` (Set of String, Optional) Up to 64 uppercase secret names supplied via `private_inputs_wo` without `TAKOFORM_` or `CLOUDFLARE_` prefix.
  - `registry_auth_secret` (String, Optional) Secret name in `private_inputs_wo` (without `TAKOFORM_` or `CLOUDFLARE_` prefix) for private OCI registry pulls only; its value must be UTF-8 JSON formatted as `{"username":"...","password":"..."}` or `{"bearer":"..."}`. Names across `env`, `required_secrets`, and `registry_auth_secret` must be distinct.

### Optional

- `private_inputs_wo`, `private_inputs_wo_version`, `client_reference`, `force_update`, `offering_id`, `offering_revision`, `allowance_id`.

### Read-Only

- `id` (String) Host-assigned Resource UID.
- `url` (String) Public HTTPS URL when `exposure = "public"`, or `null` when `"private"`.
- `generation`, `phase`, `confirmed_generation`, `observed_json`, `output_json`, `last_operation`, `last_error_code`, `last_error_message`.

## Import

```sh
tofu import edge_container.backend <resource_uid>
```
