terraform {
  required_version = ">= 1.11.0"

  required_providers {
    edge = {
      source  = "takos-inc/edge"
      version = "~> 1.0"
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
# and TAKOFORM_ALLOWANCE_ID (required on metered Hosts such as Takoserver,
# including the $1.50/month free personal org credit) automatically with zero duplicated config.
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

# Inspect Host capabilities and Offerings via takos-inc/takoform data sources.
data "takoform_host" "this" {}

data "takoform_offering" "worker" {
  form = "https://edge.forms.takoform.com/forms/ModuleWorker/1.0.0/"
}

# Generate a unique deployment suffix with hashicorp/random.
resource "random_id" "suffix" {
  byte_length = 4
}

# Manage typed Edge Forms 1.0.0 resources via takos-inc/edge.
resource "edge_kv_namespace" "cache" {
  name = "cache-${random_id.suffix.hex}"
}

resource "edge_module_worker" "api" {
  name = "api-${random_id.suffix.hex}"
}

resource "edge_worker_bundle" "v1" {
  name = "api-bundle-${random_id.suffix.hex}"

  spec = {
    # Takoserver requires a direct HTTP 200 strict JSON manifest (zero redirects,
    # identity encoding; not a .tgz tarball), with sha256 matching the manifest bytes.
    artifact = {
      url    = "https://artifacts.example.com/api-v1/worker-manifest.json"
      sha256 = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
    }
  }
}

# Manage any third-party or untyped Takoform v1 Form alongside Edge resources.
resource "takoform_resource" "analytics_db" {
  form = "https://vendor.example/forms/ManagedPostgres/1.0.0/"
  name = "analytics-${random_id.suffix.hex}"
  spec_json = jsonencode({
    plan = "small"
  })
}

resource "edge_worker_version" "v1" {
  name = "api-v1-${random_id.suffix.hex}"

  spec = {
    worker   = { resource_uid = edge_module_worker.api.id }
    bundle   = { resource_uid = edge_worker_bundle.v1.id }
    handlers = ["fetch"]
    vars_json = jsonencode({
      HOST_NAME       = data.takoform_host.this.name
      ANALYTICS_DB_ID = takoform_resource.analytics_db.id
    })
    required_sensitive_vars = ["API_SECRET"]
    kv_bindings = [
      {
        name     = "CACHE"
        resource = { resource_uid = edge_kv_namespace.cache.id }
      }
    ]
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
  name = "api-live-${random_id.suffix.hex}"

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
  name = "api-endpoint-${random_id.suffix.hex}"

  spec = {
    worker = { resource_uid = edge_module_worker.api.id }
  }

  # Ensure an active WorkerDeployment exists before creating the endpoint,
  # and destroy the endpoint before destroying the deployment.
  depends_on = [edge_worker_deployment.live]
}

# Point a Cloudflare DNS CNAME directly at the Edge Worker endpoint hostname.
resource "cloudflare_dns_record" "app" {
  zone_id = var.cloudflare_zone_id
  name    = "app"
  type    = "CNAME"
  ttl     = 1
  proxied = false
  content = edge_worker_endpoint.api.hostname
}

output "api_url" {
  value = edge_worker_endpoint.api.url
}

output "worker_offering_id" {
  value = data.takoform_offering.worker.id
}
