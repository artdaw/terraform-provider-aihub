# terraform-provider-aihub

[![CI](https://github.com/vuriable/terraform-provider-aihub/actions/workflows/ci.yml/badge.svg)](https://github.com/vuriable/terraform-provider-aihub/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/vuriable/terraform-provider-aihub)](https://goreportcard.com/report/github.com/vuriable/terraform-provider-aihub)
![Terraform](https://img.shields.io/badge/Terraform-Plugin--Framework-7B42BC)

**One Terraform provider for every OpenAI-compatible AI endpoint.**

Manage AI model catalogues and agent resources as code against OpenAI, or
any OpenAI-compatible backend: **Ollama, vLLM, LM Studio, llama.cpp,
LocalAI, SGLang, OpenRouter, Groq, Together, and more.** If it serves
`GET /v1/models` and `/v1/chat/completions`, this provider can drive it.

## Status

Phase 1 (current): provider skeleton + `aihub_models` data source.
Pre-1.0, expect breaking changes; pin the version in your lock file.

## Quick start

```hcl
terraform {
  required_providers {
    aihub = {
      source  = "registry.terraform.io/vuriable/aihub"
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
- [ ] **Phase 2** — `ollama_model` resource (pull/remove models, Modelfiles)
      and `vllm_deployment` resource; backend interface
- [ ] **Phase 3** — portable `agent` resource (model + system prompt + tools),
      resolved against any backend
- [ ] **Phase 4** — fine-tuning jobs, LiteLLM gateway routing

## Authentication

The `api_key` attribute is `Sensitive`. Prefer the `OPENAI_API_KEY`
environment variable or a `sensitive` variable over hardcoding.

## Development

Requires Go and Terraform 1.11+.

    make build   # compile the provider binary
    make test    # unit tests
    make testacc # acceptance tests (in-process mock server; safe & free)

Use `dev_overrides` in `~/.terraformrc` to try local builds without
publishing — see [DEV_SETUP.md](DEV_SETUP.md).

## License

Apache 2.0 — see [LICENSE](LICENSE).
