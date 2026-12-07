resource "edge_at_least_once_queue" "jobs" {
  name = "background-jobs"

  spec = {
    delivery_delay_seconds    = 0
    message_retention_seconds = 345600
  }
}
