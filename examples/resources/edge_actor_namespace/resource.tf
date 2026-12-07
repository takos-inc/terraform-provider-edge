resource "edge_actor_namespace" "rooms" {
  name = "chat-rooms"

  spec = {
    worker     = { resource_uid = edge_module_worker.api.id }
    class_name = "ChatRoom"
  }
}
