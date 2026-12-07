terraform {
  required_providers {
    aihub = {
      source = "registry.terraform.io/artdaw/aihub"
    }
  }
}

# The same agent definition, resolved against two backends.
provider "aihub" {
  base_url = "http://localhost:11434/v1" # Ollama
}

provider "aihub" {
  alias    = "openai"
  base_url = "https://api.openai.com/v1" # key from $OPENAI_API_KEY
}

locals {
  reviewer = {
    system_prompt = "You review Terraform code. Answer briefly."
    tools = [{
      name        = "read_file"
      description = "Read a file from the repository."
      parameters = jsonencode({
        type       = "object"
        properties = { path = { type = "string" } }
        required   = ["path"]
      })
    }]
  }
}

resource "aihub_ollama_model" "base" {
  name = "llama3.2:1b"
}

resource "aihub_agent" "local" {
  name          = "tf-reviewer"
  model         = aihub_ollama_model.base.name
  system_prompt = local.reviewer.system_prompt
  tools         = local.reviewer.tools
  temperature   = 0.2
}

resource "aihub_agent" "cloud" {
  provider      = aihub.openai
  name          = "tf-reviewer"
  model         = "gpt-4o-mini"
  system_prompt = local.reviewer.system_prompt
  tools         = local.reviewer.tools
  temperature   = 0.2
}

output "specs" {
  value = {
    local = { url = aihub_agent.local.base_url, request = jsondecode(aihub_agent.local.spec_json) }
    cloud = { url = aihub_agent.cloud.base_url, request = jsondecode(aihub_agent.cloud.spec_json) }
  }
}
