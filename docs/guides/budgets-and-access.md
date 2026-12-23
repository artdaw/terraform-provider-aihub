# Budgets and access

aihub has no resource for keys, budgets or roles. The vendor or gateway that
bills the calls must enforce the limit, and each one has an official
Terraform provider. Use it next to aihub:

| Endpoint | Provider | Spend limit | Allowed models | Example |
|----------|----------|-------------|----------------|---------|
| OpenRouter | [`OpenRouterTeam/openrouter`](https://registry.terraform.io/providers/OpenRouterTeam/openrouter/latest) | `openrouter_api_key` | `openrouter_guardrail_policy_model_availability` | [`budgets/openrouter`](../../examples/integrations/budgets/openrouter) |
| OpenAI | [`openai/openai`](https://registry.terraform.io/providers/openai/openai/latest) | `openai_project_spend_limit` | `openai_project_model_permissions` | [`budgets/openai`](../../examples/integrations/budgets/openai) |
| LiteLLM | [`BerriAI/litellm`](https://registry.terraform.io/providers/BerriAI/litellm/latest) | `litellm_team`, `litellm_key` | `models` of the team and the key | [`budgets/litellm`](../../examples/integrations/budgets/litellm) |

> **Keys are in the Terraform state.** `openrouter_api_key.key` and
> `litellm_key.key` are marked sensitive, so Terraform hides them in its
> output, but the state holds them in plain text. Use an encrypted remote
> backend and limit who can read it.

## OpenRouter: one key per agent

The example uses the [SMM team](../../examples/teams/smm) as a module and
creates one key with a daily limit for each of its five agents:

```hcl
resource "openrouter_api_key" "agent" {
  for_each    = module.team.models
  name        = "smm-${each.key}"
  limit       = var.daily_limit_usd[each.key]
  limit_reset = "daily"
}
```

An agent that reaches its limit stops, and the other agents continue. The
OpenRouter activity page shows the cost per key, so per agent. One policy
allows only the team's models for these keys.

```sh
export OPENROUTER_MANAGEMENT_KEY=...       # creates keys and policies
export TF_VAR_openrouter_api_key=sk-or-... # checks the model IDs
export TF_VAR_workspace_id=...             # UUID; not needed with a workspace-scoped management key

cd examples/integrations/budgets/openrouter
terraform init
terraform apply

terraform output -raw team > team.json     # contains no keys
export OPENROUTER_AGENT_KEYS="$(terraform output -raw agent_keys)"
python3 ../../../teams/smm/team.py "Announce point-in-time restore for all plans"
```

`team.py` sends each agent's own key when `OPENROUTER_AGENT_KEYS` is set. It
stops if an agent has no key in it, so no call goes around a limit.

`limit_reset = "daily"` resets at midnight UTC. `openrouter_api_key` also has
`usage_daily`, `usage_weekly` and `usage_monthly`. They are values from the
last refresh, not monitoring. For traces with the cost of each call, see the
[observability guide](observability.md).

## OpenAI: one project per workload

OpenAI sets limits on projects. The example creates a project with one
allowed model, a hard monthly limit, and a service account for the runner.

- The provider needs an Admin API key in `$OPENAI_ADMIN_KEY`.
- `threshold_amount` is in cents. The example takes USD and multiplies by 100.
- `openai_project_service_account` creates the account without an API key.
  Create the key outside Terraform. It is then not in the state.
- `openai_project_spend_alert` sends an email at a threshold and does not
  stop requests. `openai_project_spend_limit` is the hard limit.

## LiteLLM: a team budget and a key budget

The example uses the routes of the
[LiteLLM routing example](../../examples/integrations/litellm). The team can
spend 50 USD in 30 days, and the agent's key 2 USD per day of it. Both limits
apply to each call.

- The proxy needs a database and the master key, as in the
  [LiteLLM guide](litellm.md).
- LiteLLM computes spend from its price list. A route to a local model, such
  as `team-local`, costs 0 and never reaches a budget. Limit it with
  `rpm_limit` or `tpm_limit`, or set prices on `litellm_model`.
- Give the runner `litellm_key.reviewer.key`, never the master key.
- `provider "aihub"` keeps the master key: `api_key` must be known at plan
  time, and a new `litellm_key` is not.

## Tested versions

Last tested on 2026-12-23 with Terraform 1.17.3, with `terraform validate`
and `terraform plan`. No keys, projects or budgets were created.

| Provider | Version |
|----------|---------|
| `artdaw/aihub` | 0.2.0 (built from source) |
| `OpenRouterTeam/openrouter` | 0.3.511 |
| `openai/openai` | 2.5.0 |
| `BerriAI/litellm` | 1.115.0 |
