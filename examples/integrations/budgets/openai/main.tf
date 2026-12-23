# An OpenAI project for one agent: an allowed model, a hard monthly spend
# limit, and a service account for the program that runs the agent.

terraform {
  required_version = ">= 1.5"

  required_providers {
    aihub = {
      source  = "registry.terraform.io/artdaw/aihub"
      version = "~> 0.1"
    }
    openai = {
      source  = "registry.terraform.io/openai/openai"
      version = "~> 2.5"
    }
  }
}

# Uses an Admin API key from $OPENAI_ADMIN_KEY.
provider "openai" {}

# Uses $OPENAI_API_KEY, only to check the model ID.
provider "aihub" {}

variable "monthly_limit_usd" {
  description = "Hard spend limit of the project per month, in USD."
  type        = number
  default     = 50
}

resource "aihub_agent" "reviewer" {
  name          = "tf-reviewer"
  model         = "gpt-5.6-luna"
  system_prompt = "You review Terraform code. Answer briefly."
  max_tokens    = 1000
}

resource "openai_project" "reviewer" {
  name = "tf-reviewer"
}

resource "openai_project_model_permissions" "reviewer" {
  project_id = openai_project.reviewer.id
  mode       = "allow_list"
  model_ids  = [aihub_agent.reviewer.model]
}

resource "openai_project_spend_limit" "reviewer" {
  project_id       = openai_project.reviewer.id
  threshold_amount = var.monthly_limit_usd * 100 # cents
  currency         = "USD"
  interval         = "month"
}

# The identity of the runner.
resource "openai_project_service_account" "runner" {
  project_id = openai_project.reviewer.id
  name       = "tf-reviewer-runner"
}

output "project_id" {
  value = openai_project.reviewer.id
}

output "service_account_id" {
  value = openai_project_service_account.runner.service_account_id
}
