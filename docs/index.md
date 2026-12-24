---
page_title: "Edge Provider"
description: |-
  Manage all 11 Takoform Edge Forms 2.0.0 (edge.forms.takoform.com) on any compatible Takoform v1 (takoform.com/v1) Host with OpenTofu or Terraform.
---

# Edge Provider

The `edge` provider (`takos-inc/edge`) provides typed OpenTofu and Terraform
resources for all 11 Edge Forms `2.0.0`
(`https://edge.forms.takoform.com/forms/<Kind>/2.0.0/`) against any compatible
Takoform v1 (`takoform.com/v1`) Host over Plugin Protocol v6.

The Host runs workloads, enforces credentials, and handles Settlement. This
provider handles typed HCL schemas, plan-time validation, Write-Only secret
delivery (`private_inputs_wo`), generation-fenced updates, pure-UID import, and
zero-drift state tracking.

For arbitrary Takoform v1 Forms (`takoform_resource`) and read-only data sources
(`data.takoform_host`, `data.takoform_offering`, `data.takoform_resource`), pair
with `takos-inc/takoform`. Both providers read the same `TAKOFORM_*` environment
variables.

## Example Usage

```hcl
terraform {
  required_version = ">= 1.11.0"

  required_providers {
    edge = {
      source  = "takos-inc/edge"
      version = ">= 2.0.0, < 3.0.0"
    }
  }
}

provider "edge" {}

resource "edge_kv_namespace" "cache" {
  name = "api-cache"
}

resource "edge_actor_namespace" "rooms" {
  name = "api-rooms"
  spec = {
    class_name = "ChatRoom"
  }
}

resource "edge_worker" "api" {
  name = "api"
  spec = {
    compatibility_date  = "2026-12-01"
    compatibility_flags = ["nodejs_compat"]
    code = {
      manifest = {
        url    = "https://artifacts.example.com/api-v2/worker-manifest.json"
        sha256 = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
      }
    }
    bindings = {
      kv     = { CACHE = { resource_uid = edge_kv_namespace.cache.id } }
      actors = { ROOMS = { resource_uid = edge_actor_namespace.rooms.id } }
    }
  }
}

output "api_url" {
  value = edge_worker.api.url
}
```

## Authentication and Discovery

On configure, the provider reads `GET /.well-known/takoform` from `endpoint`,
checks that `api == "takoform.com/v1"`, and routes API calls to the discovered
`baseUrl` on the same origin.

Provide a Bearer credential through one of two mutually exclusive options:

1. Static Bearer token (`TAKOFORM_TOKEN` or `token`).
2. Rotated token file (`TAKOFORM_TOKEN_FILE` or `token_file`), re-opened on
   every request from a `0600` regular file owned by the provider process user
   without symlinks or whitespace (POSIX only).

Non-loopback endpoints require HTTPS. For local loopback development
(`http://127.0.0.1:8787` or `http://[::1]:8787`), set
`allow_insecure_loopback = true` or `TAKOFORM_ALLOW_INSECURE_LOOPBACK=true`.

## Schema

### Optional

- `endpoint` (String) Exact Takoform v1 Host origin without path, query,
  fragment, or userinfo. Required via this attribute or `TAKOFORM_ENDPOINT`.
- `host_api_root` (String) Exact Host API base URL without a trailing slash on
  the same origin as `endpoint`. Also read from `TAKOFORM_HOST_API_ROOT`.
- `token` (String, Sensitive) Static Bearer token. Also read from
  `TAKOFORM_TOKEN`. Mutually exclusive with `token_file`.
- `token_file` (String) Path to a `0600` regular file containing a Bearer token
  (POSIX only). Also read from `TAKOFORM_TOKEN_FILE`.
- `settlement_allowance_id` (String) Default Settlement Allowance ID used for
  paid (`metered` or `included`) Offerings when a resource omits `allowance_id`.
  Never injected for `free` Offerings. Also read from `TAKOFORM_ALLOWANCE_ID`.
- `allow_insecure_loopback` (Boolean) Allows plain `http://` only for loopback
  endpoints. Also read from `TAKOFORM_ALLOW_INSECURE_LOOPBACK`.

## Write-Only `private_inputs_wo`

[`edge_worker`](resources/worker.md) and [`edge_container`](resources/container.md)
deliver secrets using OpenTofu/Terraform 1.11+ Write-Only attributes:

1. Declare secret names in `spec.required_secrets` (and optional
   `spec.registry_auth_secret` on `edge_container`). Names must match
   `^[A-Z][A-Z0-9_]{0,63}$` and must not start with `TAKOFORM_` or
   `CLOUDFLARE_`.
2. Supply secret values in `private_inputs_wo` paired with a non-empty
   `private_inputs_wo_version` string (`1..128` UTF-8 characters). Secret values
   never enter state and are redacted from diagnostics.
3. Per Takoform Core Protocol Section 8, omitting `private_inputs_wo` on an
   in-place update keeps confirmed secrets on the Host, while bumping
   `private_inputs_wo_version` sends a full replacement map containing every
   declared secret key.

## Resources (11 Edge Forms `2.0.0`)

| Resource | Exact Form URL | Update Behavior |
| --- | --- | --- |
| [`edge_worker`](resources/worker.md) | `https://edge.forms.takoform.com/forms/Worker/2.0.0/` | All fields and `private_inputs_wo` mutable in place; outputs `hostname`, `url` |
| [`edge_custom_domain`](resources/custom_domain.md) | `https://edge.forms.takoform.com/forms/CustomDomain/2.0.0/` | `target` and `tls_min_version` mutable in place; `hostname` forces replace; outputs `hostname`, `url` |
| [`edge_sqlite_database`](resources/sqlite_database.md) | `https://edge.forms.takoform.com/forms/SQLiteDatabase/2.0.0/` | Immutable (`location_hint` forces replace) |
| [`edge_sqlite_migration`](resources/sqlite_migration.md) | `https://edge.forms.takoform.com/forms/SQLiteMigration/2.0.0/` | `manifest` mutable in place; `database` and `ledger_table` force replace |
| [`edge_kv_namespace`](resources/kv_namespace.md) | `https://edge.forms.takoform.com/forms/KVNamespace/2.0.0/` | Identity only (empty spec) |
| [`edge_object_bucket`](resources/object_bucket.md) | `https://edge.forms.takoform.com/forms/ObjectBucket/2.0.0/` | Immutable (`location_hint` forces replace) |
| [`edge_queue`](resources/queue.md) | `https://edge.forms.takoform.com/forms/Queue/2.0.0/` | `message_retention_seconds` mutable in place |
| [`edge_queue_consumer`](resources/queue_consumer.md) | `https://edge.forms.takoform.com/forms/QueueConsumer/2.0.0/` | Tuning and `dead_letter_queue` mutable in place; `queue` and `worker` force replace |
| [`edge_cron_trigger`](resources/cron_trigger.md) | `https://edge.forms.takoform.com/forms/CronTrigger/2.0.0/` | `cron` mutable in place; `worker` forces replace |
| [`edge_actor_namespace`](resources/actor_namespace.md) | `https://edge.forms.takoform.com/forms/ActorNamespace/2.0.0/` | Immutable (`class_name` forces replace) |
| [`edge_container`](resources/container.md) | `https://edge.forms.takoform.com/forms/Container/2.0.0/` | Spec and `private_inputs_wo` mutable in place; `exposure` forces replace; outputs `url` when public |

## Importing Existing Resources

Every resource supports pure-UID import using its Host-issued Resource UID:

```sh
tofu import edge_worker.api <resource_uid>
tofu import edge_actor_namespace.rooms <resource_uid>
```
