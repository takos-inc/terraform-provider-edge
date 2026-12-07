resource "edge_sqlite_migration_application" "v1" {
  name = "app-db-migrations-v1"

  spec = {
    database      = { resource_uid = edge_sqlite_database.app.id }
    migration_set = { resource_uid = edge_sqlite_migration_set.v1.id }
  }
}
