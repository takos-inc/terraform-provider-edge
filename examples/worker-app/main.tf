terraform {
  required_version = ">= 1.11.0"

  required_providers {
    edge = {
      source  = "takos-inc/edge"
      version = "~> 1.0"
    }
  }
}

# Inherits TAKOFORM_ENDPOINT, TAKOFORM_TOKEN (or TAKOFORM_TOKEN_FILE),
# and TAKOFORM_ALLOWANCE_ID (required on metered Hosts such as Takoserver,
# including the $1.50/month free personal org credit) from the environment.
provider "edge" {}

variable "api_secret" {
  type      = string
  sensitive = true
  ephemeral = true
}

variable "database_url" {
  type      = string
  sensitive = true
  ephemeral = true
}

# Storage & Messaging
resource "edge_kv_namespace" "cache" {
  name = "app-cache"
}

resource "edge_object_bucket" "uploads" {
  name = "app-uploads"
}

resource "edge_sqlite_database" "main" {
  name = "app-db"
}

resource "edge_sqlite_migration_set" "v1" {
  name = "app-migrations-v1"

  spec = {
    # Takoserver requires a direct HTTP 200 strict JSON manifest (zero redirects,
    # identity encoding; not a .tgz tarball), with sha256 matching the manifest bytes.
    artifact = {
      url    = "https://artifacts.example.com/migrations-v1/schema-manifest.json"
      sha256 = "1111111111111111111111111111111111111111111111111111111111111111"
    }
  }
}

resource "edge_sqlite_migration_application" "v1" {
  name = "app-migrations-apply-v1"

  spec = {
    database      = { resource_uid = edge_sqlite_database.main.id }
    migration_set = { resource_uid = edge_sqlite_migration_set.v1.id }
  }
}

resource "edge_at_least_once_queue" "jobs" {
  name = "app-jobs"

  spec = {
    delivery_delay_seconds    = 0
    message_retention_seconds = 345600
  }
}

resource "edge_at_least_once_queue" "jobs_dlq" {
  name = "app-jobs-dlq"

  spec = {
    message_retention_seconds = 604800
  }
}

# Backend OCI Container with Write-Only secrets (rotated in place)
resource "edge_container" "backend" {
  name = "app-backend"

  spec = {
    image             = "ghcr.io/example/backend:1.0.0@sha256:2222222222222222222222222222222222222222222222222222222222222222"
    http_port         = 8080
    health_path       = "/healthz"
    workload_revision = "rev-1"
    environment = {
      LOG_LEVEL = "info"
    }
    required_sensitive_vars = ["DATABASE_URL"]
    outbound_internet       = false
  }

  private_inputs_wo = {
    DATABASE_URL = var.database_url
  }
  private_inputs_wo_version = "1"
}

# Worker identity, code, static assets, actors, workflows
resource "edge_module_worker" "api" {
  name = "app-api"
}

resource "edge_worker_bundle" "v1" {
  name = "app-api-bundle-v1"

  spec = {
    # Takoserver requires a direct HTTP 200 strict JSON manifest (zero redirects,
    # identity encoding; not a .tgz tarball), with sha256 matching the manifest bytes.
    artifact = {
      url    = "https://artifacts.example.com/api-v1/worker-manifest.json"
      sha256 = "3333333333333333333333333333333333333333333333333333333333333333"
    }
  }
}

resource "edge_static_asset_bundle" "web_v1" {
  name = "app-web-assets-v1"

  spec = {
    # Direct HTTP 200 strict JSON manifest (zero redirects, identity encoding).
    artifact = {
      url    = "https://artifacts.example.com/web-v1/assets-manifest.json"
      sha256 = "4444444444444444444444444444444444444444444444444444444444444444"
    }
  }
}

resource "edge_actor_namespace" "rooms" {
  name = "app-rooms"

  spec = {
    worker     = { resource_uid = edge_module_worker.api.id }
    class_name = "ChatRoom"
  }
}

resource "edge_durable_workflow" "onboarding" {
  name = "app-onboarding"

  spec = {
    worker     = { resource_uid = edge_module_worker.api.id }
    class_name = "OnboardingWorkflow"
  }
}

# Immutable WorkerVersion with Write-Only secrets (replaced on rotation)
resource "edge_worker_version" "v1" {
  name = "app-api-v1"

  spec = {
    worker   = { resource_uid = edge_module_worker.api.id }
    bundle   = { resource_uid = edge_worker_bundle.v1.id }
    handlers = ["fetch", "scheduled", "queue"]
    vars_json = jsonencode({
      APP_ENV = "production"
    })
    required_sensitive_vars = ["API_SECRET"]

    kv_bindings             = [{ name = "CACHE", resource = { resource_uid = edge_kv_namespace.cache.id } }]
    bucket_bindings         = [{ name = "UPLOADS", resource = { resource_uid = edge_object_bucket.uploads.id } }]
    sqlite_bindings         = [{ name = "DB", resource = { resource_uid = edge_sqlite_database.main.id } }]
    queue_producer_bindings = [{ name = "JOBS", resource = { resource_uid = edge_at_least_once_queue.jobs.id } }]
    actor_bindings          = [{ name = "ROOMS", resource = { resource_uid = edge_actor_namespace.rooms.id } }]
    workflow_bindings       = [{ name = "ONBOARDING", resource = { resource_uid = edge_durable_workflow.onboarding.id } }]
    container_bindings      = [{ name = "BACKEND", resource = { resource_uid = edge_container.backend.id } }]

    assets = {
      bundle             = { resource_uid = edge_static_asset_bundle.web_v1.id }
      run_worker_first   = true
      not_found_handling = "single_page_application"
    }
  }

  private_inputs_wo = {
    API_SECRET = var.api_secret
  }
  private_inputs_wo_version = "1"

  lifecycle {
    create_before_destroy = true
  }
}

resource "edge_worker_deployment" "live" {
  name = "app-api-live"

  spec = {
    worker = { resource_uid = edge_module_worker.api.id }
    versions = [
      {
        worker_version = { resource_uid = edge_worker_version.v1.id }
        weight         = 10000
      }
    ]
  }
}

resource "edge_worker_endpoint" "api" {
  name = "app-api-endpoint"

  spec = {
    worker = { resource_uid = edge_module_worker.api.id }
  }

  # Ensure an active WorkerDeployment exists before creating the endpoint,
  # and destroy the endpoint before destroying the deployment.
  depends_on = [edge_worker_deployment.live]
}

resource "edge_worker_custom_domain" "api" {
  name = "app-api-domain"

  spec = {
    worker   = { resource_uid = edge_module_worker.api.id }
    hostname = "app.example.com"
  }

  depends_on = [edge_worker_deployment.live]
}

resource "edge_worker_cron_trigger" "nightly" {
  name = "app-api-nightly"

  spec = {
    worker = { resource_uid = edge_module_worker.api.id }
    cron   = "0 3 * * *"
  }

  depends_on = [edge_worker_deployment.live]
}

resource "edge_queue_consumer" "jobs" {
  name = "app-jobs-consumer"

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

  depends_on = [edge_worker_deployment.live]
}

output "endpoint_url" {
  value = edge_worker_endpoint.api.url
}

output "custom_domain_url" {
  value = edge_worker_custom_domain.api.url
}
