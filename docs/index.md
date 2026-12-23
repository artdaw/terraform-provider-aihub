# aihub Provider

The `aihub` provider manages AI models and agent resources on any
OpenAI-compatible endpoint.

One provider instance targets one endpoint; use provider `alias` to
manage several endpoints in one configuration.

## Example Usage

```hcl
provider "aihub" {
  base_url = "http://localhost:11434/v1"
}

data "aihub_models" "local" {}
```

## Argument Reference

- `base_url` (String, Optional) — Base URL of the OpenAI-compatible API,
  including any `/v1` suffix. Defaults to `$AIHUB_BASE_URL`, then
  `https://api.openai.com/v1`.
- `api_key` (String, Optional, Sensitive) — Bearer token. Defaults to
  `$OPENAI_API_KEY`. Local servers can omit it.
- `ollama_url` (String, Optional) — Native Ollama API URL (`/api/*`), used
  by `aihub_ollama_model`. Defaults to `base_url` without a trailing `/v1`.
- `docker_host` (String, Optional) — Docker Engine API, used by
  `aihub_vllm_deployment`: `unix:///path` or `tcp://host:port` (plain HTTP;
  TLS and `ssh://` are not supported). Defaults to `$DOCKER_HOST`, then
  `unix:///var/run/docker.sock`. It is checked only when a vLLM deployment
  is used.

All provider arguments must be known at plan time.

## Resources and data sources

- [`aihub_models`](data-sources/models.md) — list the models of the endpoint.
- [`aihub_ollama_model`](resources/ollama_model.md) — pull or create a model on Ollama.
- [`aihub_vllm_deployment`](resources/vllm_deployment.md) — run vLLM in Docker.
- [`aihub_agent`](resources/agent.md) — a portable agent, kept in Terraform state.
- [`aihub_fine_tuning_job`](resources/fine_tuning_job.md) — a fine-tuning job on the OpenAI API.

## Guides

- [LiteLLM gateway routing](guides/litellm.md) — use aihub with the official LiteLLM provider.
- [Observability](guides/observability.md) — vLLM metrics in Grafana, OpenRouter traces and cost in Langfuse.
- [Budgets and access](guides/budgets-and-access.md) — spend limits and allowed models with the OpenRouter, OpenAI and LiteLLM providers.
