# Send a trace with the cost of every OpenRouter request to Langfuse.
# The application that calls OpenRouter does not change.

terraform {
  required_version = ">= 1.11" # write-only config_secrets_wo

  required_providers {
    openrouter = {
      source  = "registry.terraform.io/OpenRouterTeam/openrouter"
      version = "~> 0.3.511"
    }
  }
}

# Uses a management key from $OPENROUTER_MANAGEMENT_KEY, not an inference key.
provider "openrouter" {}

variable "langfuse_base_url" {
  description = "Langfuse server. It must be reachable from OpenRouter."
  type        = string
  default     = "https://cloud.langfuse.com"
}

variable "langfuse_public_key" {
  type      = string
  sensitive = true
  ephemeral = true
}

variable "langfuse_secret_key" {
  type      = string
  sensitive = true
  ephemeral = true
}

variable "langfuse_keys_version" {
  description = "Increase this number after you change the Langfuse keys."
  type        = number
  default     = 1
}

variable "send_content" {
  description = "Also send prompts and answers to Langfuse, not only metadata."
  type        = bool
  default     = false
}

resource "openrouter_observability_destination" "langfuse" {
  name                      = "langfuse"
  type                      = "langfuse"
  enabled                   = true
  broadcast_generation_cost = true
  privacy_mode              = !var.send_content

  # Values are JSON-encoded, also single strings.
  config = {
    baseUrl = jsonencode(var.langfuse_base_url)
  }

  # Write-only: not in the plan and not in the state.
  config_secrets_wo = {
    publicKey = jsonencode(var.langfuse_public_key)
    secretKey = jsonencode(var.langfuse_secret_key)
  }
  config_secrets_wo_version = var.langfuse_keys_version
}

output "destination_id" {
  value = openrouter_observability_destination.langfuse.id
}
