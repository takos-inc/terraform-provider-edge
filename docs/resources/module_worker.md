---
page_title: "edge_module_worker Resource - edge"
subcategory: "Edge Forms 1.0.0"
description: |-
  Stable logical identity of an ES Module Worker on a Takoform v1 Host.
---

# edge_module_worker

Manages a **ModuleWorker** Resource
(`https://edge.forms.takoform.com/forms/ModuleWorker/1.0.0/`) on a Takoform v1
(`takoform.com/v1`) Host.

`edge_module_worker` establishes the stable logical identity of an ES Module
Worker. Code, bindings, traffic routing, endpoints, custom domains, cron
triggers, actor namespaces, and durable workflows attach to this resource by
its Host-issued `id` (`resource_uid`). This Form has an empty spec (`{}`).

## Example Usage

```hcl
resource "edge_module_worker" "api" {
  name = "api"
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

Import an existing `edge_module_worker` using its exact Host-issued Resource
UID:

```sh
tofu import edge_module_worker.api <resource_uid>
```
