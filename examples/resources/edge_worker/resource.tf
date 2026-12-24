resource "edge_worker" "api" {
  name = "app-api"

  spec = {
    compatibility_date  = "2026-12-01"
    compatibility_flags = ["nodejs_compat"]
    code = {
      manifest = {
        url    = "https://artifacts.example.com/api-v2/worker-manifest.json"
        sha256 = "1111111111111111111111111111111111111111111111111111111111111111"
      }
    }
    vars = {
      APP_ENV = "production"
    }
    bindings = {
      kv = { CACHE = { resource_uid = edge_kv_namespace.cache.id } }
    }
  }
}
