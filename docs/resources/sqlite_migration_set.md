---
page_title: "edge_sqlite_migration_set Resource - edge"
subcategory: "Edge Forms 1.0.0"
description: |-
  Immutable SQL migration bundle referenced by public HTTPS URL and SHA-256 digest.
---

# edge_sqlite_migration_set

Manages a **SQLiteMigrationSet** Resource
(`https://edge.forms.takoform.com/forms/SQLiteMigrationSet/1.0.0/`) on a
Takoform v1 (`takoform.com/v1`) Host.

`edge_sqlite_migration_set` registers an immutable SQL migration bundle
verified by its SHA-256 digest for application via
[`edge_sqlite_migration_application`](sqlite_migration_application.md). Any
change to `spec` forces replacement.

> **Takoserver artifact format:** Takoserver (`https://api.takoserver.com`)
> requires `spec.artifact.url` to return a direct HTTP 200 strict JSON manifest
> (for example `schema-manifest.json` with
> `{ "files": [{ "path": "migrations/0001_init.sql", "url", "sha256", "mediaType": "application/sql" }] }`)
> with zero 3xx redirects and `identity` encoding (not a `.tgz` tarball).
> `spec.artifact.sha256` must match the SHA-256 digest of the manifest JSON bytes.

## Example Usage

```hcl
resource "edge_sqlite_migration_set" "v1" {
  name = "app-migrations-v1"

  spec = {
    artifact = {
      url    = "https://artifacts.example.com/migrations-v1/schema-manifest.json"
      sha256 = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
    }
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

- `artifact` (Attributes) Immutable SQL migration manifest reference. Forces
  replacement. See [below for nested schema](#nestedatt--spec--artifact).

<a id="nestedatt--spec--artifact"></a>
### Nested Schema for `spec.artifact`

Required:

- `url` (String) Public HTTPS URL of the immutable artifact without
  credentials, query parameters, or fragment (`1..8192` characters; DNS host,
  no IP literals).
- `sha256` (String) Expected SHA-256 digest of the artifact as 64 lowercase
  hexadecimal characters.

## Import

Import an existing `edge_sqlite_migration_set` using its exact Host-issued
Resource UID:

```sh
tofu import edge_sqlite_migration_set.v1 <resource_uid>
```
