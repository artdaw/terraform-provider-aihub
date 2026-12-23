# Examples

> [!TIP]
> **Start with the agent team: [`teams/smm`](teams/smm).**
> Five agents on five vendors' models through one OpenRouter key write posts for X and LinkedIn.
> [How it works](#how-the-smm-team-example-works) is explained below, step by step.

| Folder | What it shows |
| --- | --- |
| ⭐ **[`teams/smm`](teams/smm)** | **A team of five agents that writes posts for X and LinkedIn** |
| [`data-sources/aihub_models/basic`](data-sources/aihub_models/basic) | List the models of a local Ollama server |
| [`data-sources/aihub_models/multi-endpoint`](data-sources/aihub_models/multi-endpoint) | List models from two endpoints with provider aliases |
| [`resources/aihub_ollama_model/basic`](resources/aihub_ollama_model/basic) | Pull a model and create a custom model on Ollama |
| [`resources/aihub_vllm_deployment/basic`](resources/aihub_vllm_deployment/basic) | Run a vLLM server in Docker |
| [`resources/aihub_fine_tuning_job/basic`](resources/aihub_fine_tuning_job/basic) | Start an OpenAI fine-tuning job (paid) |
| [`resources/aihub_agent/basic`](resources/aihub_agent/basic) | One agent definition on two backends |
| [`integrations/litellm`](integrations/litellm) | Route models through a LiteLLM gateway |
| [`integrations/observability/self-hosted`](integrations/observability/self-hosted) | vLLM metrics in Prometheus and Grafana |
| [`integrations/observability/openrouter`](integrations/observability/openrouter) | Traces and cost of OpenRouter calls in Langfuse |
| [`integrations/budgets/openrouter`](integrations/budgets/openrouter) | One key and daily spend limit per agent of the SMM team |
| [`integrations/budgets/openai`](integrations/budgets/openai) | An OpenAI project with a model allow-list and a spend limit |
| [`integrations/budgets/litellm`](integrations/budgets/litellm) | A LiteLLM team budget and a key budget |

The rest of this file explains in detail how the team example works.

---

# How the SMM team example works

## The idea

The example splits the work into two parts:

| Part | Tool | Job |
| --- | --- | --- |
| Definition | Terraform + aihub | Which agents exist, their models, prompts, and tools. Checks that every model exists. |
| Run | `team.py` | Sends requests to the models and passes work between the agents. |

aihub does not run agents. An `aihub_agent` is a checked, versioned definition.
Its output, `spec_json`, is a ready chat-completions request body.
Any program that can send HTTP requests can run it.

This split gives you:
- Code review for prompts and models. A prompt change is a line in `terraform plan`.
- A model check before a run. `terraform apply` fails if a model ID does not exist on the endpoint.
- One source for the team. The runner reads a JSON file and contains no prompts or model names.

## Files

```text
teams/smm/
├── terraform.tf                # Terraform and provider version constraints
├── providers.tf                # the aihub provider, pointed at OpenRouter
├── variables.tf                # API key, brand, custom prompts
├── locals.tf                   # the members map and the rendered prompts
├── main.tf                     # the agents
├── outputs.tf                  # the team output for the runner
├── prompts/
│   ├── lead.md.tftpl           # system prompt templates, one per role
│   ├── researcher.md.tftpl
│   ├── x_writer.md.tftpl
│   ├── linkedin_writer.md.tftpl
│   └── editor.md.tftpl
├── team.py                     # the runner (Python standard library only)
└── README.md                   # quick start
```

## The team

| Role | Model (OpenRouter ID) | Responsibility | Output |
| --- | --- | --- | --- |
| `lead` | `anthropic/claude-sonnet-5.5` | Plans, gives tasks, sends drafts back for fixes, writes the final answer. Writes no posts. | Angle, X post or thread, LinkedIn post, notes |
| `researcher` | `google/gemini-3.8-flash` | Turns a topic into a brief. Marks every fact `[given]`, `[general]`, or `[check]`. | Audience pains, facts, 3 angles, risks |
| `x_writer` | `x-ai/grok-4.7` | Writes for X: 280 characters per post, hook first, 3-6 posts in a thread. | A single post and a thread, with character counts |
| `linkedin_writer` | `openai/gpt-5.6-luna` | Writes for LinkedIn: 120-250 words, hook in the first two lines. | One post and its word count |
| `editor` | `deepseek/deepseek-v4.1-flash` | Checks one draft against a 6-point checklist. | `PASS`, or `CHANGES` with a corrected draft |

Each role uses a model from a different vendor. You can change any model in one line.
All requests go through OpenRouter, so one API key covers all five vendors.

## Part 1: Terraform builds the team

### Step 1. The members map

`local.members` in `locals.tf` is the single list of the team.
Each entry has a model, a temperature, a `max_tokens` limit, and a one-line job:

```hcl
editor = {
  model       = "deepseek/deepseek-v4.1-flash"
  temperature = 0.1   # low: checks must be repeatable
  max_tokens  = 6000  # high: reasoning tokens count against this limit
  job         = "Checks drafts against platform rules and the brand rules. ..."
}
```

The temperature follows the job: 0.1-0.2 for checks and research, 0.7-0.9 for creative text.

### Step 2. The system prompts

Each role has a template in `prompts/<role>.md.tftpl`. Terraform renders it with `templatefile()`:

```text
prompts/x_writer.md.tftpl  +  var.brand  +  var.custom_prompts["x_writer"]
                     │            │                     │
                     └────────────┴──── join ───────────┘
                                         │
                              local.prompts["x_writer"]
```

- `var.brand` fills the shared facts: brand name, product, audience, voice, banned words, and the call to action.
  The same values go into every prompt, so the writers and the editor use the same rules.
- `var.custom_prompts` adds a "Campaign-specific instructions" section to the end of one role's prompt.
  Use it for a single campaign. The templates stay unchanged.
- The lead's template loops over `local.members`. A new member appears in the lead's team list automatically.

Every prompt has the same parts: the role and the brand, the job, the platform rules, the brand rules, and a fixed output format.
The fixed output format matters: the lead reads the members' answers, and the editor starts with `PASS` or `CHANGES`.

### Step 3. The agents

```hcl
resource "aihub_agent" "member" {
  for_each      = local.members      # one agent per member
  name          = "smm-${each.key}"
  model         = each.value.model
  system_prompt = local.prompts[each.key]
  ...
}
```

The lead is a separate resource. It gets one tool per member, generated from the same map:

```hcl
tools = [for k, m in local.members : {
  name        = "ask_${k}"                       # ask_researcher, ask_x_writer, ...
  description = "Give a task to the ${k}. ${m.job}"
  parameters  = jsonencode({ ... task (required), context (optional) ... })
}]
```

The tool description contains the member's job, so the model knows which member to call.

### Step 4. What `terraform apply` does

1. Terraform renders the five prompts and plans five `aihub_agent` resources.
2. At apply time, aihub calls `GET https://openrouter.ai/api/v1/models` and checks each model ID.
   A wrong ID stops the apply with an error. No model is called, so this step is free.
3. aihub stores each agent in the Terraform state with `spec_json`: the request body for that agent.
4. A later change to a prompt or a temperature is an in-place update. No other agent changes.

### Step 5. The `team` output

The output joins all agents into one JSON document:

```json
{
  "lead": {
    "base_url": "https://openrouter.ai/api/v1",
    "spec": {
      "model": "anthropic/claude-sonnet-5.5",
      "messages": [{ "role": "system", "content": "You are the SMM lead for Acme Cloud, ..." }],
      "tools": [{ "type": "function", "function": { "name": "ask_researcher", ... } }, ...],
      "temperature": 0.3,
      "max_tokens": 3000
    }
  },
  "members": {
    "researcher": { "base_url": "...", "spec": { "model": "google/gemini-3.8-flash", ... } },
    "x_writer": { ... }, "linkedin_writer": { ... }, "editor": { ... }
  }
}
```

`terraform output -raw team > team.json` writes it to a file. The file contains no API key.

## Part 2: `team.py` runs the team

### The loop

```mermaid
sequenceDiagram
    participant U as You
    participant R as team.py
    participant L as lead
    participant M as member
    U->>R: request ("Announce PITR ...")
    loop at most 12 rounds
        R->>L: lead spec + full history
        alt lead returns tool calls
            L-->>R: ask_researcher(task, context)
            R->>M: member spec + task + context
            M-->>R: answer
            R->>R: add answer to history as a "tool" message
        else lead returns text
            L-->>R: final answer
            R-->>U: print final answer
        end
    end
```

1. The runner starts the history with your request as a user message.
2. It sends the lead's `spec` plus the history to `<base_url>/chat/completions`.
3. If the answer has `tool_calls`, the runner handles each call:
   - `ask_<name>` selects the member `<name>` from `team.json`.
   - The member gets a new request: its own `spec` plus one user message, made of `task` and `context`.
   - The member's answer goes back into the lead's history as a `tool` message with the same `tool_call_id`.
4. The runner sends the history to the lead again. The lead sees all answers and decides the next step.
5. When the lead answers with text and no tool calls, the runner prints the text and stops.

A lead can request more than one tool call in one turn, for example both writers at the same time.
The runner handles them one after the other.

### Who remembers what

- **The lead** keeps the full history of the run: your request, its tool calls, and all answers.
- **A member** remembers nothing. Each call starts with only its system prompt and the message from the lead.
  That is why the lead's prompt says: "Each member sees only the task and the context that you send."
  The lead must copy the brief and the drafts into `context`.

This design keeps members cheap and independent. The lead is the only expensive, long conversation.

### A typical run

This is the trace of a real run (stderr of `team.py`, shortened: the editor was called 2 more times for the LinkedIn post):

```text
[lead -> researcher] Research brief for announcing point-in-time restore (PITR) ...
[lead -> x_writer] Write an X announcement for point-in-time restore (PITR) ...
[lead -> linkedin_writer] Write one LinkedIn post announcing point-in-time restore ...
[lead -> editor] Check this X thread against X platform rules ...
[lead -> editor] Check this LinkedIn post against LinkedIn platform rules ...
```

The lead followed its process: research, then both writers, then one editor check per draft.
The final answer had the sections from the lead's output format: Angle, X, LinkedIn, and Notes.
The notes listed the facts that a human must check before publishing.

### Error handling

| Problem | What the runner does |
| --- | --- |
| The lead calls a member that does not exist | Returns `ERROR: no team member '<name>'` to the lead. The lead can correct itself. |
| The tool arguments are not valid JSON, or `task` is missing | Returns an error text to the lead. |
| A member returns no text | Returns `ERROR: <name> returned no text (finish_reason=...)` to the lead. |
| The endpoint returns an HTTP error | Prints the status and the response body, then stops. |
| The lead does not finish | Stops after 12 rounds (`MAX_ROUNDS`). |

Errors go back to the lead as tool results. The run continues, and the lead decides what to do:
retry with a shorter task, skip the step, or report the problem in its notes.

### Reasoning models and `max_tokens`

Some models (here Gemini and DeepSeek) think before they answer.
Their reasoning tokens count against `max_tokens`.
If the limit is too low, the model uses all tokens for reasoning and returns no text (`finish_reason=length`).

In the first test run, `max_tokens` was 1500. The editor and the researcher returned empty answers.
That is why the members now have limits of 3000-6000, and why the runner reports an empty answer instead of sending `null` to the lead.

## Security

- Terraform reads the key from `TF_VAR_openrouter_api_key`. `team.py` reads it from `OPENROUTER_API_KEY`.
- With `OPENROUTER_AGENT_KEYS`, each agent uses its own key and spend limit.
  See [`integrations/budgets/openrouter`](integrations/budgets/openrouter).
- The key is not in any file: not in the `.tf` files, not in the state, and not in `team.json`.
  Terraform does not save provider settings in the state.
- `team.py` adds the `Authorization` header only when the host is `openrouter.ai`.
  If you point an agent at another endpoint, the key does not go there.
- The team only writes drafts. It does not publish to X or LinkedIn.

## Cost

Our test: 3 full runs and 1 single editor call cost $0.56 in total, so about $0.15-0.20 per run.

Most of the cost is the lead. On each round, the runner sends the full history again,
so the brief and the drafts are billed many times at the lead's price ($2 / $10 per million input / output tokens).
The members cost much less.

To make a run cheaper:
1. Use a cheaper lead, for example `anthropic/claude-haiku-5.5`. Planning and tool calls can become weaker.
2. Use an editor that does not reason. This stops empty answers and extra lead rounds.
3. Set a lower `MAX_ROUNDS` in `team.py` to limit the worst case.

## Change the team

**Change a model:** edit `model` in `local.members` or `local.lead`, then run `terraform apply`.

**Change the brand:** set `var.brand` in a `*.tfvars` file. All five prompts change.

**Add a member**, for example a `designer` that writes image briefs:
1. Add an entry to `local.members` with a model, temperature, `max_tokens`, and job.
2. Add `prompts/designer.md.tftpl`.
3. Add `"designer"` to the list in the `custom_prompts` validation.
4. Optional: add a step for the new member to the process in `prompts/lead.md.tftpl`.
5. Run `terraform apply` and write `team.json` again. The lead gets `ask_designer` automatically.
   `team.py` needs no change.

## Limits

- The team runs one request at a time. It has no queue, schedule, or memory between runs.
- The runner handles tool calls one after the other, not in parallel.
- The output is a draft. A human must check the facts marked `[check]` and the notes before publishing.
