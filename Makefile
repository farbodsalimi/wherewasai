BINARY := wherewasai
PREFIX ?= $(HOME)/bin

.PHONY: build install test lint fmt clean

build:
	go build -o $(BINARY) ./cmd/wherewasai

install:
	go build -o $(PREFIX)/$(BINARY) ./cmd/wherewasai

test:
	go test ./...

lint:
	go vet ./...
	@test -z "$$(gofmt -l .)" || (gofmt -l .; echo "run 'make fmt'"; exit 1)

fmt:
	gofmt -w .

clean:
	rm -f $(BINARY)
