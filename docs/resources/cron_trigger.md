---
page_title: "edge_cron_trigger Resource - edge"
description: |-
  Manages a Takoform Edge CronTrigger 2.0.0 Resource running a Worker scheduled handler on a UTC cron schedule.
---

# edge_cron_trigger (Resource)

Manages a `CronTrigger` Resource (`https://edge.forms.takoform.com/forms/CronTrigger/2.0.0/`).
Attaches one 5-field UTC cron schedule to a live `Worker`'s
`scheduled(controller, env, ctx)` handler.

## Example Usage

```hcl
resource "edge_cron_trigger" "nightly" {
  name = "app-nightly"

  spec = {
    worker = { resource_uid = edge_worker.api.id }
    cron   = "0 3 * * *"
  }
}
```

## Schema

### Required

- `name` (String) Immutable Resource name.
- `spec` (Object):
  - `worker` (Object, Required, Forces replacement) `{ resource_uid }` referencing the target `Worker`.
  - `cron` (String, Required) Valid 5-field UTC cron expression (`minute hour dom mon dow`, supporting `*`, `,`, `-`, `/`, `JAN-DEC`, `SUN-SAT`, Vixie union rules; no `@` aliases, seconds, or `L`/`W`/`#`/`?`/`7`). Updated in place.

### Read-Only

- `id`, `generation`, `phase`, `confirmed_generation`, `observed_json`, `output_json`, `last_operation`, `last_error_code`, `last_error_message`.

## Import

```sh
tofu import edge_cron_trigger.nightly <resource_uid>
```
