resource "edge_custom_domain" "api" {
  name = "app-domain"

  spec = {
    hostname        = "app.example.com"
    target          = { resource_uid = edge_worker.api.id }
    tls_min_version = "1.2"
  }
}
