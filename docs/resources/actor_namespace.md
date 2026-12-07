---
page_title: "edge_actor_namespace Resource - edge"
subcategory: "Edge Forms 1.0.0"
description: |-
  Stateful actor namespace binding a class exported by a ModuleWorker on a Takoform v1 Host.
---

# edge_actor_namespace

Manages an **ActorNamespace** Resource
(`https://edge.forms.takoform.com/forms/ActorNamespace/1.0.0/`) on a Takoform
v1 (`takoform.com/v1`) Host.

`edge_actor_namespace` declares a stateful actor namespace backed by an
ECMAScript class exported from an [`edge_module_worker`](module_worker.md) and
bindable via `spec.actor_bindings` on
[`edge_worker_version`](worker_version.md). Any change to `spec` forces
replacement.

## Example Usage

```hcl
resource "edge_actor_namespace" "rooms" {
  name = "chat-rooms"

  spec = {
    worker = {
      resource_uid = edge_module_worker.api.id
    }
    class_name = "ChatRoom"
  }
}
```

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
  reference (`{ resource_uid = string }`). Forces replacement.
- `class_name` (String) Strict ECMAScript binding identifier exported by the
  Worker (`^[A-Za-z_$][A-Za-z0-9_$]{0,63}$`, non-reserved). Forces replacement.

## Import

Import an existing `edge_actor_namespace` using its exact Host-issued Resource
UID:

```sh
tofu import edge_actor_namespace.rooms <resource_uid>
```
