# LiteLLM gateway routing

aihub does not have its own LiteLLM resource. LiteLLM maintains an
official Terraform provider,
[`BerriAI/litellm`](https://registry.terraform.io/providers/BerriAI/litellm/latest),
which manages gateway routes (`litellm_model`), keys, teams, budgets and
fallbacks. Its CI checks it against the LiteLLM proxy API on every release.
Use it together with aihub:

| Task | Provider | Resource |
|------|----------|----------|
| Pull or build the model on Ollama | aihub | `aihub_ollama_model` |
| Run vLLM | aihub | `aihub_vllm_deployment` |
| Route a gateway model name to a backend | litellm | `litellm_model` |
| Keys, teams, budgets ([guide](budgets-and-access.md)), fallbacks | litellm | `litellm_key`, `litellm_team`, ... |
| List what the gateway serves | aihub (gateway alias) | `aihub_models` |
| Define an agent on a gateway route | aihub (gateway alias) | `aihub_agent` |

## How it fits together

The LiteLLM proxy serves the OpenAI API at `/v1`. Point a second aihub
provider instance at it:

```hcl
provider "aihub" {
  alias    = "gateway"
  base_url = "http://localhost:4000/v1"
  api_key  = var.litellm_master_key
}
```

Route a gateway model name to an Ollama model that aihub manages:

```hcl
resource "litellm_model" "local" {
  model_name          = "team-local"
  custom_llm_provider = "ollama_chat"                  # routes to ollama_chat/<base_model>
  base_model          = aihub_ollama_model.llama.name  # pulled first
  model_api_base      = "http://localhost:11434"       # Ollama as the proxy sees it
  mode                = "chat"
}

resource "aihub_agent" "reviewer" {
  provider = aihub.gateway
  name     = "tf-reviewer"
  model    = litellm_model.local.model_name # checked on the gateway's /v1/models
}
```

The references order the apply: pull the model, add the route, then check
the agent's model on the gateway.

The full example is
[`examples/integrations/litellm`](../../examples/integrations/litellm/main.tf).

## Requirements

- The LiteLLM proxy must store models in its database
  (`store_model_in_db: true`). Otherwise routes added through the API do
  not persist.
- The `litellm` provider needs the proxy's master key (`api_key`, or
  `$LITELLM_API_KEY`).
- If the proxy runs in Docker, `model_api_base` must be the Ollama address
  as seen from the container, for example `http://host.docker.internal:11434`.
- `litellm_model.model_api_key` is stored in Terraform state. The LiteLLM
  provider offers write-only `model_api_key_wo` (Terraform 1.11+) and
  `litellm_credential` to keep keys out of state.
