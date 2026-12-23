# Observability

aihub has no resource for metrics or traces. It tells you where the metrics
of a server are, and other maintained providers do the rest:

| What you want to see | Where it comes from | Provider |
|----------------------|---------------------|----------|
| Load, latency and throughput of a vLLM server | `aihub_vllm_deployment.metrics_url` | aihub, [`kreuzwerker/docker`](https://registry.terraform.io/providers/kreuzwerker/docker/latest) |
| Trace and cost of each call through OpenRouter | `openrouter_observability_destination` | [`OpenRouterTeam/openrouter`](https://registry.terraform.io/providers/OpenRouterTeam/openrouter/latest) |
| Steps inside your application | Tracing in the application | none |

## Self-hosted: vLLM, Prometheus and Grafana

[`examples/integrations/observability/self-hosted`](../../examples/integrations/observability/self-hosted)
runs the three servers on one Docker host. Prometheus scrapes the
`metrics_url` of the deployment, and Grafana starts with a vLLM dashboard.

```sh
export TF_VAR_grafana_admin_password='choose-one'
terraform init
terraform apply
terraform output grafana_url
```

It needs an NVIDIA GPU. For a CPU build of vLLM, set `vllm_image` and
`gpu_count = 0`.

- **`localhost` is different in a container.** `metrics_url` is
  `http://localhost:8000/metrics` for a local Docker socket. Inside the
  Prometheus container, `localhost` is Prometheus. The example replaces it
  with `host.docker.internal`.
- **The provider does not check `metrics_url`.** If the server does not
  answer, the `vllm` target is `DOWN` at `http://localhost:9090/targets`.
- **Metrics have no login.** The vLLM container publishes its port, with
  `/metrics`, on all interfaces of the host. Close the port in a firewall if
  the network is not trusted. The example publishes Prometheus and Grafana
  on `127.0.0.1` only.
- **The Grafana password is in the Terraform state.** Use an encrypted
  remote backend.

The dashboard uses these metrics:

| Metric | Meaning |
|--------|---------|
| `vllm:num_requests_running`, `vllm:num_requests_waiting` | Load. Waiting requests that stay above zero mean that the server is at capacity. |
| `vllm:prompt_tokens_total`, `vllm:generation_tokens_total` | Input and output tokens. |
| `vllm:time_to_first_token_seconds` | Delay before the first output token. |
| `vllm:kv_cache_usage_perc` | KV cache in use, 0 to 1. |

Ollama has no metrics endpoint, so `aihub_ollama_model` has no `metrics_url`.

## Gateway: traces and cost from OpenRouter

[`examples/integrations/observability/openrouter`](../../examples/integrations/observability/openrouter)
tells OpenRouter to send each call to Langfuse. OpenRouter sends the trace,
so agents and runners do not change. This also works for the
[SMM team](../../examples/teams/smm).

```hcl
resource "openrouter_observability_destination" "langfuse" {
  name                      = "langfuse"
  type                      = "langfuse"
  enabled                   = true
  broadcast_generation_cost = true
  privacy_mode              = true

  config = {
    baseUrl = jsonencode("https://cloud.langfuse.com")
  }
  config_secrets_wo = {
    publicKey = jsonencode(var.langfuse_public_key)
    secretKey = jsonencode(var.langfuse_secret_key)
  }
  config_secrets_wo_version = 1
}
```

- **Keys:** the provider needs an OpenRouter *management* key in
  `$OPENROUTER_MANAGEMENT_KEY`. An inference key does not work.
- **Secrets stay out of the state.** `config_secrets_wo` is write-only and
  needs Terraform 1.11. To change the Langfuse keys, change the values and
  increase `config_secrets_wo_version`.
- **Prompts are not sent by default.** With `privacy_mode = true`, OpenRouter
  sends only metadata. Set `send_content = true` in the example to send
  prompts and answers too.
- **Other tools:** set `type` to `otel-collector`, `datadog`, `grafana` or
  another supported type. The keys of `config` depend on the type.
- **One agent only:** `api_key_hashes` limits the destination to some keys.

You can create the Langfuse project and its keys in the Langfuse UI, or with
the [`langfuse/langfuse`](https://registry.terraform.io/providers/langfuse/langfuse/latest)
provider (`langfuse_project`, `langfuse_project_api_key`). That provider is
beta and maintained by the community.

## Runner: tracing belongs to the application

Terraform runs at plan and apply time and never sees a request. OpenRouter
sees single model calls, not the steps between them. To connect the calls of
one run, or to trace calls to a self-hosted server, add tracing to the
program that sends the requests, for example with OpenTelemetry.

## Tested versions

Last tested on 2026-12-23 with Terraform 1.17.3:

| Component | Version | Test |
|-----------|---------|------|
| `artdaw/aihub` | 0.2.0 (built from source) | apply and destroy |
| `kreuzwerker/docker` | 4.7.0 | apply and destroy |
| `OpenRouterTeam/openrouter` | 0.3.511 | validate and plan only |
| Prometheus | 3.17.0 | scraped `metrics_url` |
| Grafana | 13.4.1 | loaded the dashboard and queried Prometheus |

The self-hosted test used a small stand-in server for vLLM, because it ran
without a GPU. The metric names come from the source of vLLM 0.35.0.
