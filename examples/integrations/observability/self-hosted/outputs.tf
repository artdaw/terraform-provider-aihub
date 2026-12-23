output "base_url" {
  description = "OpenAI-compatible API of the vLLM server."
  value       = aihub_vllm_deployment.qwen.base_url
}

output "metrics_url" {
  description = "vLLM metrics, as seen from the Docker host."
  value       = aihub_vllm_deployment.qwen.metrics_url
}

output "prometheus_targets_url" {
  description = "The vllm target must be UP here."
  value       = "http://localhost:9090/targets"
}

output "grafana_url" {
  description = "vLLM dashboard. Log in as admin."
  value       = "http://localhost:3000/d/aihub-vllm"
}
