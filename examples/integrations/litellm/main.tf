# LiteLLM gateway routing with the official LiteLLM provider (BerriAI/litellm).
#
#   aihub_ollama_model  -> pulls the model on Ollama
#   litellm_model       -> routes gateway model names to Ollama and OpenAI
#   aihub (gateway)     -> lists the gateway models and defines an agent on it
#
# The LiteLLM proxy must run with a database (store_model_in_db: true),
# so that routes added through its API persist.

terraform {
  required_providers {
    aihub = {
      source = "registry.terraform.io/artdaw/aihub"
    }
    litellm = {
      source = "registry.terraform.io/BerriAI/litellm"
    }
  }
}

variable "litellm_master_key" {
  type      = string
  sensitive = true
}

variable "openai_api_key" {
  type      = string
  sensitive = true
}

variable "ollama_url_from_gateway" {
  description = "Ollama URL as the LiteLLM proxy sees it (in Docker: http://host.docker.internal:11434)."
  type        = string
  default     = "http://localhost:11434"
}

provider "litellm" {
  api_base = "http://localhost:4000"
  api_key  = var.litellm_master_key
}

# aihub on Ollama directly: manages the model files.
provider "aihub" {
  alias    = "ollama"
  base_url = "http://localhost:11434/v1"
}

# aihub on the gateway: LiteLLM serves the OpenAI API at /v1.
provider "aihub" {
  alias    = "gateway"
  base_url = "http://localhost:4000/v1"
  api_key  = var.litellm_master_key
}

resource "aihub_ollama_model" "llama" {
  provider = aihub.ollama
  name     = "llama3.2:1b"
}

# Gateway route "team-local" -> ollama_chat/llama3.2:1b
resource "litellm_model" "local" {
  model_name          = "team-local"
  custom_llm_provider = "ollama_chat"
  base_model          = aihub_ollama_model.llama.name
  model_api_base      = var.ollama_url_from_gateway
  mode                = "chat"
}

# Gateway route "team-cloud" -> openai/gpt-4o-mini
resource "litellm_model" "cloud" {
  model_name          = "team-cloud"
  custom_llm_provider = "openai"
  base_model          = "gpt-4o-mini"
  model_api_key       = var.openai_api_key
  mode                = "chat"
}

# The agent uses the gateway route name. Its model check runs against the
# gateway's /v1/models after the route exists.
resource "aihub_agent" "reviewer" {
  provider      = aihub.gateway
  name          = "tf-reviewer"
  model         = litellm_model.local.model_name
  system_prompt = "You review Terraform code. Answer briefly."
}

data "aihub_models" "gateway" {
  provider   = aihub.gateway
  depends_on = [litellm_model.local, litellm_model.cloud]
}

output "gateway_models" {
  value = [for m in data.aihub_models.gateway.models : m.id]
}

output "reviewer_request" {
  value = jsondecode(aihub_agent.reviewer.spec_json)
}
