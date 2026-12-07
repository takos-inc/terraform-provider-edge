resource "edge_worker_endpoint" "api" {
  name = "api-endpoint"

  spec = {
    worker = { resource_uid = edge_module_worker.api.id }
  }
}

output "api_url" {
  value = edge_worker_endpoint.api.url
}
