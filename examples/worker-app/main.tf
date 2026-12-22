terraform {
  required_version = ">= 1.11.0"

  required_providers {
    edge = {
      source  = "takos-inc/edge"
      version = "~> 2.0"
    }
  }
}

# Inherits TAKOFORM_ENDPOINT, TAKOFORM_TOKEN (or TAKOFORM_TOKEN_FILE),
# and TAKOFORM_ALLOWANCE_ID from the environment.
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

# Layer 0: Storage, messaging, actors, and containers
resource "edge_kv_namespace" "cache" {
  name = "app-cache"
}

resource "edge_object_bucket" "uploads" {
  name = "app-uploads"
  spec = {}
}

resource "edge_sqlite_database" "main" {
  name = "app-db"
  spec = {}
}

resource "edge_queue" "jobs" {
  name = "app-jobs"
  spec = {
    message_retention_seconds = 345600
  }
}

resource "edge_queue" "jobs_dlq" {
  name = "app-jobs-dlq"
  spec = {
    message_retention_seconds = 604800
  }
}

resource "edge_actor_namespace" "rooms" {
  name = "app-rooms"
  spec = {
    class_name = "ChatRoom"
  }
}

resource "edge_container" "backend" {
  name = "app-backend"

  spec = {
    image                  = "ghcr.io/example/backend@sha256:2222222222222222222222222222222222222222222222222222222222222222"
    exposure               = "private"
    port                   = 8080
    cpu                    = 0.5
    memory_mb              = 512
    shutdown_grace_seconds = 30
    health_check = {
      path = "/healthz"
    }
    scaling = {
      min_instances = 0
      max_instances = 2
    }
    egress = "none"
    env = {
      LOG_LEVEL = "info"
    }
    required_secrets = ["DATABASE_URL"]
  }

  private_inputs_wo = {
    DATABASE_URL = var.database_url
  }
  private_inputs_wo_version = "1"
}

# Layer 1: Single Edge Worker with atomic blue/green updates
resource "edge_worker" "api" {
  name = "app-api"

  spec = {
    compatibility_date  = "2026-12-01"
    compatibility_flags = ["nodejs_compat"]
    code = {
      manifest = {
        url    = "https://artifacts.example.com/api-v2/worker-manifest.json"
        sha256 = "3333333333333333333333333333333333333333333333333333333333333333"
      }
    }
    assets = {
      manifest = {
        url    = "https://artifacts.example.com/web-v2/assets-manifest.json"
        sha256 = "4444444444444444444444444444444444444444444444444444444444444444"
      }
      binding            = "ASSETS"
      run_worker_first   = true
      html_handling      = "auto-trailing-slash"
      not_found_handling = "single-page-application"
    }
    vars = {
      APP_ENV = "production"
    }
    required_secrets = ["API_SECRET"]
    bindings = {
      sqlite   = { DB = { resource_uid = edge_sqlite_database.main.id } }
      kv       = { CACHE = { resource_uid = edge_kv_namespace.cache.id } }
      buckets  = { UPLOADS = { resource_uid = edge_object_bucket.uploads.id } }
      queues   = { JOBS = { resource_uid = edge_queue.jobs.id } }
      actors   = { ROOMS = { resource_uid = edge_actor_namespace.rooms.id } }
      services = { BACKEND = { resource_uid = edge_container.backend.id } }
    }
  }

  private_inputs_wo = {
    API_SECRET = var.api_secret
  }
  private_inputs_wo_version = "1"
}

# Layer 2: Migrations, custom domain, cron, and queue consumer
resource "edge_sqlite_migration" "schema" {
  name = "app-schema"

  spec = {
    database = { resource_uid = edge_sqlite_database.main.id }
    manifest = {
      url    = "https://artifacts.example.com/schema-v2/schema-manifest.json"
      sha256 = "1111111111111111111111111111111111111111111111111111111111111111"
    }
  }
}

resource "edge_custom_domain" "api" {
  name = "app-domain"

  spec = {
    hostname = "app.example.com"
    target   = { resource_uid = edge_worker.api.id }
  }
}

resource "edge_cron_trigger" "nightly" {
  name = "app-nightly"

  spec = {
    worker = { resource_uid = edge_worker.api.id }
    cron   = "0 3 * * *"
  }
}

resource "edge_queue_consumer" "jobs" {
  name = "app-jobs-consumer"

  spec = {
    queue                     = { resource_uid = edge_queue.jobs.id }
    worker                    = { resource_uid = edge_worker.api.id }
    dead_letter_queue         = { resource_uid = edge_queue.jobs_dlq.id }
    max_batch_size            = 10
    max_batch_timeout_seconds = 5
    max_retries               = 3
    retry_delay_seconds       = 30
    max_concurrency           = 4
  }
}

output "worker_url" {
  value = edge_worker.api.url
}

output "custom_domain_url" {
  value = edge_custom_domain.api.url
}
