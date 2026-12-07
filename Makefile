BINARY := terraform-provider-aihub

.PHONY: build install fmt vet test testacc

build:
	go build -o $(BINARY)

install:
	go install

fmt:
	gofmt -s -w .

vet:
	go vet ./...

test:
	go test ./... -count=1

# Acceptance tests use an in-process mock server: no network, no cost.
testacc:
	TF_ACC=1 go test ./... -run TestAcc -count=1 -v
