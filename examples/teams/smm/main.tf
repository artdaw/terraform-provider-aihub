# A social media (SMM) team for X and LinkedIn on OpenRouter.
# Terraform defines and checks the agents. team.py runs them.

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
