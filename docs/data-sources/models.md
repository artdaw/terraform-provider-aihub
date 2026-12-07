# aihub_models (Data Source)

Lists the models that the endpoint serves (`GET <base_url>/models`),
sorted by `id`.

## Example Usage

```hcl
data "aihub_models" "local" {}

output "available" {
  value = [for m in data.aihub_models.local.models : m.id]
}
```

## Attribute Reference

- `id` (String) — The endpoint base URL.
- `models` (List of Object) — The models:
  - `id` (String) — Model identifier.
  - `owned_by` (String) — Owner; empty if the endpoint does not report one.
  - `created` (Number) — Unix creation time; `0` if the endpoint does not report one.
