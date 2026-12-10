resource "edge_sqlite_migration_set" "v1" {
  name = "app-migrations-v1"

  spec = {
    # Takoserver requires a direct HTTP 200 strict JSON manifest (zero redirects,
    # identity encoding; not a .tgz tarball), with sha256 matching the manifest bytes.
    artifact = {
      url    = "https://artifacts.example.com/migrations-v1/schema-manifest.json"
      sha256 = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
    }
  }
}
