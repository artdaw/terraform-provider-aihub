# A LiteLLM team with a monthly budget, and a key with a smaller daily budget
# for one agent. The routes come from examples/integrations/litellm.

terraform {
  required_version = ">= 1.5"

  required_providers {
    aihub = {
      source  = "registry.terraform.io/artdaw/aihub"
      version = "~> 0.1"
    }
    litellm = {
      source  = "registry.terraform.io/BerriAI/litellm"
      version = "~> 1.115"
    }
  }
}

variable "litellm_master_key" {
  type      = string
  sensitive = true
}

variable "gateway_url" {
  description = "LiteLLM proxy, without /v1."
  type        = string
  default     = "http://localhost:4000"
}

provider "litellm" {
  api_base = var.gateway_url
  api_key  = var.litellm_master_key
}

provider "aihub" {
  base_url = "${var.gateway_url}/v1"
  api_key  = var.litellm_master_key
}

resource "aihub_agent" "reviewer" {
  name          = "tf-reviewer"
  model         = "team-local" # a route of the gateway
  system_prompt = "You review Terraform code. Answer briefly."
}

# All keys of the team together: at most 50 USD per 30 days.
resource "litellm_team" "platform" {
  team_alias      = "platform"
  models          = ["team-local", "team-cloud"]
  max_budget      = 50
  budget_duration = "30d"
}

# This agent: one model, at most 2 USD per day.
resource "litellm_key" "reviewer" {
  key_alias       = "tf-reviewer"
  team_id         = litellm_team.platform.id
  models          = [aihub_agent.reviewer.model]
  max_budget      = 2
  budget_duration = "1d"
  rpm_limit       = 30
}

output "reviewer_key" {
  description = "Key for the program that runs the agent. Also stored in the Terraform state."
  value       = litellm_key.reviewer.key
  sensitive   = true
}
