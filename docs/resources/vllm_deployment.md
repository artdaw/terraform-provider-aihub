# aihub_vllm_deployment (Resource)

A [vLLM](https://docs.vllm.ai) OpenAI-compatible server running as a
Docker container, managed through the Docker Engine API (`docker_host`).

On create, the provider pulls the image if it is missing, creates and
starts the container, and waits until `GET <base_url>/models` answers.

## Example Usage

```hcl
variable "hf_token" {
  type      = string
  sensitive = true
}

resource "aihub_vllm_deployment" "qwen" {
  name  = "qwen"
  model = "Qwen/Qwen2.5-0.5B-Instruct"
  port  = 8000
  args  = ["--max-model-len", "4096"]
  env   = { HF_TOKEN = var.hf_token }
}

output "base_url" {
  value = aihub_vllm_deployment.qwen.base_url
}
```

## Argument Reference

- `name` (String, Required, forces replacement) — Container name.
- `model` (String, Required, forces replacement) — Model to serve,
  passed as `--model`.
- `image` (String, Optional, forces replacement) — Container image.
  Default `vllm/vllm-openai:latest`. An image without a tag or digest is
  pulled as `:latest`.
- `port` (Number, Optional, forces replacement) — Host port for the API,
  1–65535. Default `8000`.
- `gpu_count` (Number, Optional, forces replacement) — NVIDIA GPUs:
  `-1` for all (default), `0` for none, or a count. GPUs need the NVIDIA
  Container Toolkit on the Docker host.
- `args` (List of String, Optional, forces replacement) — Extra vLLM
  arguments, appended after `--model` and `--port`.
- `env` (Map of String, Optional, Sensitive, forces replacement) —
  Container environment, for example `HF_TOKEN`.
- `ready_timeout_seconds` (Number, Optional) — Seconds to wait for the API
  after start. `0` does not wait. Default `1200`.

## Attribute Reference

- `id` (String) — Container ID.
- `base_url` (String) — OpenAI-compatible base URL, including `/v1`.
  The host is `localhost` for a unix socket, or the `tcp://` host.
- `metrics_url` (String) — Prometheus metrics URL of the server, for example
  `http://localhost:8000/metrics`. It is derived from `base_url`; the
  provider does not check that it answers. See the
  [observability guide](../guides/observability.md).

## Behavior

- The container publishes port 8000 to `port`, uses `--ipc=host`, restarts
  `unless-stopped`, and has the label `managed-by=terraform-provider-aihub`.
- If the container stops while the provider waits, or the timeout passes,
  the apply fails and Terraform marks the resource tainted. The next apply
  replaces it. Run `docker logs <name>` to see why vLLM stopped.
- A container deleted outside Terraform is created again on the next apply.
- `terraform destroy` force-removes the container.
- Import is not supported.
