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
