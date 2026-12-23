# Spec: Phase 5 — Operate: observability, cost, budgets, access

## Goal

Phases 1-4 create AI endpoints and agents. Phase 5 helps users run them:

- see what the model servers and gateways do (metrics and traces);
- know the cost before and after a run;
- limit spend;
- control who can use which model.

Status: proposed. Nothing in this spec is implemented.

## Principle: integrate, don't duplicate

Phase 4 used the official `BerriAI/litellm` provider for gateway routing instead of a copy in aihub.
Phase 5 follows the same rule. aihub adds code only where no maintained provider covers the need.
Everything else is a guide and a tested example that combines aihub with the other providers.

## Research (2026-12-13)

Most of this area already has maintained Terraform providers:

| Need | Existing provider | Resources and data sources |
|---|---|---|
| Spend limit per key, model allow-list, budgets | [`OpenRouterTeam/openrouter`](https://github.com/OpenRouterTeam/terraform-provider-openrouter) (official, v0.3.x) | `openrouter_api_key` (`limit`, `limit_reset`, `usage*` fields), `openrouter_workspace_budget`, `openrouter_guardrail_policy_budget`, `openrouter_guardrail_policy_model_availability`, `openrouter_workspace_member`, data source `openrouter_credits` |
| Traces and cost export from the gateway | `OpenRouterTeam/openrouter` | `openrouter_observability_destination`: `type` is one of `langfuse`, `otel-collector`, `datadog`, `grafana`, `langsmith`, `newrelic`, `sentry`, `s3`, `webhook`, and others; `broadcast_generation_cost` |
| OpenAI projects, RBAC, spend limits | [`openai/openai`](https://github.com/openai/terraform-provider-openai) (official, v2.x) | `openai_project`, `openai_project_service_account`, `openai_project_user_role`, `openai_project_model_permissions`, `openai_project_spend_limit`, `openai_project_spend_alert`, `openai_project_rate_limit`, `openai_project_api_key_spend_limit` |
| Gateway keys, teams, budgets | [`BerriAI/litellm`](https://github.com/BerriAI/terraform-provider-litellm) (official) | `litellm_key` (`models`, `max_budget`, `budget_duration`, `soft_budget`, `tpm_limit`, `rpm_limit`, `team_id`), `litellm_team`, `litellm_budget` |
| LLM tracing projects and keys | [`langfuse/langfuse`](https://github.com/langfuse/terraform-provider-langfuse) (community, beta) | `langfuse_project`, `langfuse_project_api_key`, `langfuse_evaluator` |
| Self-hosted server metrics | vLLM | The OpenAI-compatible server serves Prometheus metrics on `/metrics`. |
| | Ollama | No metrics endpoint. A pull request that adds `/metrics` behind `OLLAMA_METRICS` is open (ollama/ollama#18508). |

Gaps that no provider covers:

1. aihub creates vLLM servers, but it does not tell the user where their metrics are.
2. No provider shows model prices at plan time, so a configuration cannot estimate the cost of an agent call.
3. No document shows how to combine these providers with aihub agents.

## Scope

### 5.1 `aihub_vllm_deployment`: `metrics_url`

New computed attribute:

| Attribute | Purpose | Value |
|---|---|---|
| `metrics_url` | Prometheus scrape URL of the vLLM server | `base_url` without the trailing `/v1`, plus `/metrics`, for example `http://localhost:8000/metrics` |

Behavior:

- Create sets it. It does not call the server.
- Read sets it from `base_url`. Existing deployments get the value on the next refresh, without a replacement.
- It uses `UseStateForUnknown`, as `base_url` does.

### 5.2 `aihub_models`: optional prices

New optional nested attribute on each model in `aihub_models.models`:

| Attribute | Purpose | Value |
|---|---|---|
| `pricing.prompt` | USD per input token | string, as the endpoint reports it |
| `pricing.completion` | USD per output token | string, as the endpoint reports it |

Behavior:

- Set only when the `GET /models` response has a `pricing` object for that model (OpenRouter has it).
- Null when the endpoint does not report prices, for example OpenAI and Ollama. LiteLLM (1.115.0) and vLLM (0.35.0) do not report them either.
- No extra request.

Use case: estimate the highest cost of one agent call at plan time,
`max_tokens * tonumber(pricing.completion)`, and show it as an output or check it in a `check` block.

### 5.3 Guide and example: budgets and access

`docs/guides/budgets-and-access.md` and `examples/integrations/budgets/`:

- **OpenRouter:** one `openrouter_api_key` per agent of the SMM team, with `limit` and `limit_reset = "daily"`,
  and an `openrouter_guardrail_policy_model_availability` that allows only the team's models.
  Result: a spend limit per agent and cost per agent in the OpenRouter activity page.
- **OpenAI:** `openai_project` with `openai_project_model_permissions`, `openai_project_spend_limit`,
  and an `openai_project_service_account` for the runner.
- **LiteLLM:** `litellm_team` and `litellm_key` with `models`, `max_budget`, and `budget_duration`,
  next to the existing LiteLLM routing example.

### 5.4 Guide and example: observability

`docs/guides/observability.md` and `examples/integrations/observability/`:

- **Self-hosted:** `aihub_vllm_deployment` + Prometheus + Grafana, deployed side by side with the `kreuzwerker/docker` provider.
  Prometheus scrapes `aihub_vllm_deployment.x.metrics_url`. A Kubernetes variant with the `helm` provider is a follow-up.
- **Gateway:** `openrouter_observability_destination` of type `langfuse` or `otel-collector`, with `broadcast_generation_cost = true`.
  Traces and cost of every agent call go to the tool, with no change to the runner.
- **Runner:** a note that request tracing belongs to the application. Terraform does not see requests.

## Out of scope

- Resources for budgets, keys, RBAC, or tracing destinations. The providers above cover them.
- A usage or cost data source in aihub. `openrouter_api_key` already has `usage`, `usage_daily`, `usage_weekly`, and `usage_monthly`,
  and `openrouter_credits` shows the balance. Usage in a plan is a snapshot, not monitoring.
- Running, alerting, or metering at run time. Terraform runs only at plan and apply time.
- Ollama metrics, until Ollama has a metrics endpoint.

## Acceptance criteria

- 5.1: an acceptance test with a fake Docker API checks `metrics_url` after create and after a refresh.
  (The resource does not support import, so there is no import test.)
  A plan after an upgrade from 0.1.0 state shows no changes.
- 5.2: an acceptance test with a fake `/models` response checks that `pricing` is set when the response has prices and null when it does not.
  A test checks that the strings are copied without a change in precision.
- 5.3 and 5.4: each example passes `terraform fmt -check` and `terraform validate`.
  Each guide lists the provider versions that the example was tested with.
- The README roadmap lists Phase 5 with these items.

## Assumptions

- **Prices are strings, not numbers.** OpenRouter returns prices as strings such as `"0.000002"`. A float can change the value. Users convert with `tonumber()` when they need it.
- **`metrics_url` is derived, not probed.** A probe would fail during a long model download. A wrong URL is visible in Prometheus targets.
- **Per-agent keys put secrets in the Terraform state.** `openrouter_api_key.key` is sensitive, but the state holds it. The guide must say that the state needs an encrypted remote backend.
  `team.json` stays free of keys; the runner gets each agent's key from a sensitive output.
- **Langfuse provider is beta and community-maintained.** The guide uses OpenRouter's Langfuse destination first, and the Langfuse provider only for project setup.
- **Provider versions change fast** (OpenRouter v0.3.x, LiteLLM v1.113.x). Examples pin them with `~>`.

## Order of work

1. 5.1 `metrics_url` (small, no new dependency).
2. 5.4 observability example for vLLM, which uses 5.1.
3. 5.2 prices in `aihub_models`.
4. 5.3 budgets and access guide, with per-agent OpenRouter keys for the SMM team.
