terraform {
  required_providers {
    aihub = {
      source = "registry.terraform.io/artdaw/aihub"
    }
  }
}

# A local Ollama server. ollama_url defaults to base_url without /v1.
provider "aihub" {
  base_url = "http://localhost:11434/v1"
}

resource "aihub_ollama_model" "base" {
  name = "llama3.2:1b"
}

resource "aihub_ollama_model" "reviewer" {
  name       = "tf-reviewer"
  from       = aihub_ollama_model.base.name
  system     = "You review Terraform code. Answer briefly."
  parameters = jsonencode({ temperature = 0.2 })
}

output "reviewer_digest" {
  value = aihub_ollama_model.reviewer.digest
}
