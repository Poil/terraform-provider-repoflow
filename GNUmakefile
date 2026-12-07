default: fmt lint install generate

build:
	go build -v ./...

install: build
	go install -v ./...

lint:
	golangci-lint run

generate:
	go run github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs@latest generate

fmt:
	gofmt -s -w -e .

test:
	go test -v -race -cover -timeout=10m -parallel=10 ./...

testacc:
	TF_ACC=1 go test -v -cover -timeout 120m ./...

.PHONY: fmt lint test testacc build install generate
