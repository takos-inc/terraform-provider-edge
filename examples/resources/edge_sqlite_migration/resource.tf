resource "edge_sqlite_migration" "schema" {
  name = "app-schema"

  spec = {
    database = { resource_uid = edge_sqlite_database.main.id }
    manifest = {
      url    = "https://artifacts.example.com/schema-v2/schema-manifest.json"
      sha256 = "3333333333333333333333333333333333333333333333333333333333333333"
    }
  }
}
