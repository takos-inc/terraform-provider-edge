variable "api_secret" {
  type      = string
  sensitive = true
  ephemeral = true
}

resource "edge_worker_version" "api_v1" {
  name = "api-v1"

  spec = {
    worker                  = { resource_uid = edge_module_worker.api.id }
    bundle                  = { resource_uid = edge_worker_bundle.api_v1.id }
    handlers                = ["fetch"]
    vars_json               = jsonencode({ LOG_LEVEL = "info" })
    required_sensitive_vars = ["API_SECRET"]
    kv_bindings = [
      {
        name     = "CACHE"
        resource = { resource_uid = edge_kv_namespace.cache.id }
      }
    ]
  }

  private_inputs_wo = {
    API_SECRET = var.api_secret
  }
  private_inputs_wo_version = "1"

  lifecycle {
    create_before_destroy = true
  }
}
