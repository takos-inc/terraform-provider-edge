---
page_title: "edge_object_bucket Resource - edge"
description: |-
  Manages a Takoform Edge ObjectBucket 2.0.0 Resource providing a private R2Bucket-aligned object bucket.
---

# edge_object_bucket (Resource)

Manages an `ObjectBucket` Resource (`https://edge.forms.takoform.com/forms/ObjectBucket/2.0.0/`).
Provisions an isolated private object bucket supporting `httpMetadata`,
`customMetadata`, conditional ETag writes (`onlyIf`), range reads, and bulk
delete.

## Example Usage

```hcl
resource "edge_object_bucket" "uploads" {
  name = "app-uploads"
  spec = {}
}
```

## Schema

### Required

- `name` (String) Immutable Resource name.
- `spec` (Object):
  - `location_hint` (String, Optional, Forces replacement) Non-binding region hint (`1..32` ASCII letters, digits, `.`, `_`, or `-`).

### Read-Only

- `id`, `generation`, `phase`, `confirmed_generation`, `observed_json`, `output_json`, `last_operation`, `last_error_code`, `last_error_message`.

## Import

```sh
tofu import edge_object_bucket.uploads <resource_uid>
```
