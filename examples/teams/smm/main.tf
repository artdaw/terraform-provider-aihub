terraform {
  required_providers {
    aihub = {
      source = "registry.terraform.io/artdaw/aihub"
    }
  }
}

# A social media (SMM) team for X and LinkedIn on OpenRouter.
# Terraform defines and checks the agents. team.py runs them.

variable "openrouter_api_key" {
  description = "OpenRouter API key. Set it with TF_VAR_openrouter_api_key; never put it in a file."
  type        = string
  sensitive   = true
}

variable "brand" {
  description = "Brand facts that go into every system prompt."
  type = object({
    name           = string
    product        = string
    audience       = string
    voice          = string
    banned_words   = list(string)
    call_to_action = string
  })
  default = {
    name           = "Acme Cloud"
    product        = "a managed PostgreSQL service for small SaaS teams"
    audience       = "CTOs and senior backend engineers at startups with 5-50 engineers"
    voice          = "direct, technical, calm; no hype; first person plural (we)"
    banned_words   = ["revolutionary", "game-changer", "unleash", "synergy", "10x"]
    call_to_action = "Start a free trial at acme.example/trial"
  }
}

variable "custom_prompts" {
  description = "Extra instructions per role (lead, researcher, x_writer, linkedin_writer, editor). They are added at the end of that role's system prompt."
  type        = map(string)
  default     = {}

  validation {
    condition = alltrue([for k in keys(var.custom_prompts) :
    contains(["lead", "researcher", "x_writer", "linkedin_writer", "editor"], k)])
    error_message = "custom_prompts keys must be lead, researcher, x_writer, linkedin_writer or editor."
  }
}

# One gateway, models from many vendors.
provider "aihub" {
  base_url = "https://openrouter.ai/api/v1"
  api_key  = var.openrouter_api_key
}

locals {
  # One entry per team member. Model IDs are OpenRouter IDs (vendor/model).
  # max_tokens includes reasoning tokens: keep it high for reasoning models.
  members = {
    researcher = {
      model       = "google/gemini-3.8-flash"
      temperature = 0.2
      max_tokens  = 6000
      job         = "Finds facts, audience pains, and post angles for a topic. Returns a research brief. Writes no posts."
    }
    x_writer = {
      model       = "x-ai/grok-4.7"
      temperature = 0.9
      max_tokens  = 3000
      job         = "Writes posts and threads for X from a brief. Each post has 280 characters or fewer."
    }
    linkedin_writer = {
      model       = "openai/gpt-5.6-luna"
      temperature = 0.7
      max_tokens  = 4000
      job         = "Writes LinkedIn posts from a brief: a strong first two lines, short paragraphs, one call to action."
    }
    editor = {
      model       = "deepseek/deepseek-v4.1-flash"
      temperature = 0.1
      max_tokens  = 6000
      job         = "Checks drafts against platform rules and the brand rules. Returns PASS or a corrected version with a list of changes."
    }
  }

  lead = {
    model       = "anthropic/claude-sonnet-5.5"
    temperature = 0.3
    max_tokens  = 3000
  }

  # The rendered system prompt of each role: template + brand + custom instructions.
  prompts = {
    for role in concat(keys(local.members), ["lead"]) : role => join("\n\n", compact([
      templatefile("${path.module}/prompts/${role}.md.tftpl", {
        brand   = var.brand
        members = local.members
      }),
      try("## Campaign-specific instructions\n\n${var.custom_prompts[role]}", ""),
    ]))
  }
}

resource "aihub_agent" "member" {
  for_each      = local.members
  name          = "smm-${each.key}"
  model         = each.value.model
  system_prompt = local.prompts[each.key]
  temperature   = each.value.temperature
  max_tokens    = each.value.max_tokens
}

# The lead plans the campaign and delegates. One tool per member.
resource "aihub_agent" "lead" {
  name          = "smm-lead"
  model         = local.lead.model
  system_prompt = local.prompts["lead"]
  temperature   = local.lead.temperature
  max_tokens    = local.lead.max_tokens
  tools = [for k, m in local.members : {
    name        = "ask_${k}"
    description = "Give a task to the ${k}. ${m.job}"
    parameters = jsonencode({
      type = "object"
      properties = {
        task    = { type = "string", description = "What to do, with the goal and the platform." }
        context = { type = "string", description = "Earlier results the member needs: the brief, drafts, or editor notes." }
      }
      required = ["task"]
    })
  }]
}

output "team" {
  description = "Input for team.py: terraform output -raw team > team.json"
  value = jsonencode({
    lead = {
      base_url = aihub_agent.lead.base_url
      spec     = jsondecode(aihub_agent.lead.spec_json)
    }
    members = { for k, a in aihub_agent.member :
      k => { base_url = a.base_url, spec = jsondecode(a.spec_json) }
    }
  })
}
