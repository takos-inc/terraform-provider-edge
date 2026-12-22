---
page_title: "edge_custom_domain Resource - edge"
description: |-
  Manages a Takoform Edge CustomDomain 2.0.0 Resource attaching a custom HTTPS hostname to a Worker or public Container.
---

# edge_custom_domain (Resource)

Manages a `CustomDomain` Resource (`https://edge.forms.takoform.com/forms/CustomDomain/2.0.0/`).
Attaches one public HTTPS hostname and managed TLS certificate to a `Worker` or
public `Container`. `create` finishes promptly into `idle` with DNS setup
records in `output_json`.

## Example Usage

```hcl
resource "edge_custom_domain" "api" {
  name = "app-domain"

  spec = {
    hostname        = "app.example.com"
    target          = { resource_uid = edge_worker.api.id }
    tls_min_version = "1.2"
  }
}
```

## Schema

### Required

- `name` (String) Immutable Resource name.
- `spec` (Object):
  - `hostname` (String, Required, Forces replacement) Public DNS hostname (`<= 253` ASCII chars, no trailing dot, IP literal, wildcard, or reserved local/test suffix). Compared case-insensitively.
  - `target` (Object, Required) `{ resource_uid }` referencing a `Worker` or public `Container`. Updated in place.
  - `tls_min_version` (String, Optional) Minimum TLS version: `"1.2"` (default) or `"1.3"`. Updated in place.

### Read-Only

- `id` (String) Host-assigned Resource UID.
- `hostname` (String) Canonical lowercase hostname (`output.hostname`).
- `url` (String) Canonical HTTPS URL (`output.url`).
- `generation`, `phase`, `confirmed_generation`, `observed_json`, `output_json`, `last_operation`, `last_error_code`, `last_error_message`.

## Import

```sh
tofu import edge_custom_domain.api <resource_uid>
```
