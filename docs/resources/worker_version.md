---
page_title: "edge_worker_version Resource - edge"
subcategory: "Edge Forms 1.0.0"
description: |-
  Immutable Worker revision binding code, static assets, vars, Write-Only secrets, and Edge resources on a Takoform v1 Host.
---

# edge_worker_version

Manages an immutable **WorkerVersion** Resource
(`https://edge.forms.takoform.com/forms/WorkerVersion/1.0.0/`) on a Takoform v1
(`takoform.com/v1`) Host.

An `edge_worker_version` pins an immutable snapshot of a Worker's code bundle,
optional static assets, handlers, public variables (`vars_json`), declared
secret names (`required_sensitive_vars`), and resource bindings. Any change to
`spec` or `private_inputs_wo_version` forces replacement. Use
`lifecycle { create_before_destroy = true }` alongside
[`edge_worker_deployment`](worker_deployment.md) for zero-downtime rollouts and
secret rotations.

## Example Usage

```hcl
variable "api_secret" {
  type      = string
  sensitive = true
  ephemeral = true
}

resource "edge_worker_version" "api_v1" {
  name = "api-v1"

  spec = {
    worker = {
      resource_uid = edge_module_worker.api.id
    }
    bundle = {
      resource_uid = edge_worker_bundle.api_v1.id
    }
    handlers = ["fetch"]
    vars_json = jsonencode({
      LOG_LEVEL = "info"
    })
    required_sensitive_vars = ["API_SECRET"]

    kv_bindings = [
      {
        name     = "CACHE"
        resource = { resource_uid = edge_kv_namespace.cache.id }
      }
    ]
    bucket_bindings = [
      {
        name     = "UPLOADS"
        resource = { resource_uid = edge_object_bucket.uploads.id }
      }
    ]
    assets = {
      bundle             = { resource_uid = edge_static_asset_bundle.web_v1.id }
      run_worker_first   = true
      not_found_handling = "single_page_application"
    }
  }

  private_inputs_wo = {
    API_SECRET = var.api_secret
  }
  private_inputs_wo_version = "1"

  lifecycle {
    create_before_destroy = true
  }
}
```

### Static-only WorkerVersion

To serve static assets without a Worker code bundle, omit `spec.bundle`, set
`spec.handlers = []`, leave `vars_json`, `required_sensitive_vars`, and all
binding sets empty, and configure `spec.assets` with `run_worker_first = false`.

## Write-Only `private_inputs_wo`

Secret values are never placed in `spec` or Terraform/OpenTofu state:

1. Declare only secret **names** in `spec.required_sensitive_vars` (up to 64
   names matching `^[A-Z][A-Z0-9_]{0,63}$`, distinct from `vars_json` keys and
   all binding names).
2. Provide the secret **values** in `private_inputs_wo` paired with a non-empty
   `private_inputs_wo_version` string (`1..128` UTF-8 characters).
3. On create, the provider validates that `private_inputs_wo` keys exactly
   match `spec.required_sensitive_vars` (`1..16384` Unicode scalar values per
   value, no NUL characters, `<= 65536` UTF-8 bytes total) and sends them in
   `privateInputs`. `private_inputs_wo` is always `null` in state and redacted
   from diagnostics.
4. To rotate secrets, update `private_inputs_wo` and bump
   `private_inputs_wo_version`. Because WorkerVersions are immutable, changing
   `private_inputs_wo_version` forces replacement (if you enable
   `lifecycle { create_before_destroy = true }`, vary `name` per revision—for
   example `"api-v${var.secrets_version}"`—so the replacement can be created
   before the prior version is deleted).
5. `private_inputs_wo` and `private_inputs_wo_version` cannot be set when
   `spec.required_sensitive_vars` is empty.

## Schema

### Required

- `name` (String) Portable Takoform Resource name (`1..128` ASCII letters,
  digits, `.`, `_`, or `-`, starting with an ASCII letter or digit). Forces
  replacement.
- `spec` (Attributes) Typed public desired input (immutable; changes force
  replacement). See [below for nested schema](#nestedatt--spec).

### Optional

- `client_reference` (String) Caller-supplied correlation identifier (UTF-8, at
  most 128 Unicode scalar values). Generated automatically when omitted.
  Changing a configured value forces replacement.
- `private_inputs_wo` (Map of String, Write-Only, Sensitive) Write-only map of
  secret key/value pairs matching `spec.required_sensitive_vars`. Never stored
  in state. Must be paired with `private_inputs_wo_version`.
- `private_inputs_wo_version` (String) Non-empty version tag (`1..128` UTF-8
  characters) paired with `private_inputs_wo`. Stored in state to track
  rotations; changing this value forces replacement.
- `offering_id` (String) Settlement Offering ID (`settlement.offering.id`).
  Updated in place.
- `offering_revision` (String) Settlement Offering revision
  (`settlement.offering.revision`). Requires `offering_id`. Updated in place.
- `allowance_id` (String) Settlement Allowance ID (`settlement.allowanceId`).
  Defaults to provider `settlement_allowance_id` (`TAKOFORM_ALLOWANCE_ID`) for
  paid Offerings; omit for `free` Offerings. Updated in place.
- `force_update` (Boolean) When `true`, sends `force: true` on update.

### Read-Only

- `id` (String) Immutable Host-issued Resource UID.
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

- `worker` (Attributes) Target [`edge_module_worker`](module_worker.md)
  reference (`{ resource_uid = string }`).
- `handlers` (Set of String) Exported handlers from `"fetch"`, `"scheduled"`,
  and `"queue"` (`0..3` distinct values).

Optional:

- `bundle` (Attributes) Target [`edge_worker_bundle`](worker_bundle.md)
  reference (`{ resource_uid = string }`). Omit only for static-only versions.
- `vars_json` (String) Strict JSON object of public variables (default `"{}"`).
  Up to 64 keys per object (`^[A-Za-z][A-Za-z0-9._-]{0,63}$`), max nesting depth
  8, strings up to 8,192 characters, arrays up to 64 elements. Compared
  semantically so key ordering or whitespace differences produce no plan diff.
- `required_sensitive_vars` (Set of String) Up to 64 secret binding names
  (`^[A-Z][A-Z0-9_]{0,63}$`), default `[]`.
- `kv_bindings` (Set of Object) Up to 64 `{ name, resource = { resource_uid } }`
  bindings to [`edge_kv_namespace`](kv_namespace.md) resources.
- `bucket_bindings` (Set of Object) Up to 64 `{ name, resource = { resource_uid } }`
  bindings to [`edge_object_bucket`](object_bucket.md) resources.
- `sqlite_bindings` (Set of Object) Up to 64 `{ name, resource = { resource_uid } }`
  bindings to [`edge_sqlite_database`](sqlite_database.md) resources.
- `queue_producer_bindings` (Set of Object) Up to 64
  `{ name, resource = { resource_uid } }` bindings to
  [`edge_at_least_once_queue`](at_least_once_queue.md) resources.
- `service_bindings` (Set of Object) Up to 64 `{ name, resource = { resource_uid } }`
  bindings to [`edge_module_worker`](module_worker.md) resources.
- `actor_bindings` (Set of Object) Up to 64 `{ name, resource = { resource_uid } }`
  bindings to [`edge_actor_namespace`](actor_namespace.md) resources.
- `workflow_bindings` (Set of Object) Up to 64 `{ name, resource = { resource_uid } }`
  bindings to [`edge_durable_workflow`](durable_workflow.md) resources.
- `container_bindings` (Set of Object) Up to 64 `{ name, resource = { resource_uid } }`
  bindings to [`edge_container`](container.md) resources.
- `assets` (Attributes) Optional static asset serving configuration. See
  [below for nested schema](#nestedatt--spec--assets).

All binding `name` values must match `^[A-Za-z_$][A-Za-z0-9_$]{0,63}$`, and all
names across `vars_json`, `required_sensitive_vars`, and every binding set must
be unique within the Worker environment.

<a id="nestedatt--spec--assets"></a>
### Nested Schema for `spec.assets`

Required:

- `bundle` (Attributes) Target
  [`edge_static_asset_bundle`](static_asset_bundle.md) reference
  (`{ resource_uid = string }`).
- `run_worker_first` (Boolean) Whether requests execute the Worker `fetch`
  handler before static asset lookup. Setting `true` requires `"fetch"` in
  `spec.handlers`.
- `not_found_handling` (String) Asset fallback behavior: `"none"` or
  `"single_page_application"`.

## Import

Import an existing `edge_worker_version` using its exact Host-issued Resource
UID:

```sh
tofu import edge_worker_version.api_v1 <resource_uid>
```

On import, `private_inputs_wo` and `private_inputs_wo_version` remain `null`,
preserving zero drift when omitted from configuration.
