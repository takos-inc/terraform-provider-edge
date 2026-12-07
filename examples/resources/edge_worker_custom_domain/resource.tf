resource "edge_worker_custom_domain" "api" {
  name = "api-custom-domain"

  spec = {
    worker   = { resource_uid = edge_module_worker.api.id }
    hostname = "api.example.com"
  }
}

output "custom_domain_url" {
  value = edge_worker_custom_domain.api.url
}
