# Terraform Provider AIHub

[![CI](https://github.com/artdaw/terraform-provider-aihub/actions/workflows/ci.yml/badge.svg)](https://github.com/artdaw/terraform-provider-aihub/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/artdaw/terraform-provider-aihub)](https://goreportcard.com/report/github.com/artdaw/terraform-provider-aihub)
![Terraform](https://img.shields.io/badge/Terraform-Plugin--Framework-7B42BC)

<p align="center">
  <img src="docs/logo.png" alt="aihub" width="180"/>
</p>

**One Terraform provider for every OpenAI-compatible AI endpoint.**

Manage AI model catalogues and agent resources as code against OpenAI, or
any OpenAI-compatible backend: **Ollama, vLLM, LM Studio, llama.cpp,
LocalAI, SGLang, OpenRouter, Groq, Together, and more.** If it serves
`GET /v1/models` and `/v1/chat/completions`, this provider can drive it.

## Resources and data sources

| Name | Kind | What it does |
|------|------|--------------|
| [`aihub_models`](docs/data-sources/models.md) | data source | Lists the models an endpoint serves |
| [`aihub_ollama_model`](docs/resources/ollama_model.md) | resource | Pulls a model, or creates one from a base model, on Ollama |
| [`aihub_vllm_deployment`](docs/resources/vllm_deployment.md) | resource | Runs a vLLM server as a Docker container |
| [`aihub_agent`](docs/resources/agent.md) | resource | A portable agent kept in Terraform state |
| [`aihub_fine_tuning_job`](docs/resources/fine_tuning_job.md) | resource | Runs a fine-tuning job on the OpenAI fine-tuning API |

Provider arguments are in [`docs/index.md`](docs/index.md).

## Quick start

```hcl
terraform {
  required_providers {
    aihub = {
      source  = "registry.terraform.io/artdaw/aihub"
      version = "~> 0.1.0"
    }
  }
}

# A local Ollama server — no key needed
provider "aihub" {
  base_url = "http://localhost:11434/v1"
}

data "aihub_models" "local" {}

output "available" {
  value = [for m in data.aihub_models.local.models : m.id]
}
```

Cloud endpoints work the same way:

```hcl
provider "aihub" {
  base_url = "https://api.openai.com/v1"
  api_key  = var.openai_api_key   # falls back to $OPENAI_API_KEY
}
```

Multiple endpoints in one configuration? Use provider aliases — see
[`examples/data-sources/aihub_models/multi-endpoint`](examples/data-sources/aihub_models/multi-endpoint/main.tf).

## Examples

> [!TIP]
> **Start with the agent team: [`teams/smm`](examples/teams/smm).**
> Five agents on five vendors' models (Claude, Gemini, Grok, GPT, DeepSeek) through one OpenRouter key.
> A lead plans and delegates; a researcher, an X writer, a LinkedIn writer, and an editor do the work.
> Terraform defines the team and checks every model; a small Python runner runs it.
> Tested with real models; one run costs about $0.15-0.20.
> [`examples/README.md`](examples/README.md) explains step by step how it works.

| Example | Description |
| --- | --- |
| ⭐ **[`teams/smm`](examples/teams/smm)** | **A team of five agents on five vendors' models (OpenRouter) that writes posts for X and LinkedIn, with a Python runner.** |
| [`data-sources/aihub_models/basic`](examples/data-sources/aihub_models/basic) | List the models of a local Ollama server. No key needed. |
| [`data-sources/aihub_models/multi-endpoint`](examples/data-sources/aihub_models/multi-endpoint) | List models from OpenAI and Ollama at the same time with provider aliases. |
| [`resources/aihub_ollama_model/basic`](examples/resources/aihub_ollama_model/basic) | Pull a model into Ollama and build a custom model with its own system prompt. |
| [`resources/aihub_vllm_deployment/basic`](examples/resources/aihub_vllm_deployment/basic) | Run a vLLM server in Docker and wait until it serves the model. |
| [`resources/aihub_agent/basic`](examples/resources/aihub_agent/basic) | One agent definition with a tool, checked against Ollama and OpenAI. |
| [`resources/aihub_fine_tuning_job/basic`](examples/resources/aihub_fine_tuning_job/basic) | Upload training data, start an OpenAI fine-tuning job, and use the result in an agent. Paid. |
| [`integrations/litellm`](examples/integrations/litellm) | Route an Ollama model through a LiteLLM gateway with the official LiteLLM provider. |
| [`integrations/observability/self-hosted`](examples/integrations/observability/self-hosted) | Run vLLM with Prometheus and a Grafana dashboard on one Docker host. |
| [`integrations/observability/openrouter`](examples/integrations/observability/openrouter) | Send a trace with the cost of every OpenRouter call to Langfuse. |
| [`integrations/budgets/openrouter`](examples/integrations/budgets/openrouter) | One OpenRouter key with a daily spend limit for each agent of the SMM team. |
| [`integrations/budgets/openai`](examples/integrations/budgets/openai) | An OpenAI project with one allowed model and a hard monthly spend limit. |
| [`integrations/budgets/litellm`](examples/integrations/budgets/litellm) | A LiteLLM team budget and a key with a daily budget for one agent. |

## Manage local model servers

Pull models and build custom models on Ollama:

```hcl
provider "aihub" {
  base_url = "http://localhost:11434/v1" # ollama_url defaults to http://localhost:11434
}

resource "aihub_ollama_model" "base" {
  name = "llama3.2:1b"
}

resource "aihub_ollama_model" "reviewer" {
  name       = "tf-reviewer"
  from       = aihub_ollama_model.base.name
  system     = "You review Terraform code. Answer briefly."
  parameters = jsonencode({ temperature = 0.2 })
}
```

Run a vLLM server as a Docker container:

```hcl
resource "aihub_vllm_deployment" "qwen" {
  name  = "qwen"
  model = "Qwen/Qwen2.5-0.5B-Instruct"
  port  = 8000
  env   = { HF_TOKEN = var.hf_token }
}

output "qwen_base_url" {
  value = aihub_vllm_deployment.qwen.base_url # http://localhost:8000/v1
}
```

The provider waits until the server answers before the apply finishes.
See [`docs/resources`](docs/resources) and [`examples/resources`](examples/resources).

## Portable agents

Define an agent once and resolve it against any backend. The agent lives
in Terraform state: the provider checks that the endpoint serves the model
and renders a chat-completions request template in `spec_json`.

```hcl
resource "aihub_agent" "reviewer" {
  name          = "tf-reviewer"
  model         = aihub_ollama_model.base.name
  system_prompt = "You review Terraform code. Answer briefly."
  temperature   = 0.2

  tools = [{
    name       = "read_file"
    parameters = jsonencode({ type = "object", properties = { path = { type = "string" } } })
  }]
}

output "reviewer" {
  value = { url = aihub_agent.reviewer.base_url, request = jsondecode(aihub_agent.reviewer.spec_json) }
}
```

Point the same definition at another backend with `provider = aihub.<alias>`
— see [`examples/resources/aihub_agent`](examples/resources/aihub_agent/basic/main.tf).

## Fine-tuning

Fine-tune a model on the OpenAI fine-tuning API and use the result in an
agent. Each new job is billed, so review the plan: changing the training
file content starts a new job. Destroy keeps the fine-tuned model.

```hcl
resource "aihub_fine_tuning_job" "tf_answers" {
  model         = "gpt-4o-mini-2024-07-18"
  training_file = "${path.module}/training.jsonl"
  n_epochs      = 3
}

resource "aihub_agent" "tf_answers" {
  name  = "tf-answers"
  model = aihub_fine_tuning_job.tf_answers.fine_tuned_model
}
```

## LiteLLM gateway routing

Use the official LiteLLM provider ([`BerriAI/litellm`](https://registry.terraform.io/providers/BerriAI/litellm/latest))
for gateway routes, keys, and teams, and point an aihub provider alias at
the gateway's `/v1` to list its models and define agents on its routes.
See the [LiteLLM guide](docs/guides/litellm.md) and
[`examples/integrations/litellm`](examples/integrations/litellm/main.tf).

## Observability

`aihub_vllm_deployment` exports `metrics_url` for Prometheus, and OpenRouter
can send the trace and cost of every call to Langfuse and other tools.
See the [observability guide](docs/guides/observability.md).

## Budgets and access

Spend limits, keys and allowed models belong to the vendor or gateway that
bills the calls. The [budgets and access guide](docs/guides/budgets-and-access.md)
combines aihub with the official OpenRouter, OpenAI and LiteLLM providers.

## Supported backends

| Backend   | base_url                              | Auth        |
|-----------|---------------------------------------|-------------|
| OpenAI    | `https://api.openai.com/v1`           | API key     |
| Ollama    | `http://localhost:11434/v1`           | none        |
| vLLM      | `http://host:8000/v1`                | optional    |
| LM Studio | `http://localhost:1234/v1`            | none        |
| llama.cpp | `http://localhost:8080/v1`            | none        |
| LocalAI   | `http://localhost:8080/v1`            | optional    |
| OpenRouter| `https://openrouter.ai/api/v1`        | API key     |
| Groq      | `https://api.groq.com/openai/v1`      | API key     |

Anything else speaking the OpenAI wire format: pass its base URL.

## Roadmap

- [x] **Phase 1** — skeleton + `aihub_models` data source (any endpoint)
- [x] **Phase 2** — `aihub_ollama_model` resource (pull/create/remove models)
      and `aihub_vllm_deployment` resource (vLLM in Docker); backend package
- [x] **Phase 3** — portable `aihub_agent` resource (model + system prompt + tools),
      resolved against any backend
- [x] **Phase 4** — `aihub_fine_tuning_job` resource (OpenAI fine-tuning API);
      LiteLLM gateway routing with the official `BerriAI/litellm` provider
- [x] **Phase 5** — operate: `metrics_url` on `aihub_vllm_deployment`, model prices
      in `aihub_models`, and guides for observability (Prometheus, Grafana, Langfuse)
      and for budgets and access with the official OpenRouter, OpenAI and LiteLLM
      providers ([spec](docs/specs/phase5-operate.md))

## Authentication

The `api_key` attribute is `Sensitive`. Prefer the `OPENAI_API_KEY`
environment variable or a `sensitive` variable over hardcoding.
The `env` map of `aihub_vllm_deployment` is also `Sensitive`; pass
`HF_TOKEN` there for gated Hugging Face models.

## Development

Requires Go and Terraform. Tested with Terraform 1.5.7 and the latest
release. `aihub_vllm_deployment` needs a Docker
Engine (and the NVIDIA Container Toolkit for GPUs); `aihub_ollama_model`
needs an Ollama server.

    make build   # compile the provider binary
    make test    # unit tests
    make testacc # acceptance tests against fake OpenAI, Ollama and Docker servers (no network, free)

Use `dev_overrides` in `~/.terraformrc` to try local builds without
publishing — see [DEV_SETUP.md](DEV_SETUP.md). Contribution rules are in
[CONTRIBUTING.md](CONTRIBUTING.md); design specs are in [`docs/specs`](docs/specs).

## License

Apache 2.0 — see [LICENSE](LICENSE).
