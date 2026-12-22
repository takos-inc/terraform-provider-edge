resource "edge_queue" "jobs" {
  name = "app-jobs"

  spec = {
    message_retention_seconds = 345600
  }
}
