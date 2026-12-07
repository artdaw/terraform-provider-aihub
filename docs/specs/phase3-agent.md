# Spec: Phase 3 — portable `aihub_agent` resource

## Goal

Define an agent (model + system prompt + tools + sampling settings) once in
Terraform and resolve it against any OpenAI-compatible backend. The backend
is the provider instance (use `provider = aihub.<alias>` to choose it).

The agent exists only in Terraform state. Backends have no shared API that
stores agents, so the provider does not create any remote object. It checks
that the backend serves the model, and it outputs a request template that
applications send to `POST <base_url>/chat/completions`.

## `aihub_agent`

Arguments:

| Argument | Purpose | Valid values | Default | Replace |
|---|---|---|---|---|
| `name` | agent name | non-empty string | — (required) | yes |
| `model` | model ID on the backend | non-empty string | — (required) | no |
| `system_prompt` | system message | string | none | no |
| `temperature` | sampling temperature | 0–2 | not sent | no |
| `max_tokens` | output token limit | ≥ 1 | not sent | no |
| `tools` | function tools | list of `{name, description, parameters}` | none | no |
| `validate_model` | check that the backend serves `model` | bool | `true` | no |

Tool fields:

- `name` (required) — 1–64 characters from `a-z A-Z 0-9 _ -`; unique in the agent.
- `description` (optional).
- `parameters` (optional) — JSON Schema object as a JSON string, usually
  written with `jsonencode()`.

Computed:

- `id` — same as `name`.
- `base_url` — the provider's `base_url`.
- `spec_json` — a compact JSON object in the OpenAI chat-completions shape:
  `model`, `messages` (one `system` message when `system_prompt` is set),
  `tools` (`{"type":"function","function":{...}}` each, when set),
  `temperature` and `max_tokens` (when set). Keys appear in that order.

## Behavior

- Plan: `spec_json` and `base_url` are known at plan time when all arguments
  are known, so the plan shows the real diff.
- Create and update: when `validate_model` is true, the provider calls
  `GET <base_url>/models`. If the model is not in the list, the apply fails
  with an error that names the model and the endpoint. The check runs at
  apply time, so a model created in the same apply (for example by
  `aihub_ollama_model`) passes.
- A model name without a tag matches `<name>:latest` in the list, and the
  reverse (same rule as `aihub_ollama_model`).
- Changing any argument except `name` updates the agent in place.
- Read and delete make no remote calls.

## Acceptance criteria

1. Create stores `spec_json` with the exact expected JSON and `base_url`.
2. A model that the backend does not serve fails the apply.
3. With `validate_model = false`, a missing model does not fail.
4. Changing `system_prompt` is an in-place update and changes `spec_json`.
5. An invalid tool (bad name, duplicate name, `parameters` not a JSON
   object) fails at plan time.
6. `llama3.2` matches a served `llama3.2:latest`.
7. Phase 1 and 2 tests still pass.

## Assumptions

- State only (user decision, 2026-12-07). No OpenAI Assistants API: it is
  OpenAI-only and deprecated.
- `spec_json` uses the chat-completions shape because every listed backend
  supports `/v1/chat/completions`.
- Only function tools are supported. That is the only tool type that all
  OpenAI-compatible backends share.
- The model check is at apply time, not plan time, so dependencies created
  in the same apply work. A model that disappears later is not detected on
  refresh; the next change to the agent checks it again.
- `validate_model` exists because some gateways do not serve `/models`.
- No import: there is no remote object to import.
