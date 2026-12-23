terraform {
  required_providers {
    aihub = {
      source = "registry.terraform.io/artdaw/aihub"
    }
  }
}

variable "hf_token" {
  type      = string
  sensitive = true
  default   = "" # needed only for gated models
}

# docker_host defaults to $DOCKER_HOST, then unix:///var/run/docker.sock.
provider "aihub" {}

resource "aihub_vllm_deployment" "qwen" {
  name      = "qwen"
  model     = "Qwen/Qwen2.5-0.5B-Instruct"
  port      = 8000
  gpu_count = -1 # all GPUs; 0 for CPU-only images
  args      = ["--max-model-len", "4096"]
  env       = { HF_TOKEN = var.hf_token }
}

output "base_url" {
  value = aihub_vllm_deployment.qwen.base_url
}

# Prometheus scrape URL of the server.
output "metrics_url" {
  value = aihub_vllm_deployment.qwen.metrics_url
}
