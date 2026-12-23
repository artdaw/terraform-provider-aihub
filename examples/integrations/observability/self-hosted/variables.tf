variable "model" {
  description = "Hugging Face model that vLLM serves."
  type        = string
  default     = "Qwen/Qwen2.5-0.5B-Instruct"
}

variable "vllm_image" {
  description = "vLLM image. Use a CPU build together with gpu_count = 0."
  type        = string
  default     = "vllm/vllm-openai:latest"
}

variable "gpu_count" {
  description = "NVIDIA GPUs for vLLM: -1 for all, 0 for none."
  type        = number
  default     = -1
}

variable "grafana_admin_password" {
  description = "Password of the Grafana admin user. It is stored in the Terraform state."
  type        = string
  sensitive   = true
}

variable "prometheus_image" {
  type    = string
  default = "prom/prometheus:v3.17.0"
}

variable "grafana_image" {
  type    = string
  default = "grafana/grafana:13.4.1"
}
