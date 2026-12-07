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
