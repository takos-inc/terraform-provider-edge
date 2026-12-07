resource "edge_sqlite_migration_set" "v1" {
  name = "app-migrations-v1"

  spec = {
    artifact = {
      url    = "https://artifacts.example.com/migrations-v1.tgz"
      sha256 = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
    }
  }
}
