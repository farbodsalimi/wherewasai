BINARY := wherewasai
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X main.version=$(VERSION)

.PHONY: build
build: # Build the binary
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) .

.PHONY: install
install: # Install the binary
	go install -ldflags "$(LDFLAGS)" .

.PHONY: test
test: # Run tests
	go test -race ./...

.PHONY: golines
golines: # Format code with golines
	golines --max-len=120 . -w

.PHONY: lint
lint: # Run linters
	go vet ./...
	@test -z "$$(gofmt -l .)" || (gofmt -l .; echo "run 'make fmt'"; exit 1)

.PHONY: fmt
fmt: # Format code with gofmt
	gofmt -w .

.PHONY: clean
clean: # Remove the binary
	rm -f $(BINARY)

.PHONY: help
help: # Show this help message
	@awk -F ':.*# ' '/^[a-zA-Z_-]+:.*# / {printf "  %-10s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

