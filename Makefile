GO ?= go
BIN := bin/osinfo-domain

.PHONY: all build test test-integration vet fmt fmt-check clean integration-hint

all: build

build:
	$(GO) build -o $(BIN) ./cmd/osinfo-domain

test:
	$(GO) test ./...

test-short:
	$(GO) test -short ./...

# Integration tests need a real osinfo database:
#   make test-integration OSINFO_DB_DIR=/usr/share/osinfo
#   make test-integration OSINFO_DB_DIR=$HOME/src/osinfo-db
test-integration:
	@test -n "$(OSINFO_DB_DIR)" || { echo "OSINFO_DB_DIR is required, e.g. make test-integration OSINFO_DB_DIR=/usr/share/osinfo" >&2; exit 1; }
	$(GO) test -count=1 -run 'RealDatabase' -v ./...

vet:
	$(GO) vet ./...

fmt:
	gofmt -w .

fmt-check:
	@test -z "$$(gofmt -l .)" || { echo "run 'make fmt':" >&2; gofmt -l .; exit 1; }

clean:
	rm -rf bin

integration-hint:
	@echo "Unit tests:        make test"
	@echo "Integration tests: make test-integration OSINFO_DB_DIR=/path/to/osinfo-db"
