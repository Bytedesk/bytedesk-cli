BINARY := bytedesk
MODULE := github.com/Bytedesk/bytedesk-cli
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
DATE    ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -X $(MODULE)/internal/version.Version=$(VERSION) -X $(MODULE)/internal/version.Commit=$(COMMIT) -X $(MODULE)/internal/version.Date=$(DATE)

.PHONY: build test lint fmt vet quality-gate install clean

build:
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) ./bin/bytedesk

test:
	go test -race ./...

lint:
	golangci-lint run

fmt:
	gofmt -l -w .

vet:
	go vet ./...

quality-gate: fmt vet test

install:
	go install -ldflags "$(LDFLAGS)" ./bin/bytedesk

clean:
	rm -f $(BINARY)
