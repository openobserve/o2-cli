VERSION    ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT     ?= $(shell git rev-parse HEAD 2>/dev/null || echo unknown)
BUILD_DATE ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS    := -s -w -X main.version=$(VERSION) -X main.gitCommit=$(COMMIT) -X main.buildDate=$(BUILD_DATE)
PREFIX     ?= $(shell go env GOPATH)

GOLANGCI_LINT_VERSION ?= v2.16.0

.PHONY: all
all: build

.PHONY: build
build:
	go build -trimpath -ldflags "$(LDFLAGS)" -o bin/o2 ./cmd/o2

# Installs o2 into $(PREFIX)/bin, by default $GOPATH/bin.
.PHONY: install
install: build
	install -d "$(PREFIX)/bin"
	install -m 0755 bin/o2 "$(PREFIX)/bin/o2"

.PHONY: test
test:
	go test ./... -race -timeout 300s

.PHONY: vet
vet:
	go vet ./...

.PHONY: lint
lint:
	golangci-lint run ./...

.PHONY: fmt
fmt:
	gofmt -s -w .

# Writes docs/index.md and docs/commands/ from the command tree and templates/index.md.tmpl.
.PHONY: docs
docs:
	go run ./internal/tools/docgen -docs docs -template templates/index.md.tmpl

# Starts OpenObserve in Docker and runs the CLI against it. See test/e2e/run.sh.
.PHONY: e2e
e2e:
	test/e2e/run.sh

# Runs the CLI against a shared Enterprise or Cloud org (O2_E2E_ENDPOINT, _ORG, _USERNAME, _PASSWORD); creates only prefixed, disabled objects and removes them.
.PHONY: e2e-remote
e2e-remote:
	test/e2e/remote.sh

.PHONY: tidy
tidy:
	go mod tidy

.PHONY: clean
clean:
	rm -rf bin/ dist/
