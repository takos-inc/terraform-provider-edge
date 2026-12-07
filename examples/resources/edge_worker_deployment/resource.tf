resource "edge_worker_deployment" "api" {
  name = "api-live"

  spec = {
    worker = { resource_uid = edge_module_worker.api.id }
    versions = [
      {
        worker_version = { resource_uid = edge_worker_version.api_v1.id }
        weight         = 10000
      }
    ]
  }
}
