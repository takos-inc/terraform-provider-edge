resource "edge_static_asset_bundle" "web_v1" {
  name = "web-assets-v1"

  spec = {
    artifact = {
      url    = "https://artifacts.example.com/web-v1.tgz"
      sha256 = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
    }
  }
}
