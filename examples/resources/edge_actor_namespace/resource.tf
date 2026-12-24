resource "edge_actor_namespace" "rooms" {
  name = "app-rooms"

  spec = {
    class_name = "ChatRoom"
  }
}
