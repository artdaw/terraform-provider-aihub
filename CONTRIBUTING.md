# Contributing to terraform-provider-aihub

Thanks for your interest!

## Ground rules

- One feature or fix per PR; keep diffs reviewable.
- Run `make fmt`, `go vet ./...`, and `go test ./...` before pushing.
  CI enforces all three.
- Every resource or data source ships with: schema docs in `docs/`,
  an example under `examples/`, and acceptance tests behind `TF_ACC`.
- Acceptance tests must use the in-process mock server pattern (see
  `internal/provider/provider_test.go`); never make unauthenticated
  billable API calls from CI.

## Commit style

Conventional commits (`feat:`, `fix:`, `docs:`, `chore:`).

## Reporting bugs

Open an issue with: Terraform version, provider version, the backend
you pointed at, and a sanitized debug log (`TF_LOG=DEBUG terraform plan`).
