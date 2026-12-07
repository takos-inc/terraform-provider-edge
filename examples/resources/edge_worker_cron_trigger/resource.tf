resource "edge_worker_cron_trigger" "nightly" {
  name = "nightly-cleanup"

  spec = {
    worker = { resource_uid = edge_module_worker.api.id }
    cron   = "0 3 * * *"
  }
}
