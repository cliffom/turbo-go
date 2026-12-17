LINT_VERSION := 2.15.0
DLV_VERSION := 1.27.2
TOOLS := $(CURDIR)/.cache/tools
LINT := $(TOOLS)/golangci-lint-$(LINT_VERSION)
export GOLANGCI_LINT_CACHE := $(CURDIR)/.cache/lint

.PHONY: build fmt lint check test integration release

build:
	go build -o bin/tgo ./cmd/tgo

$(LINT):
	@mkdir -p "$(TOOLS)"
	@set -e; installed="$$(go env GOPATH)/bin/golangci-lint"; \
	if "$$installed" version 2>/dev/null | grep -Fq 'version $(LINT_VERSION) '; then \
		cp "$$installed" "$@"; \
	else \
		GOBIN="$(TOOLS)" go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v$(LINT_VERSION); \
		mv "$(TOOLS)/golangci-lint" "$@"; \
	fi

fmt: $(LINT)
	"$(LINT)" fmt ./...
	cd graphics && "$(LINT)" fmt ./...

lint: $(LINT)
	go mod tidy -diff
	go mod verify
	go vet ./...
	"$(LINT)" run ./...
	cd graphics && go mod tidy -diff && go mod verify && go vet ./...
	cd graphics && "$(LINT)" run ./...

test:
	go test -race ./...
	cd graphics && go test -race ./...
	cd graphics && CGO_ENABLED=0 go build ./...

check: lint test build

integration:
	@mkdir -p bin
	@if ! bin/dlv version 2>/dev/null | grep -Fqx 'Version: $(DLV_VERSION)'; then \
		GOBIN="$(CURDIR)/bin" go install github.com/go-delve/delve/cmd/dlv@v$(DLV_VERSION); \
	fi
	bin/dlv version
	bash scripts/gopls.sh "$(CURDIR)/bin"
	PATH="$(CURDIR)/bin:$$PATH" go test -race -count=1 ./...
	cd graphics && go test -race -count=1 ./...

release: check integration
	./scripts/package.sh
	./scripts/smoke.sh
