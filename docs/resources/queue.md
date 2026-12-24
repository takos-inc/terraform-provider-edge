---
page_title: "edge_queue Resource - edge"
description: |-
  Manages a Takoform Edge Queue 2.0.0 Resource providing an at-least-once asynchronous message queue.
---

# edge_queue (Resource)

Manages a `Queue` Resource (`https://edge.forms.takoform.com/forms/Queue/2.0.0/`).
Provisions a durable, at-least-once asynchronous message queue aligned to
`Queue.send()` and `Queue.sendBatch()`.

## Example Usage

```hcl
resource "edge_queue" "jobs" {
  name = "app-jobs"

  spec = {
    message_retention_seconds = 345600
  }
}
```

## Schema

### Required

- `name` (String) Immutable Resource name.
- `spec` (Object):
  - `message_retention_seconds` (Number, Optional) Message retention in seconds (`60..1209600`, default `345600`). Updated in place.

### Read-Only

- `id`, `generation`, `phase`, `confirmed_generation`, `observed_json`, `output_json`, `last_operation`, `last_error_code`, `last_error_message`.

## Import

```sh
tofu import edge_queue.jobs <resource_uid>
```
