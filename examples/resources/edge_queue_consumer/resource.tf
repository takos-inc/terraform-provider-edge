resource "edge_queue_consumer" "jobs" {
  name = "background-jobs-consumer"

  spec = {
    queue                     = { resource_uid = edge_at_least_once_queue.jobs.id }
    worker                    = { resource_uid = edge_module_worker.api.id }
    max_batch_size            = 10
    max_batch_timeout_seconds = 5
    max_concurrency           = 4
    max_retries               = 3
    retry_delay_seconds       = 30
    dead_letter_queue         = { resource_uid = edge_at_least_once_queue.jobs_dlq.id }
  }
}
