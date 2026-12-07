---
page_title: "edge_at_least_once_queue Resource - edge"
subcategory: "Edge Forms 1.0.0"
description: |-
  Durable at-least-once message queue for Edge Workers on a Takoform v1 Host.
---

# edge_at_least_once_queue

Manages an **AtLeastOnceQueue** Resource
(`https://edge.forms.takoform.com/forms/AtLeastOnceQueue/1.0.0/`) on a Takoform
v1 (`takoform.com/v1`) Host.

`edge_at_least_once_queue` provides durable at-least-once message delivery that
can be produced to via `spec.queue_producer_bindings` on
[`edge_worker_version`](worker_version.md) and consumed via
[`edge_queue_consumer`](queue_consumer.md). All `spec` fields update **in
place**.

## Example Usage

```hcl
resource "edge_at_least_once_queue" "jobs" {
  name = "background-jobs"

  spec = {
    delivery_delay_seconds    = 0
    message_retention_seconds = 345600
  }
}
```

## Schema

### Required

- `name` (String) Portable Takoform Resource name (`1..128` ASCII letters,
  digits, `.`, `_`, or `-`, starting with an ASCII letter or digit). Forces
  replacement.
- `spec` (Attributes) Typed public desired input (mutable in place). See
  [below for nested schema](#nestedatt--spec).

### Optional

- `client_reference` (String) Caller-supplied correlation identifier (UTF-8, at
  most 128 Unicode scalar values). Generated automatically when omitted.
  Changing a configured value forces replacement.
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

- `message_retention_seconds` (Number) Retention period in seconds for
  undelivered messages (`60..1209600`). Mutable in place.

Optional:

- `delivery_delay_seconds` (Number) Default delay in seconds before newly
  enqueued messages become visible to consumers (`0..43200`, default `0`).
  Mutable in place.

## Import

Import an existing `edge_at_least_once_queue` using its exact Host-issued
Resource UID:

```sh
tofu import edge_at_least_once_queue.jobs <resource_uid>
```
