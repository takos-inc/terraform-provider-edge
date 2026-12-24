resource "edge_container" "backend" {
  name = "app-backend"

  spec = {
    image                  = "ghcr.io/example/backend@sha256:4444444444444444444444444444444444444444444444444444444444444444"
    exposure               = "private"
    port                   = 8080
    cpu                    = 0.5
    memory_mb              = 512
    shutdown_grace_seconds = 30
    health_check = {
      path = "/healthz"
    }
    egress = "none"
  }
}
