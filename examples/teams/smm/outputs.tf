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
