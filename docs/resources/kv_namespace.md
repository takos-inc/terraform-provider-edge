---
page_title: "edge_kv_namespace Resource - edge"
subcategory: "Edge Forms 1.0.0"
description: |-
  Globally accessible key-value namespace bound to Edge Workers on a Takoform v1 Host.
---

# edge_kv_namespace

Manages an **EdgeKVNamespace** Resource
(`https://edge.forms.takoform.com/forms/EdgeKVNamespace/1.0.0/`) on a Takoform
v1 (`takoform.com/v1`) Host.

`edge_kv_namespace` provisions a key-value namespace that can be bound into
[`edge_worker_version`](worker_version.md) via `spec.kv_bindings`. This Form
has an empty spec (`{}`).

## Example Usage

```hcl
resource "edge_kv_namespace" "cache" {
  name = "api-cache"
}
```

## Schema

### Required

- `name` (String) Portable Takoform Resource name (`1..128` ASCII letters,
  digits, `.`, `_`, or `-`, starting with an ASCII letter or digit). Forces
  replacement.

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

## Import

Import an existing `edge_kv_namespace` using its exact Host-issued Resource
UID:

```sh
tofu import edge_kv_namespace.cache <resource_uid>
```
