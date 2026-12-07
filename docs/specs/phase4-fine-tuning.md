# Spec: Phase 4a — `aihub_fine_tuning_job`

## Goal

Run a supervised fine-tuning job through the OpenAI fine-tuning API
(`/v1/files`, `/v1/fine_tuning/jobs`) and expose the resulting model ID,
so other resources (for example `aihub_agent`) can use it.

It works with any server that implements these OpenAI endpoints. Ollama,
vLLM, OpenRouter and Groq do not implement them.

## `aihub_fine_tuning_job`

Arguments (all force a new job when they change; a job cannot change):

| Argument | Purpose | Valid values | Default |
|---|---|---|---|
| `model` | base model | model ID that supports fine-tuning | — (required) |
| `training_file` | local JSONL file to upload | readable file path | — (required) |
| `validation_file` | local JSONL file to upload | readable file path | none |
| `suffix` | text in the fine-tuned model name | string | none |
| `seed` | job seed | integer | none (server picks) |
| `n_epochs` | supervised hyperparameter | ≥ 1 | server default |
| `batch_size` | supervised hyperparameter | ≥ 1 | server default |
| `learning_rate_multiplier` | supervised hyperparameter | > 0 | server default |
| `wait_timeout_seconds` | how long the apply waits for the job | ≥ 0; `0` = do not wait | `10800` (3 h) |

`wait_timeout_seconds` does not force a new job.

Computed: `id` (job ID), `status`, `fine_tuned_model`, `trained_tokens`,
`training_file_id`, `validation_file_id`, `content_sha256`.

## Behavior

- Plan: the provider reads the local files and computes `content_sha256`
  (SHA-256 over the SHA-256 of each file, so data moved between the two
  files counts as a change). A change of file content forces a new job.
  A missing file fails the plan, on the attribute of that file.
- Create: upload the files (`purpose = fine-tune`), create the job with the
  hyperparameters under `method.supervised`, and save the state.
- Wait: poll the job until it reaches a terminal status.
  - `succeeded`: the apply succeeds; `fine_tuned_model` is set.
  - `failed` or `cancelled`: the apply fails with the job error message.
    Terraform marks the resource tainted, so the next apply starts a new job.
  - Timeout: the apply **succeeds with a warning**, and the job keeps
    running. `fine_tuned_model` is empty until a later refresh sees the
    job finish. This prevents a second paid job after a slow first one.
- Read: refresh `status`, `fine_tuned_model`, and `trained_tokens`. A job
  that no longer exists is removed from state.
- Delete: cancel the job if it is still running (`validating_files`,
  `queued`, `running`), then delete the uploaded files. The fine-tuned model
  is **never** deleted (user decision); it stays usable on the account.
- The upload streams the file with an exact `Content-Length` (no chunked
  encoding) and has no client timeout (files can be large).
- Once the job exists, an error or Ctrl-C during the wait is a **warning**,
  like a timeout: a failed apply would taint the resource, and the next
  apply would start a second paid job.

## Acceptance criteria

1. Create uploads the file content, sends model and hyperparameters, waits,
   and stores `fine_tuned_model`, `status = succeeded`, `trained_tokens`.
2. Destroy after success deletes the uploaded files, does not cancel the
   finished job, and does not delete the model.
3. A failed job fails the apply with the job's error message.
4. With `wait_timeout_seconds = 0`, the apply returns at once; destroy
   cancels the running job.
5. A job still running at the timeout gives a warning, not an error; the
   resource is in state with a non-terminal status. The same holds for an
   API error during the wait, and the next plan is empty.
6. Changing the training file content plans a replacement.
7. A missing training or validation file fails the plan, on that file's
   attribute.
8. Earlier phases' tests still pass.

## Assumptions

- Only supervised fine-tuning (the common case). DPO and reinforcement
  methods are not exposed in this phase.
- Timeouts are an argument, not a Terraform `timeouts` block, to match
  `aihub_vllm_deployment.ready_timeout_seconds`.
- Uploaded files are deleted on destroy: the provider created them, and
  they can contain private training data. The model is kept.
- A job that fails or is cancelled outside Terraform stays in state with
  that status; the provider does not start a new job by itself.
