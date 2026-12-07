# aihub_agent (Resource)

A portable agent: model, system prompt, tools, and sampling settings.
The agent exists only in Terraform state; no remote object is created.
It resolves against the endpoint of its provider instance, so the same
definition works on any OpenAI-compatible backend. Choose the backend with
`provider = aihub.<alias>`.

On create and update, the provider checks that the endpoint serves the
model (`GET <base_url>/models`). It renders `spec_json`, a request template
that applications send to `POST <base_url>/chat/completions` after they
append the user messages.

## Example Usage

```hcl
resource "aihub_ollama_model" "base" {
  name = "llama3.2:1b"
}

resource "aihub_agent" "reviewer" {
  name          = "tf-reviewer"
  model         = aihub_ollama_model.base.name # checked after the pull
  system_prompt = "You review Terraform code. Answer briefly."
  temperature   = 0.2
  max_tokens    = 512

  tools = [{
    name        = "read_file"
    description = "Read a file from the repository."
    parameters = jsonencode({
      type       = "object"
      properties = { path = { type = "string" } }
      required   = ["path"]
    })
  }]
}

output "reviewer_spec" {
  value = jsondecode(aihub_agent.reviewer.spec_json)
}
```

## Argument Reference

- `name` (String, Required, forces replacement) — Agent name.
- `model` (String, Required) — Model ID on the endpoint. A name without a
  tag matches `<name>:latest`.
- `system_prompt` (String, Optional) — System message.
- `temperature` (Number, Optional) — Sampling temperature, 0–2. Not sent
  when not set.
- `max_tokens` (Number, Optional) — Output token limit, 1 or more. Not sent
  when not set.
- `tools` (List of Object, Optional) — Function tools:
  - `name` (String, Required) — 1–64 characters from `a-z A-Z 0-9 _ -`,
    unique in the agent.
  - `description` (String, Optional).
  - `parameters` (String, Optional) — JSON Schema object, usually written
    with `jsonencode()`.
- `validate_model` (Boolean, Optional) — Check at apply time that the
  endpoint serves `model`. Default `true`. Set `false` for gateways that do
  not serve `/models`.

All arguments except `name` change in place.

## Attribute Reference

- `id` (String) — Same as `name`.
- `base_url` (String) — The provider's `base_url`.
- `spec_json` (String) — Compact JSON in the chat-completions shape, keys
  in this order: `model`, `messages` (one `system` message), `tools`
  (`{"type":"function","function":{...}}`), `temperature`, `max_tokens`.
  Unset parts are left out. It is known at plan time.

Example `spec_json` for `model = "gpt-4o"` and
`system_prompt = "Be brief."`:

```json
{"model":"gpt-4o","messages":[{"role":"system","content":"Be brief."}]}
```

## Behavior

- The model check runs at apply time, so a model created in the same apply
  passes. A model removed later is not detected on refresh; the next change
  to the agent checks it again.
- Read and destroy make no remote calls.
- Import is not supported: there is no remote object.
