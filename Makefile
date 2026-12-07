BINARY := wherewasai
PREFIX ?= $(HOME)/bin

.PHONY: build install test lint fmt clean

build:
	go build -o $(BINARY) .

install:
	go build -o $(PREFIX)/$(BINARY) .

test:
	go test ./...

lint:
	go vet ./...
	@test -z "$$(gofmt -l .)" || (gofmt -l .; echo "run 'make fmt'"; exit 1)

fmt:
	gofmt -w .

clean:
	rm -f $(BINARY)
