# aihub_ollama_model (Resource)

A model on an Ollama server, managed through the native Ollama API
(`ollama_url`).

- Without `from`, the model is **pulled** from the Ollama library.
- With `from`, a custom model is **created** from that base model, with an
  optional system prompt, template, and parameters. The base model must
  already exist on the server; declare it as another `aihub_ollama_model`.

## Example Usage

```hcl
resource "aihub_ollama_model" "base" {
  name = "llama3.2:1b"
}

resource "aihub_ollama_model" "reviewer" {
  name       = "tf-reviewer"
  from       = aihub_ollama_model.base.name
  system     = "You review Terraform code. Answer briefly."
  parameters = jsonencode({ temperature = 0.2, stop = ["</answer>"] })
}
```

## Argument Reference

All arguments force a new resource when they change.

- `name` (String, Required) — Model name, for example `llama3.2:1b`.
  A name without a tag means `:latest`.
- `from` (String, Optional) — Base model. Set it to create a custom model.
- `system` (String, Optional) — System prompt. Requires `from`.
- `template` (String, Optional) — Prompt template. Requires `from`.
- `parameters` (String, Optional) — JSON object of model parameters,
  usually written with `jsonencode()`. Requires `from`.

## Attribute Reference

- `id` (String) — Same as `name`.
- `digest` (String) — Model digest reported by Ollama.
- `size` (Number) — Model size in bytes.

## Behavior

- A model deleted outside Terraform is created again on the next apply.
- `terraform destroy` deletes the model. A model that is already gone is
  not an error.
- Pulls can take a long time. There is no provider timeout; press Ctrl-C
  to cancel.

## Import

A pulled model can be imported by name:

```sh
terraform import aihub_ollama_model.base llama3.2:1b
```
