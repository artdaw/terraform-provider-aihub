# Development setup

## Build and test

    make build    # writes ./terraform-provider-aihub
    make test     # unit tests
    make testacc  # acceptance tests against fake OpenAI, Ollama and Docker servers

Acceptance tests need a `terraform` binary on `PATH`.

## Use a local build with `dev_overrides`

1. Install the binary into `$(go env GOPATH)/bin`:

       make install

2. Add this to `~/.terraformrc` (replace the path with the output of
   `go env GOPATH`, plus `/bin`):

   ```hcl
   provider_installation {
     dev_overrides {
       "artdaw/aihub" = "/Users/you/go/bin"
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

## Try the resources against real servers

The acceptance tests use fake Ollama and Docker servers. To check the
resources for real:

- `aihub_ollama_model`: start Ollama (`ollama serve`), then run
  `terraform apply` in `examples/resources/aihub_ollama_model/basic`.
- `aihub_vllm_deployment`: needs a Docker Engine, and the NVIDIA Container
  Toolkit for GPUs. Run `terraform apply` in
  `examples/resources/aihub_vllm_deployment/basic`. The first apply pulls
  a large image and the model, so it can take many minutes.
- `aihub_agent`: needs Ollama for the local agent and `$OPENAI_API_KEY` for
  the cloud agent. Run `terraform apply` in
  `examples/resources/aihub_agent/basic`, then read the `specs` output.
- `aihub_fine_tuning_job`: needs `$OPENAI_API_KEY` and **costs money**.
  `examples/resources/aihub_fine_tuning_job/basic` trains on 10 examples
  (the API minimum). Destroy does not delete the fine-tuned model.
- LiteLLM integration: needs a LiteLLM proxy with a database, Ollama, and
  an OpenAI key. See `examples/integrations/litellm`.

Run `terraform destroy` afterwards to remove the models and the container.

## Debug with delve

    go build -gcflags="all=-N -l" -o terraform-provider-aihub
    dlv exec ./terraform-provider-aihub -- -debug

The provider prints a `TF_REATTACH_PROVIDERS=...` line. Export it in the
shell where you run `terraform`.

## Before publishing

Check the release build first. This builds all archives into `dist/`
(git ignores it) and publishes nothing:

    goreleaser check
    goreleaser release --snapshot --clean

The Terraform Registry only accepts releases with a GPG-signed
`SHA256SUMS` file. Follow the checklist at the end of `.goreleaser.yml`:
create a GPG key, upload the public key to the registry, store the
private key as a repository secret, and enable the `signs` block.
Then push a `v0.1.0` tag and submit the repository at
https://registry.terraform.io/publish/provider.
