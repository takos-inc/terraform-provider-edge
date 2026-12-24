---
page_title: "edge_actor_namespace Resource - edge"
description: |-
  Manages a Takoform Edge ActorNamespace 2.0.0 Resource owning an isolated namespace of stateful actors.
---

# edge_actor_namespace (Resource)

Manages an `ActorNamespace` Resource (`https://edge.forms.takoform.com/forms/ActorNamespace/2.0.0/`).
Owns an isolated namespace of single-threaded stateful actors (Durable Objects)
with transactional KV, embedded SQLite, alarms, and WebSocket Hibernation.

`ActorNamespace` holds no outgoing reference to `Worker`. Create it first and
bind it from the owning `Worker` via `spec.bindings.actors` (and optionally
from client `Worker` resources via `spec.bindings.actor_clients`).

## Example Usage

```hcl
resource "edge_actor_namespace" "rooms" {
  name = "app-rooms"

  spec = {
    class_name = "ChatRoom"
  }
}
```

## Schema

### Required

- `name` (String) Immutable Resource name.
- `spec` (Object):
  - `class_name` (String, Required, Forces replacement) Exported JavaScript class name (`^[A-Za-z_][A-Za-z0-9_]{0,63}$`, non-reserved) implemented by the owning `Worker`.

### Read-Only

- `id`, `generation`, `phase`, `confirmed_generation`, `observed_json`, `output_json`, `last_operation`, `last_error_code`, `last_error_message`.

## Import

```sh
tofu import edge_actor_namespace.rooms <resource_uid>
```
