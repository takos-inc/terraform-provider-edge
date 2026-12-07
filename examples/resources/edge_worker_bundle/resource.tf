resource "edge_worker_bundle" "api_v1" {
  name = "api-bundle-v1"

  spec = {
    artifact = {
      url    = "https://artifacts.example.com/api-v1.tgz"
      sha256 = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
    }
  }
}
