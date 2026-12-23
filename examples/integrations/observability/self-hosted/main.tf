# vLLM + Prometheus + Grafana on one Docker host.
#
#   aihub_vllm_deployment -> runs the model server and exports metrics_url
#   Prometheus            -> scrapes metrics_url
#   Grafana               -> shows the vLLM dashboard, with Prometheus as data source

terraform {
  required_version = ">= 1.5"

  required_providers {
    aihub = {
      source  = "registry.terraform.io/artdaw/aihub"
      version = "~> 0.2" # metrics_url
    }
    docker = {
      source  = "registry.terraform.io/kreuzwerker/docker"
      version = "~> 4.7"
    }
  }
}

# Both providers use the same Docker Engine: $DOCKER_HOST, then the local socket.
provider "aihub" {}
provider "docker" {}

resource "aihub_vllm_deployment" "qwen" {
  name      = "qwen"
  model     = var.model
  image     = var.vllm_image
  gpu_count = var.gpu_count
  port      = 8000
}

locals {
  # Inside the Prometheus container, localhost is the container itself.
  # host.docker.internal is the Docker host (see the host block below).
  metrics_url = replace(aihub_vllm_deployment.qwen.metrics_url, "/localhost|127\\.0\\.0\\.1/", "host.docker.internal")
  metrics     = regex("^(?P<scheme>https?)://(?P<target>[^/]+)(?P<path>/.*)$", local.metrics_url)

  prometheus_config = yamlencode({
    global = { scrape_interval = "15s" }
    scrape_configs = [{
      job_name       = "vllm"
      scheme         = local.metrics.scheme
      metrics_path   = local.metrics.path
      static_configs = [{ targets = [local.metrics.target] }]
    }]
  })

  grafana_datasources = yamlencode({
    apiVersion = 1
    datasources = [{
      name      = "Prometheus"
      uid       = "prometheus" # the dashboard refers to this uid
      type      = "prometheus"
      access    = "proxy"
      url       = "http://${docker_container.prometheus.name}:9090"
      isDefault = true
    }]
  })

  grafana_dashboards = yamlencode({
    apiVersion = 1
    providers = [{
      name    = "aihub"
      type    = "file"
      options = { path = "/etc/grafana/dashboards" }
    }]
  })
}

resource "docker_network" "observability" {
  name = "aihub-observability"
}

resource "docker_image" "prometheus" {
  name         = var.prometheus_image
  keep_locally = true
}

resource "docker_image" "grafana" {
  name         = var.grafana_image
  keep_locally = true
}

resource "docker_volume" "prometheus" {
  name = "aihub-prometheus"
}

resource "docker_container" "prometheus" {
  name    = "aihub-prometheus"
  image   = docker_image.prometheus.image_id
  restart = "unless-stopped"

  networks_advanced {
    name = docker_network.observability.name
  }

  # Docker Desktop has this name already; Linux needs the entry.
  host {
    host = "host.docker.internal"
    ip   = "host-gateway"
  }

  # Prometheus has no login, so publish it on the Docker host only.
  ports {
    internal = 9090
    external = 9090
    ip       = "127.0.0.1"
  }

  volumes {
    volume_name    = docker_volume.prometheus.name
    container_path = "/prometheus"
  }

  upload {
    file    = "/etc/prometheus/prometheus.yml"
    content = local.prometheus_config
  }
}

resource "docker_container" "grafana" {
  name    = "aihub-grafana"
  image   = docker_image.grafana.image_id
  restart = "unless-stopped"
  env     = ["GF_SECURITY_ADMIN_PASSWORD=${var.grafana_admin_password}"]

  networks_advanced {
    name = docker_network.observability.name
  }

  ports {
    internal = 3000
    external = 3000
    ip       = "127.0.0.1"
  }

  upload {
    file    = "/etc/grafana/provisioning/datasources/aihub.yaml"
    content = local.grafana_datasources
  }

  upload {
    file    = "/etc/grafana/provisioning/dashboards/aihub.yaml"
    content = local.grafana_dashboards
  }

  upload {
    file    = "/etc/grafana/dashboards/vllm.json"
    content = file("${path.module}/vllm-dashboard.json")
  }
}
