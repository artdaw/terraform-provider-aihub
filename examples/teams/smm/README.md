# SMM agent team for X and LinkedIn (OpenRouter)

A team of five agents that turns one request into posts for X and LinkedIn.
All agents use [OpenRouter](https://openrouter.ai), one OpenAI-compatible gateway, with models from five vendors.
Terraform defines the agents and checks that each model ID exists on OpenRouter.
`team.py` runs the team. aihub does not run agents.

For a step-by-step explanation of how the example works, read [examples/README.md](../../README.md#how-the-smm-team-example-works).

| Role | Model | Job |
| --- | --- | --- |
| `lead` | `anthropic/claude-sonnet-5.5` | Plans the campaign, gives tasks to members, and returns the final posts |
| `researcher` | `google/gemini-3.8-flash` | Writes a research brief: audience pains, facts with a check mark, angles |
| `x_writer` | `x-ai/grok-4.7` | Writes a single post and a thread for X (280 characters per post) |
| `linkedin_writer` | `openai/gpt-5.6-luna` | Writes one LinkedIn post (120-250 words) |
| `editor` | `deepseek/deepseek-v4.1-flash` | Checks each draft: limits, banned words, facts, voice, call to action |

To change a model, edit `local.members` or `local.lead` in `locals.tf`.
Use the IDs from `https://openrouter.ai/api/v1/models`. The lead needs a model with reliable tool calls.

## System prompts

Each role has a template in `prompts/<role>.md.tftpl`.
Terraform fills it with `var.brand`: name, product, audience, voice, banned words, and call to action.
The lead's prompt lists the members from `local.members`, so a new member appears there and gets an `ask_<member>` tool.

## Custom prompts

`var.custom_prompts` adds instructions to the end of one role's prompt.
Use it for one campaign, without editing the templates:

```hcl
# campaign.auto.tfvars
custom_prompts = {
  lead     = "This campaign is for the launch week. Plan 1 X thread and 1 LinkedIn post."
  x_writer = "Mention the launch date: 2027-01-15."
  editor   = "The word 'serverless' is not allowed in this campaign."
}
```

A change to a prompt is an in-place update of that agent. `terraform plan` shows the change.

## Run it

Requirements: Terraform, Python 3.9 or later, and an OpenRouter API key with credit.
Keep the key in the environment. Do not put it in `*.tfvars` or in Git.

```sh
# fish: set -x OPENROUTER_API_KEY sk-or-...; set -x TF_VAR_openrouter_api_key $OPENROUTER_API_KEY
export OPENROUTER_API_KEY=sk-or-...
export TF_VAR_openrouter_api_key="$OPENROUTER_API_KEY"

terraform init
terraform apply                    # checks the five model IDs; no model calls
terraform output -raw team > team.json
python3 team.py "Announce point-in-time restore for all plans"
```

`team.py` prints the members' tasks to stderr and the final posts to stdout.
It sends the key only to `openrouter.ai`. `team.json` contains no key.
One run makes about 6-10 model calls.

## Cost

Our test: 3 full runs and 1 single editor call cost $0.56, so about $0.15-0.20 per run.
Most of the cost is the lead: on each round it gets the full history again.
To make a run cheaper, use a cheaper lead (for example `anthropic/claude-haiku-5.5`),
use an editor that does not reason, or set a lower `MAX_ROUNDS` in `team.py`.
Check the real cost on the OpenRouter activity page.

For one key and one daily spend limit per agent, use
[`integrations/budgets/openrouter`](../../integrations/budgets/openrouter).

## Add a member

1. Add an entry to `local.members`.
2. Add `prompts/<role>.md.tftpl`.
3. Add the role to the `custom_prompts` validation list.
4. Run `terraform apply` and write `team.json` again. The lead gets `ask_<role>` automatically.

## Limits

- Members do not remember earlier tasks. The lead sends the brief and the drafts in `context`.
- The output is a draft. A human must check the facts marked `[check]` before publishing.
- `team.py` does not publish to X or LinkedIn.
- The Terraform state does not contain the key. Terraform does not save provider settings in state.
