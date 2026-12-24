resource "edge_queue_consumer" "jobs" {
  name = "app-jobs-consumer"

  spec = {
    queue                     = { resource_uid = edge_queue.jobs.id }
    worker                    = { resource_uid = edge_worker.api.id }
    max_batch_size            = 10
    max_batch_timeout_seconds = 5
    max_retries               = 3
    retry_delay_seconds       = 30
  }
}
