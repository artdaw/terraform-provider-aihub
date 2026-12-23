# The SMM team with one OpenRouter key and one daily spend limit per agent.
#
#   module.team                                  -> the agents of examples/teams/smm
#   openrouter_api_key                           -> one key per agent, with a limit
#   openrouter_guardrail_policy_model_availability -> the keys can use only the team's models

terraform {
  required_version = ">= 1.5"

  required_providers {
    openrouter = {
      source  = "registry.terraform.io/OpenRouterTeam/openrouter"
      version = "~> 0.3.511"
    }
  }
}

# Uses a management key from $OPENROUTER_MANAGEMENT_KEY.
provider "openrouter" {}

variable "openrouter_api_key" {
  description = "Inference key that aihub uses to check the model IDs. The agents do not use it."
  type        = string
  sensitive   = true
}

variable "workspace_id" {
  description = "Workspace UUID for the keys and the policy. Null works only with a workspace-scoped management key."
  type        = string
  default     = null
}

variable "daily_limit_usd" {
  description = "Daily spend limit of each agent, in USD. The lead costs the most: it reads the full history on each round."
  type        = map(number)
  default = {
    lead            = 2
    researcher      = 0.5
    x_writer        = 0.5
    linkedin_writer = 0.5
    editor          = 0.5
  }
}

module "team" {
  source             = "../../../teams/smm"
  openrouter_api_key = var.openrouter_api_key
}

resource "openrouter_api_key" "agent" {
  for_each     = module.team.models
  name         = "smm-${each.key}"
  workspace_id = var.workspace_id
  limit        = var.daily_limit_usd[each.key]
  limit_reset  = "daily" # midnight UTC
}

resource "openrouter_guardrail_policy_model_availability" "team" {
  name         = "smm-team-models"
  policy_type  = "model_availability"
  workspace_id = var.workspace_id

  config = {
    allowed_models = distinct(values(module.team.models))
  }

  api_key_hashes = [for k in openrouter_api_key.agent : k.hash]
  member_ids     = [] # the API needs both lists or neither
}

output "team" {
  description = "Input for team.py. Contains no keys."
  value       = module.team.team
}

output "agent_keys" {
  description = "Key of each agent, for $OPENROUTER_AGENT_KEYS. Also stored in the Terraform state."
  value       = jsonencode({ for k, r in openrouter_api_key.agent : k => r.key })
  sensitive   = true
}
