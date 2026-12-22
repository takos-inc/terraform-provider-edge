---
page_title: "edge_sqlite_migration Resource - edge"
description: |-
  Manages a Takoform Edge SQLiteMigration 2.0.0 Resource applying an ordered SHA-256-pinned SQL migration manifest to a SQLiteDatabase.
---

# edge_sqlite_migration (Resource)

Manages a `SQLiteMigration` Resource (`https://edge.forms.takoform.com/forms/SQLiteMigration/2.0.0/`).
Executes an ordered manifest of `.sql` files against a `SQLiteDatabase` and
verifies applied checksums on updates. Deleting this Resource does not drop
tables or delete the database.

## Example Usage

```hcl
resource "edge_sqlite_migration" "schema" {
  name = "app-schema"

  spec = {
    database = { resource_uid = edge_sqlite_database.main.id }
    manifest = {
      url    = "https://artifacts.example.com/schema-v2/schema-manifest.json"
      sha256 = "3333333333333333333333333333333333333333333333333333333333333333"
    }
    ledger_table = "_takoform_migrations"
  }
}
```

## Schema

### Required

- `name` (String) Immutable Resource name.
- `spec` (Object):
  - `database` (Object, Required, Forces replacement) `{ resource_uid }` referencing the target `SQLiteDatabase`.
  - `manifest` (Object, Required) `{ url, sha256 }` referencing the ordered SQL migration manifest JSON. Updated in place when appending new files.
  - `ledger_table` (String, Optional, Forces replacement) Ledger table name (default `"_takoform_migrations"`).

### Read-Only

- `id`, `generation`, `phase`, `confirmed_generation`, `observed_json`, `output_json`, `last_operation`, `last_error_code`, `last_error_message`.

## Import

```sh
tofu import edge_sqlite_migration.schema <resource_uid>
```
