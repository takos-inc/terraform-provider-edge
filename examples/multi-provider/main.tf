terraform {
  required_version = ">= 1.11.0"

  required_providers {
    edge = {
      source  = "takos-inc/edge"
      version = "~> 2.0"
    }
    takoform = {
      source  = "takos-inc/takoform"
      version = "~> 1.0"
    }
    cloudflare = {
      source  = "cloudflare/cloudflare"
      version = "~> 5.0"
    }
    random = {
      source  = "hashicorp/random"
      version = "~> 3.6"
    }
  }
}

# Both Takoform SDK providers inherit TAKOFORM_ENDPOINT, TAKOFORM_TOKEN,
# and TAKOFORM_ALLOWANCE_ID from the environment.
provider "edge" {}
provider "takoform" {}
provider "cloudflare" {}

variable "cloudflare_zone_id" {
  type = string
}

variable "api_secret" {
  type      = string
  sensitive = true
  ephemeral = true
}

data "takoform_host" "this" {}

data "takoform_offering" "worker" {
  form = "https://edge.forms.takoform.com/forms/Worker/2.0.0/"
}

resource "random_id" "suffix" {
  byte_length = 4
}

resource "edge_kv_namespace" "cache" {
  name = "cache-${random_id.suffix.hex}"
}

resource "takoform_resource" "analytics_db" {
  form = "https://vendor.example/forms/ManagedPostgres/1.0.0/"
  name = "analytics-${random_id.suffix.hex}"
  spec_json = jsonencode({
    plan = "small"
  })
}

resource "edge_worker" "api" {
  name = "api-${random_id.suffix.hex}"

  spec = {
    compatibility_date = "2026-12-01"
    code = {
      manifest = {
        url    = "https://artifacts.example.com/api-v2/worker-manifest.json"
        sha256 = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
      }
    }
    vars = {
      HOST_NAME       = data.takoform_host.this.name
      ANALYTICS_DB_ID = takoform_resource.analytics_db.id
    }
    required_secrets = ["API_SECRET"]
    bindings = {
      kv = { CACHE = { resource_uid = edge_kv_namespace.cache.id } }
    }
  }

  private_inputs_wo = {
    API_SECRET = var.api_secret
  }
  private_inputs_wo_version = "1"
}

resource "cloudflare_dns_record" "app" {
  zone_id = var.cloudflare_zone_id
  name    = "app"
  type    = "CNAME"
  ttl     = 1
  proxied = false
  content = edge_worker.api.hostname
}

output "api_url" {
  value = edge_worker.api.url
}

output "worker_offering_id" {
  value = data.takoform_offering.worker.id
}
