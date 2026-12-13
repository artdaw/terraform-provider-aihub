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
