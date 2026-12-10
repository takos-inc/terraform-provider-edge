resource "edge_worker_endpoint" "api" {
  name = "api-endpoint"

  spec = {
    worker = { resource_uid = edge_module_worker.api.id }
  }

  # Ensure an active WorkerDeployment exists before creating the endpoint,
  # and destroy the endpoint before destroying the deployment.
  depends_on = [edge_worker_deployment.api]
}

output "api_url" {
  value = edge_worker_endpoint.api.url
}
