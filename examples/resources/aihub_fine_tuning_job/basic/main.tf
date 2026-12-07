terraform {
  required_providers {
    aihub = {
      source = "registry.terraform.io/artdaw/aihub"
    }
  }
}

# OpenAI fine-tuning API. The key comes from $OPENAI_API_KEY.
# WARNING: applying this starts a paid fine-tuning job.
provider "aihub" {
  base_url = "https://api.openai.com/v1"
}

resource "aihub_fine_tuning_job" "tf_answers" {
  model         = "gpt-4o-mini-2024-07-18"
  training_file = "${path.module}/training.jsonl" # 10 examples: the API minimum
  suffix        = "tf-answers"
  n_epochs      = 3
}

# Use the fine-tuned model in an agent. The agent waits for the job,
# because it references fine_tuned_model.
resource "aihub_agent" "tf_answers" {
  name          = "tf-answers"
  model         = aihub_fine_tuning_job.tf_answers.fine_tuned_model
  system_prompt = "You answer Terraform questions in one sentence."
}

output "fine_tuned_model" {
  value = aihub_fine_tuning_job.tf_answers.fine_tuned_model
}
