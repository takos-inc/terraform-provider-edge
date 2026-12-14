---
page_title: "edge_container_service Resource - edge"
subcategory: "Edge Forms 1.0.0"
description: |-
  Standalone serverless digest-pinned OCI HTTP service with scale-to-zero, public or private ingress, and Write-Only in-place secret rotation on a Takoform v1 Host.
---

# edge_container_service

Manages a **ContainerService** Resource
(`https://edge.forms.takoform.com/forms/ContainerService/1.0.0/`) on a Takoform v1
(`takoform.com/v1`) Host.

`edge_container_service` deploys and operates a standalone, stateless,
digest-pinned OCI HTTP service independently of `edge_module_worker`:

- **Scale-to-zero & autoscaling** (`spec.scale`, defaulting to `min_instances = 0`,
  `max_instances = 2`, `concurrency = 8`, `request_timeout_seconds = 300`).
- **Public HTTPS or private ingress** (`spec.ingress = "public" | "private"`).
  Public services expose a stable Host-assigned HTTPS origin in the `url`
  attribute; private services emit an empty `output` (`url = null`).
- **Offering-owned capacity:** CPU and memory classes are selected through
  Settlement Offerings (`offering_id`), keeping `spec` portable across managed
  serverless backends and self-hosted OCI runtimes.
- **In-place rollouts & secret rotation:** All `spec` fields and Write-Only
  `private_inputs_wo` secrets update **in place** without replacing the Resource
  or changing its public `url`.

For the frozen Worker-attached private container contract
(`Container/1.0.0`), use [`edge_container`](container.md).

## Example Usage

```hcl
variable "database_url" {
  type      = string
  sensitive = true
  ephemeral = true
}

variable "session_secret" {
  type      = string
  sensitive = true
  ephemeral = true
}

resource "edge_container_service" "backend" {
  name = "api-service"

  spec = {
    image       = "ghcr.io/example/backend@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
    port        = 8080
    health_path = "/healthz"

    environment = {
      NODE_ENV  = "production"
      LOG_LEVEL = "info"
    }

    required_sensitive_vars = ["DATABASE_URL", "SESSION_SECRET"]
    ingress                 = "public"
    outbound_internet       = true

    scale = {
      min_instances           = 0
      max_instances           = 2
      concurrency             = 8
      request_timeout_seconds = 300
    }
  }

  private_inputs_wo = {
    DATABASE_URL   = var.database_url
    SESSION_SECRET = var.session_secret
  }
  private_inputs_wo_version = "1"
}

output "service_url" {
  value = edge_container_service.backend.url
}
```

## Write-Only `private_inputs_wo`

Secret values are never placed in `spec` or Terraform/OpenTofu state:

1. Declare only secret **names** in `spec.required_sensitive_vars` (up to 64
   uppercase ASCII identifiers matching `^[A-Z][A-Z0-9_]{0,63}$`, not `PORT`,
   not prefixed with `CLOUDFLARE_` or `TAKOFORM_`, and distinct from
   `spec.environment` keys).
2. Provide the secret **values** in `private_inputs_wo` paired with a non-empty
   `private_inputs_wo_version` string (`1..128` UTF-8 characters).
3. On create, adding new names to `spec.required_sensitive_vars`, or bumping
   `private_inputs_wo_version`, the provider validates exact key parity and
   delivers all values in `privateInputs` (`1..16384` Unicode scalar values per
   entry, no NUL characters, `<= 65536` UTF-8 bytes total) **in place**.
4. Updating public fields or removing names from `spec.required_sensitive_vars`
   without changing `private_inputs_wo_version` (and with `force_update` unset
   or `false`) omits `privateInputs` so the Host preserves retained secrets for
   remaining keys. Setting `force_update = true` re-delivers configured
   `private_inputs_wo` even without bumping `private_inputs_wo_version`.
5. `private_inputs_wo` and `private_inputs_wo_version` cannot be set when
   `spec.required_sensitive_vars` is empty.

## Schema

### Required

- `name` (String) Portable Takoform Resource name (`1..128` ASCII letters,
  digits, `.`, `_`, or `-`, starting with an ASCII letter or digit). Forces
  replacement.
- `spec` (Attributes) Typed public desired input (all fields mutable in place).
  See [below for nested schema](#nestedatt--spec).

### Optional

- `client_reference` (String) Caller-supplied correlation identifier (UTF-8, at
  most 128 Unicode scalar values). Generated automatically when omitted.
  Changing a configured value forces replacement.
- `private_inputs_wo` (Map of String, Write-Only, Sensitive) Write-only map of
  secret key/value pairs matching `spec.required_sensitive_vars`. Never stored
  in state. Must be paired with `private_inputs_wo_version`.
- `private_inputs_wo_version` (String) Non-empty version tag (`1..128` UTF-8
  characters) paired with `private_inputs_wo`. Stored in state to track
  rotations; changing this value delivers rotated secrets **in place**.
- `offering_id` (String) Settlement Offering ID (`settlement.offering.id`),
  selecting CPU, memory, and Host admission limits. Updated in place.
- `offering_revision` (String) Settlement Offering revision
  (`settlement.offering.revision`). Requires `offering_id`. Updated in place.
- `allowance_id` (String) Settlement Allowance ID (`settlement.allowanceId`).
  Defaults to provider `settlement_allowance_id` (`TAKOFORM_ALLOWANCE_ID`) for
  paid Offerings; omit for `free` Offerings. Updated in place.
- `force_update` (Boolean) When `true`, sends `force: true` on update.

### Read-Only

- `id` (String) Immutable Host-issued Resource UID.
- `url` (String) Stable public HTTPS URL assigned by the Host when
  `spec.ingress` is `"public"` (from `output.url`), or `null` for `"private"`
  services.
- `generation` (Number) Current desired-state generation on the Host.
- `confirmed_generation` (Number) Latest Host-confirmed generation.
- `phase` (String) Current Host lifecycle phase.
- `observed_json` (String) Strict JSON encoding of the Host's `observed` object.
- `output_json` (String) Strict JSON encoding of the Host's `output` object.
- `last_operation` (String) ID of the most recent Host Operation.
- `last_error_code` (String) Error code from `lastError`, or `null`.
- `last_error_message` (String) Redacted error message from `lastError`, or
  `null`.

<a id="nestedatt--spec"></a>
### Nested Schema for `spec`

Required:

- `image` (String) Digest-pinned OCI image reference with an explicit registry
  (`<registry>[:port]/<repository>[:tag]@sha256:<64-lowercase-hex>`, `1..512`
  characters; registry must be a valid DNS hostname or `localhost`). Mutable in
  place.
- `port` (Number) Container HTTP listening port (`1..65535`). The runtime
  supplies `PORT` and the application listens on `0.0.0.0`. Mutable in place.
- `health_path` (String) Absolute HTTP health probe path (`/` or `/...`,
  `1..2048` characters, no `.`/`..` path traversal or control characters;
  Host requires a `2xx` GET response before routing traffic). Mutable in place.

Optional:

- `environment` (Map of String) Up to 64 public environment variables (default
  `{}`). Keys must match `^[A-Za-z_][A-Za-z0-9_]{0,63}$`, cannot be `PORT` or
  begin with `CLOUDFLARE_` or `TAKOFORM_`, and values must be `0..4096`
  characters without NUL. Mutable in place.
- `required_sensitive_vars` (Set of String) Up to 64 uppercase ASCII secret
  names (`^[A-Z][A-Z0-9_]{0,63}$`, default `[]`), not `PORT`, not prefixed with
  `CLOUDFLARE_` or `TAKOFORM_`, and distinct from `spec.environment` keys.
  Mutable in place.
- `ingress` (String) Service ingress mode: `"public"` or `"private"` (default
  `"private"`). Mutable in place.
- `outbound_internet` (Boolean) Whether outbound public internet access is
  enabled for the service (default `false`). Mutable in place.
- `scale` (Attributes) Autoscaling, concurrency, and timeout settings (all
  fields optional with portable defaults). See
  [below for nested schema](#nestedatt--spec--scale). Mutable in place.

<a id="nestedatt--spec--scale"></a>
### Nested Schema for `spec.scale`

Optional:

- `min_instances` (Number) Minimum warm instances (`0..100`, default `0` for
  scale-to-zero). Mutable in place.
- `max_instances` (Number) Maximum concurrent instances (`1..1000`, default `2`;
  must be greater than or equal to `min_instances`). Mutable in place.
- `concurrency` (Number) Maximum concurrent requests per instance (`1..1000`,
  default `8`). Mutable in place.
- `request_timeout_seconds` (Number) Maximum request duration in seconds
  (`1..3600`, default `300`). Mutable in place.

## Import

Import an existing `edge_container_service` using its exact Host-issued
Resource UID:

```sh
tofu import edge_container_service.backend <resource_uid>
```

On import, `private_inputs_wo` and `private_inputs_wo_version` remain `null`;
existing Host-retained secrets stay intact while `private_inputs_wo_version`
remains unset in configuration. Adding a new name to
`spec.required_sensitive_vars`, configuring a non-null
`private_inputs_wo_version` after import, or bumping
`private_inputs_wo_version` delivers the full secret map in place.
