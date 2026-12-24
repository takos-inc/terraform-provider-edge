---
page_title: "edge_kv_namespace Resource - edge"
description: |-
  Manages a Takoform Edge KVNamespace 2.0.0 Resource providing an isolated key-value namespace.
---

# edge_kv_namespace (Resource)

Manages a `KVNamespace` Resource (`https://edge.forms.takoform.com/forms/KVNamespace/2.0.0/`).
Provisions an isolated key-value namespace aligned to `KVNamespace`.

## Example Usage

```hcl
resource "edge_kv_namespace" "cache" {
  name = "app-cache"
}
```

## Schema

### Required

- `name` (String) Immutable Resource name.

### Read-Only

- `id`, `generation`, `phase`, `confirmed_generation`, `observed_json`, `output_json`, `last_operation`, `last_error_code`, `last_error_message`.

## Import

```sh
tofu import edge_kv_namespace.cache <resource_uid>
```
