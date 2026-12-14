variable "database_url" {
  type      = string
  sensitive = true
  ephemeral = true
}

variable "session_secret" {
  type      = string
  sensitive = true
  ephemeral = true
}

resource "edge_container_service" "backend" {
  name = "api-service"

  spec = {
    image       = "ghcr.io/example/backend@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
    port        = 8080
    health_path = "/healthz"

    environment = {
      NODE_ENV  = "production"
      LOG_LEVEL = "info"
    }

    required_sensitive_vars = ["DATABASE_URL", "SESSION_SECRET"]
    ingress                 = "public"
    outbound_internet       = true

    scale = {
      min_instances           = 0
      max_instances           = 2
      concurrency             = 8
      request_timeout_seconds = 300
    }
  }

  private_inputs_wo = {
    DATABASE_URL   = var.database_url
    SESSION_SECRET = var.session_secret
  }
  private_inputs_wo_version = "1"
}

output "service_url" {
  value = edge_container_service.backend.url
}
