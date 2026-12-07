# Development setup

## Build and test

    make build    # writes ./terraform-provider-aihub
    make test     # unit tests
    make testacc  # acceptance tests against an in-process mock server

Acceptance tests need a `terraform` binary on `PATH`.

## Use a local build with `dev_overrides`

1. Install the binary into `$(go env GOPATH)/bin`:

       make install

2. Add this to `~/.terraformrc` (replace the path with the output of
   `go env GOPATH`, plus `/bin`):

   ```hcl
   provider_installation {
     dev_overrides {
       "vuriable/aihub" = "/Users/you/go/bin"
     }
     direct {}
   }
   ```

3. In an example directory, run `terraform plan` directly.
   Do not run `terraform init`: dev overrides skip it.

   ```sh
   cd examples/data-sources/aihub_models/basic
   terraform plan
   ```

Remove the `dev_overrides` block to go back to registry builds.

## Debug with delve

    go build -gcflags="all=-N -l" -o terraform-provider-aihub
    dlv exec ./terraform-provider-aihub -- -debug

The provider prints a `TF_REATTACH_PROVIDERS=...` line. Export it in the
shell where you run `terraform`.

## Before publishing

The Terraform Registry only accepts releases with a GPG-signed
`SHA256SUMS` file. Follow the checklist at the end of `.goreleaser.yml`:
create a GPG key, upload the public key to the registry, store the
private key as a repository secret, and enable the `signs` block.
Then push a `v0.1.0` tag and submit the repository at
https://registry.terraform.io/publish/provider.
