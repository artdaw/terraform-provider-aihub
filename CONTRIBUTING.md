# Contributing to terraform-provider-aihub

Thanks for your interest!

## Ground rules

- One feature or fix per PR; keep diffs reviewable.
- Run `make fmt`, `go vet ./...`, and `go test ./...` before pushing.
  CI enforces all three.
- Every resource or data source ships with: schema docs in `docs/`,
  an example under `examples/`, and acceptance tests behind `TF_ACC`.
- Acceptance tests must use in-process fake servers (see
  `internal/provider/*_test.go`: fake OpenAI, Ollama and Docker APIs);
  never call real or billable APIs from CI.
- A new resource starts with a spec in `docs/specs/`.

## Commit style

Conventional commits (`feat:`, `fix:`, `docs:`, `chore:`).

## Reporting bugs

Open an issue with: Terraform version, provider version, the backend
you pointed at, and a sanitized debug log (`TF_LOG=DEBUG terraform plan`).
