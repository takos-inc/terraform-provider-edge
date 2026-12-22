---
page_title: "edge_queue_consumer Resource - edge"
description: |-
  Manages a Takoform Edge QueueConsumer 2.0.0 Resource delivering Queue batches to a Worker queue handler.
---

# edge_queue_consumer (Resource)

Manages a `QueueConsumer` Resource (`https://edge.forms.takoform.com/forms/QueueConsumer/2.0.0/`).
Connects a `Queue` to a `Worker`'s `queue(batch, env, ctx)` handler with
batching, retries, concurrency limits, and optional dead-letter routing.

## Example Usage

```hcl
resource "edge_queue_consumer" "jobs" {
  name = "app-jobs-consumer"

  spec = {
    queue                     = { resource_uid = edge_queue.jobs.id }
    worker                    = { resource_uid = edge_worker.api.id }
    dead_letter_queue         = { resource_uid = edge_queue.jobs_dlq.id }
    max_batch_size            = 10
    max_batch_timeout_seconds = 5
    max_retries               = 3
    retry_delay_seconds       = 30
    max_concurrency           = 4
  }
}
```

## Schema

### Required

- `name` (String) Immutable Resource name.
- `spec` (Object):
  - `queue` (Object, Required, Forces replacement) `{ resource_uid }` referencing the source `Queue`.
  - `worker` (Object, Required, Forces replacement) `{ resource_uid }` referencing the consumer `Worker`.
  - `dead_letter_queue` (Object, Optional) `{ resource_uid }` referencing a distinct dead-letter `Queue`. Updated in place.
  - `max_batch_size` (Number, Optional) `1..100`, default `10`. Updated in place.
  - `max_batch_timeout_seconds` (Number, Optional) `0..60`, default `5`. Updated in place.
  - `max_retries` (Number, Optional) `0..100`, default `3`. Updated in place.
  - `retry_delay_seconds` (Number, Optional) `0..43200`, default `0`. Updated in place.
  - `max_concurrency` (Number, Optional) `1..100`. Updated in place.

### Read-Only

- `id`, `generation`, `phase`, `confirmed_generation`, `observed_json`, `output_json`, `last_operation`, `last_error_code`, `last_error_message`.

## Import

```sh
tofu import edge_queue_consumer.jobs <resource_uid>
```
