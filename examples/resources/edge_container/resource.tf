variable "database_url" {
  type      = string
  sensitive = true
  ephemeral = true
}

resource "edge_container" "api" {
  name = "api-backend"

  spec = {
    image             = "ghcr.io/example/api:1.2.0@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
    http_port         = 8080
    health_path       = "/healthz"
    workload_revision = "rev-2026-01"
    environment = {
      LOG_LEVEL = "info"
    }
    required_sensitive_vars = ["DATABASE_URL"]
    outbound_internet       = false
  }

  private_inputs_wo = {
    DATABASE_URL = var.database_url
  }
  private_inputs_wo_version = "1"
}
