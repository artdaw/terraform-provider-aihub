terraform {
  required_providers {
    aihub = {
      source = "registry.terraform.io/vuriable/aihub"
    }
  }
}

variable "openai_api_key" {
  type      = string
  sensitive = true
  default   = "" # empty falls back to $OPENAI_API_KEY
}

# Default instance: OpenAI.
provider "aihub" {
  base_url = "https://api.openai.com/v1"
  api_key  = var.openai_api_key
}

# Second instance: a local Ollama server.
provider "aihub" {
  alias    = "ollama"
  base_url = "http://localhost:11434/v1"
}

data "aihub_models" "openai" {}

data "aihub_models" "ollama" {
  provider = aihub.ollama
}

output "models_by_endpoint" {
  value = {
    openai = [for m in data.aihub_models.openai.models : m.id]
    ollama = [for m in data.aihub_models.ollama.models : m.id]
  }
}
