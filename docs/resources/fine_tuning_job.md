# aihub_fine_tuning_job (Resource)

A supervised fine-tuning job on the OpenAI fine-tuning API
(`/v1/files`, `/v1/fine_tuning/jobs`). It works with any server that
implements these endpoints; Ollama, vLLM, OpenRouter and Groq do not.

The provider uploads the local training data, starts the job, and waits
until it finishes. Use `fine_tuned_model` in other resources, for example
`aihub_agent`.

~> **Cost:** each new job is billed by the API. A change to any argument
except `wait_timeout_seconds`, or to the content of the training or
validation file, starts a **new** job. Review the plan before you apply.

## Example Usage

```hcl
resource "aihub_fine_tuning_job" "tf_answers" {
  model         = "gpt-4o-mini-2024-07-18"
  training_file = "${path.module}/training.jsonl"
  suffix        = "tf-answers"
  n_epochs      = 3
}

resource "aihub_agent" "tf_answers" {
  name  = "tf-answers"
  model = aihub_fine_tuning_job.tf_answers.fine_tuned_model
}
```

## Argument Reference

All arguments except `wait_timeout_seconds` force a new job.

- `model` (String, Required) — Base model that supports fine-tuning.
- `training_file` (String, Required) — Local path of the training JSONL file.
- `validation_file` (String, Optional) — Local path of the validation JSONL file.
- `suffix` (String, Optional) — Text added to the fine-tuned model name.
- `seed` (Number, Optional) — Job seed.
- `n_epochs` (Number, Optional) — Training epochs, 1 or more.
- `batch_size` (Number, Optional) — Batch size, 1 or more.
- `learning_rate_multiplier` (Number, Optional) — More than 0.
- `wait_timeout_seconds` (Number, Optional) — Seconds the apply waits for
  the job. `0` does not wait. Default `10800` (3 hours).

Hyperparameters that are not set use the server default. They are sent
under `method.supervised.hyperparameters`.

## Attribute Reference

- `id` (String) — Job ID.
- `status` (String) — `validating_files`, `queued`, `running`,
  `succeeded`, `failed`, or `cancelled`.
- `fine_tuned_model` (String) — Fine-tuned model ID; empty until the job succeeds.
- `trained_tokens` (Number) — Billable tokens trained.
- `training_file_id`, `validation_file_id` (String) — Uploaded file IDs.
- `content_sha256` (String) — Combined SHA-256 of the training and
  validation file contents.

## Behavior

- **Plan:** the provider reads the local files. A missing file fails the
  plan. Changed content plans a replacement.
- **Job fails or is cancelled during the wait:** the apply fails with the
  job's error message, and Terraform marks the resource tainted. The next
  apply starts a new job.
- **Timeout, API error, or Ctrl-C while waiting:** the apply succeeds with
  a warning, and the job keeps running. This prevents a second paid job.
  `fine_tuned_model` stays empty until a later refresh
  (`terraform apply -refresh-only`) sees the job finish. Resources that
  use `fine_tuned_model` get an empty value until then; `aihub_agent`
  fails its model check in that case.
- **Refresh:** reads `status`, `fine_tuned_model` and `trained_tokens`.
  A job that no longer exists is removed from state.
- **Destroy:** cancels the job if it is still running, then deletes the
  uploaded files. The fine-tuned model is **not** deleted; it stays on
  your account. Delete it yourself if you no longer need it.
- Import is not supported.
