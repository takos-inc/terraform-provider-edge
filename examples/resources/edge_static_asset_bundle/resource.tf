resource "edge_static_asset_bundle" "web_v1" {
  name = "web-assets-v1"

  spec = {
    # Takoserver requires a direct HTTP 200 strict JSON manifest (zero redirects,
    # identity encoding; not a .tgz tarball), with sha256 matching the manifest bytes.
    artifact = {
      url    = "https://artifacts.example.com/web-v1/assets-manifest.json"
      sha256 = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
    }
  }
}
