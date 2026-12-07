# Spec: Phase 2 — backends, `aihub_ollama_model`, `aihub_vllm_deployment`

## Goal

Manage local model servers as code:

- pull, create, and remove models on an Ollama server;
- run a vLLM OpenAI-compatible server as a Docker container.

## Provider configuration (new arguments)

| Argument | Purpose | Valid values | Default |
|---|---|---|---|
| `ollama_url` | Native Ollama API (`/api/*`), not the `/v1` OpenAI API | absolute `http://` or `https://` URL | `base_url` with a trailing `/v1` removed |
| `docker_host` | Docker Engine API used by `aihub_vllm_deployment` | `unix:///path` or `tcp://host:port` (plain HTTP) | `$DOCKER_HOST`, then `unix:///var/run/docker.sock` |

An invalid explicit `ollama_url` fails at provider configuration.
An unsupported `docker_host` fails only when `aihub_vllm_deployment` is used,
so the data source keeps working when `$DOCKER_HOST` is an `ssh://` URL.

## `aihub_ollama_model`

Arguments (all force replacement when changed):

- `name` (required) — model name, for example `llama3.2:1b`.
- `from` (optional) — base model. When set, the resource **creates** a custom
  model `name` from `from`. When not set, the resource **pulls** `name`.
- `system`, `template` (optional) — only with `from`.
- `parameters` (optional) — JSON object string, for example
  `jsonencode({ temperature = 0.2 })`. Only with `from`.

Computed: `id` (= `name`), `digest`, `size`.

Behavior:

- Create: pull or create; then read the model from `GET /api/tags`.
- Read: if the model is not in `/api/tags`, remove it from state (Terraform plans a re-create).
  A name without a tag matches `<name>:latest`.
- Delete: `DELETE /api/delete`. A model that is already gone is not an error.
- Import: `terraform import aihub_ollama_model.x <name>` imports a pulled model.
- Errors from the Ollama stream (`{"error": ...}`) fail the apply with that message.

## `aihub_vllm_deployment`

Arguments:

| Argument | Purpose | Valid values | Default | Replace |
|---|---|---|---|---|
| `name` | container name | Docker name | — (required) | yes |
| `model` | model passed as `--model` | Hugging Face id or path | — (required) | yes |
| `image` | container image | image reference | `vllm/vllm-openai:latest` | yes |
| `port` | host port for the API | 1–65535 | `8000` | yes |
| `gpu_count` | NVIDIA GPUs | `-1` (all), `0` (none), N | `-1` | yes |
| `args` | extra vLLM arguments | list of strings | none | yes |
| `env` | container environment (sensitive, for `HF_TOKEN`) | map of strings | none | yes |
| `ready_timeout_seconds` | wait for the API after start; `0` = do not wait | ≥ 0 | `1200` | no |

Computed: `id` (container ID), `base_url` (`http://<docker host>:<port>/v1`;
`localhost` for a unix socket).

Behavior:

- Create: pull the image if it is missing, create the container
  (port 8000 published to `port`, `--ipc=host`, restart `unless-stopped`,
  label `managed-by=terraform-provider-aihub`), start it, and wait until
  `GET <base_url>/models` answers with a status below 500.
- If the container stops while waiting, or the timeout passes, the apply fails
  and Terraform marks the resource tainted (replaced on the next apply).
- Read: if the container does not exist, remove it from state.
- Delete: force-remove the container. A container that is already gone is not an error.

## Backend interface

`internal/backend` holds one client per backend API: OpenAI-compatible
(`ListModels`), Ollama native, and Docker Engine. Resources and data sources
depend on these clients, not on raw HTTP.

## Acceptance criteria

1. `aihub_ollama_model` pulls, creates, reads, and deletes against a mock
   Ollama server; a removed model is re-created on the next plan.
2. An Ollama stream error fails the apply with the server message.
3. `aihub_vllm_deployment` pulls a missing image, creates and starts the
   container, waits for readiness, and deletes it, against a mock Docker API.
4. A container that exits during the wait fails the apply.
5. Phase 1 tests still pass.

## Assumptions

- Resource names are `aihub_ollama_model` and `aihub_vllm_deployment`.
  Terraform requires the provider name as the prefix.
- Model contents cannot change in place, so all model arguments force
  replacement. This is the safe and reversible choice.
- `parameters` is a JSON string, not a map. Ollama needs typed values
  (numbers, lists), and a JSON string keeps them exact.
- The base model of a created model must already exist on the server.
  Users can declare it as another `aihub_ollama_model`.
- Docker TLS (`DOCKER_TLS_VERIFY`) and `ssh://` hosts are not supported
  in this phase. The Docker API is called without a version prefix,
  so the daemon uses its own current version.
- A Go interface over the backends is not added yet: only one caller exists
  per operation. Add one when a second backend implements the same operation.
- `vllm_deployment` import is not supported in this phase.
