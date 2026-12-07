terraform {
  required_providers {
    aihub = {
      source = "registry.terraform.io/vuriable/aihub"
    }
  }
}

# A local Ollama server: no key needed.
provider "aihub" {
  base_url = "http://localhost:11434/v1"
}

data "aihub_models" "local" {}

output "available" {
  value = [for m in data.aihub_models.local.models : m.id]
}
