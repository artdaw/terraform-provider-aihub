# aihub_models (Data Source)

Lists the models that the endpoint serves (`GET <base_url>/models`),
sorted by `id`.

## Example Usage

```hcl
data "aihub_models" "local" {}

output "available" {
  value = [for m in data.aihub_models.local.models : m.id]
}
```

### Limit the cost of one agent call

With an endpoint that reports prices, such as OpenRouter, a plan can show
the highest output cost of one call:

```hcl
locals {
  prices = { for m in data.aihub_models.openrouter.models : m.id => m.pricing }

  # Highest output cost of one call, in USD. Input tokens cost extra.
  max_output_usd = aihub_agent.writer.max_tokens * tonumber(local.prices[aihub_agent.writer.model].completion)
}

check "call_cost" {
  assert {
    condition     = local.max_output_usd <= 0.10
    error_message = "One call can cost ${local.max_output_usd} USD."
  }
}
```

A failed `check` is a warning. It does not stop the apply, and it does not
limit spend at run time.

## Attribute Reference

- `id` (String) — The endpoint base URL.
- `models` (List of Object) — The models:
  - `id` (String) — Model identifier.
  - `owned_by` (String) — Owner; empty if the endpoint does not report one.
  - `created` (Number) — Unix creation time; `0` if the endpoint does not report one.
  - `pricing` (Object) — Token prices; null if the endpoint does not report
    them. No extra request is made.
    - `prompt` (String) — USD per input token.
    - `completion` (String) — USD per output token.

Prices are strings with the digits that the endpoint sent. Convert them
with `tonumber()`. OpenRouter reports `-1` for router models without a
fixed price, such as `openrouter/auto`. For some models, long prompts cost more
than the reported price.

OpenRouter reports prices. OpenAI, Ollama, vLLM (0.35.0) and the LiteLLM
proxy (1.115.0) do not. A `pricing` object without `prompt` and
`completion`, for example with prices per million tokens under other names,
is ignored.
