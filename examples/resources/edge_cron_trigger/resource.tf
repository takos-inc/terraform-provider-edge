resource "edge_cron_trigger" "nightly" {
  name = "app-nightly"

  spec = {
    worker = { resource_uid = edge_worker.api.id }
    cron   = "0 3 * * *"
  }
}
