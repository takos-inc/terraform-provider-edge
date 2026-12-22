---
page_title: "edge_sqlite_database Resource - edge"
description: |-
  Manages a Takoform Edge SQLiteDatabase 2.0.0 Resource providing an isolated D1Database-aligned SQLite database.
---

# edge_sqlite_database (Resource)

Manages a `SQLiteDatabase` Resource (`https://edge.forms.takoform.com/forms/SQLiteDatabase/2.0.0/`).
Provisions an isolated SQLite 3.45+ database with FTS5, JSON1, foreign keys,
and a `D1Database`-aligned runtime binding.

## Example Usage

```hcl
resource "edge_sqlite_database" "main" {
  name = "app-db"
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
tofu import edge_sqlite_database.main <resource_uid>
```
