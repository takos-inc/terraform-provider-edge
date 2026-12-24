# terraform-provider-edge (`takos-inc/edge`)

OpenTofu and Terraform provider (Plugin Protocol v6) for all 11 Edge Forms `2.0.0` (`https://edge.forms.takoform.com/forms/<Kind>/2.0.0/`) on any compatible Takoform v1 (`takoform.com/v1`) Host.

## Installation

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
```

## Provider Configuration

| Attribute | Environment Variable | Purpose |
| --- | --- | --- |
| `endpoint` | `TAKOFORM_ENDPOINT` | Exact Takoform v1 Host origin (for example `https://host.example`). |
| `host_api_root` | `TAKOFORM_HOST_API_ROOT` | Exact Host API root URL without a trailing slash; must match Discovery `baseUrl`. |
| `token` | `TAKOFORM_TOKEN` | Static Bearer token (mutually exclusive with `token_file`). |
| `token_file` | `TAKOFORM_TOKEN_FILE` | Path to a `0600` regular file re-read on every request (POSIX only). |
| `settlement_allowance_id` | `TAKOFORM_ALLOWANCE_ID` | Default Settlement Allowance ID for paid (`metered` or `included`) Offerings; never injected for `free` Offerings. |
| `allow_insecure_loopback` | `TAKOFORM_ALLOW_INSECURE_LOOPBACK` | Opt-in `http://` for loopback endpoints only (`127.0.0.1`, `[::1]`, `localhost`). |

## Resources (11 Edge Forms `2.0.0`)

| Resource | Edge Form `2.0.0` | Mutability and Outputs |
| --- | --- | --- |
| `edge_worker` | `Worker` | Mutable in place (atomic blue/green cutover + Write-Only `private_inputs_wo`); outputs `hostname` and `url` |
| `edge_custom_domain` | `CustomDomain` | `target` and `tls_min_version` mutable in place; `hostname` forces replace; outputs `hostname` and `url` |
| `edge_sqlite_database` | `SQLiteDatabase` | Immutable (`location_hint` optional) |
| `edge_sqlite_migration` | `SQLiteMigration` | `manifest` mutable in place; `database` and `ledger_table` force replace |
| `edge_kv_namespace` | `KVNamespace` | Identity only (empty spec) |
| `edge_object_bucket` | `ObjectBucket` | Immutable (`location_hint` optional) |
| `edge_queue` | `Queue` | `message_retention_seconds` mutable in place |
| `edge_queue_consumer` | `QueueConsumer` | Tuning and `dead_letter_queue` mutable in place; `queue` and `worker` force replace |
| `edge_cron_trigger` | `CronTrigger` | `cron` mutable in place; `worker` forces replace |
| `edge_actor_namespace` | `ActorNamespace` | Immutable (`class_name` only; acyclic Layer-0 resource bound by `edge_worker`) |
| `edge_container` | `Container` | Spec and Write-Only `private_inputs_wo` mutable in place; `exposure` forces replace; outputs `url` when public |

## Examples and Reference

- [`examples/worker-app/main.tf`](examples/worker-app/main.tf): Full Edge v2 stack (Worker, storage, migrations, queue, cron, actor namespace, container, custom domain)
- [`examples/multi-provider/main.tf`](examples/multi-provider/main.tf): Composing `takos-inc/edge`, `takos-inc/takoform`, `cloudflare/cloudflare`, and `hashicorp/random`
- [`docs/index.md`](docs/index.md): Provider and resource reference

## Development

```sh
bun run check
```

## License

[MIT](LICENSE) - Copyright (c) 2026 Takos Inc.
