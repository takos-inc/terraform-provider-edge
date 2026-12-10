resource "edge_worker_bundle" "api_v1" {
  name = "api-bundle-v1"

  spec = {
    # Takoserver requires a direct HTTP 200 strict JSON manifest (zero redirects,
    # identity encoding; not a .tgz tarball), with sha256 matching the manifest bytes.
    artifact = {
      url    = "https://artifacts.example.com/api-v1/worker-manifest.json"
      sha256 = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
    }
  }
}
