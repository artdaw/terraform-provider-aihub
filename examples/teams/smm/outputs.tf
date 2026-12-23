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

output "models" {
  description = "Model of each agent, for example to limit an API key to them."
  value       = merge({ for k, m in local.members : k => m.model }, { lead = local.lead.model })
}
