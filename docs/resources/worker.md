---
page_title: "edge_worker Resource - edge"
description: |-
  Manages a Takoform Edge Worker 2.0.0 Resource with code, static assets, typed bindings, Write-Only secrets, and atomic blue/green updates.
---

# edge_worker (Resource)

Manages a `Worker` Resource (`https://edge.forms.takoform.com/forms/Worker/2.0.0/`).
A `Worker` owns deployable ES module code, static assets, runtime bindings,
Write-Only secrets, and a Host-assigned HTTPS endpoint. Updates run in place
with atomic blue/green cutover.

## Example Usage

```hcl
resource "edge_worker" "api" {
  name = "app-api"

  spec = {
    compatibility_date  = "2026-12-01"
    compatibility_flags = ["nodejs_compat"]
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
      APP_ENV = "production"
    }
    required_secrets = ["API_SECRET"]
    bindings = {
      sqlite   = { DB = { resource_uid = edge_sqlite_database.main.id } }
      kv       = { CACHE = { resource_uid = edge_kv_namespace.cache.id } }
      actors   = { ROOMS = { resource_uid = edge_actor_namespace.rooms.id } }
      services = { BACKEND = { resource_uid = edge_container.backend.id } }
    }
  }

  private_inputs_wo = {
    API_SECRET = var.api_secret
  }
  private_inputs_wo_version = "1"
}
```

## Schema

### Required

- `name` (String) Immutable Resource name unique within the Principal namespace.
- `spec` (Object) Desired Worker configuration (at least one of `code` or `assets` required):
  - `compatibility_date` (String, Required) UTC date in `YYYY-MM-DD` format.
  - `compatibility_flags` (Set of String, Optional) Sorted unique `workerd` compatibility flags (default `[]`).
  - `code` (Object, Optional) `{ manifest = { url, sha256 } }`.
  - `assets` (Object, Optional) `{ manifest = { url, sha256 }, binding, run_worker_first, html_handling, not_found_handling }`.
    `html_handling` accepts `"auto-trailing-slash"` (default), `"drop-trailing-slash"`, `"force-trailing-slash"`, or `"none"`.
    `not_found_handling` accepts `"none"` (default), `"single-page-application"`, or `"404-page"`.
    `binding` and `run_worker_first = true` require `code`.
  - `vars` (Map of String, Optional) Up to 128 plain environment variables (each at most 5120 UTF-8 bytes).
  - `required_secrets` (Set of String, Optional) Up to 64 uppercase secret names supplied via `private_inputs_wo` without `TAKOFORM_` or `CLOUDFLARE_` prefix.
  - `bindings` (Object, Optional, requires `code`) Maps of binding name to `{ resource_uid }` under `sqlite`, `kv`, `buckets`, `queues`, `actors`, `actor_clients`, and `services`. All names across `vars`, `required_secrets`, `assets.binding`, and `bindings.*` must be distinct.

### Optional

- `private_inputs_wo` (Map of String, Write-Only, Sensitive) Secret values delivered on create or when `private_inputs_wo_version` changes.
- `private_inputs_wo_version` (String) Rotation marker paired with `private_inputs_wo`.
- `client_reference`, `force_update`, `offering_id`, `offering_revision`, `allowance_id`.

### Read-Only

- `id` (String) Host-assigned Resource UID.
- `hostname` (String) Host-assigned DNS hostname (`output.hostname`).
- `url` (String) Host-assigned HTTPS URL (`output.url`).
- `generation`, `phase`, `confirmed_generation`, `observed_json`, `output_json`, `last_operation`, `last_error_code`, `last_error_message`.

## Import

```sh
tofu import edge_worker.api <resource_uid>
```
