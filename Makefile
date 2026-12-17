LINT_VERSION := 2.15.0
DLV_VERSION := 1.27.2
TOOLS := $(CURDIR)/.cache/tools
LINT := $(TOOLS)/golangci-lint-$(LINT_VERSION)
# An enclosing workspace may include only the IDE module.
GRAPHICS := cd graphics && export GOWORK=off
STARTER := cd graphics/starter && export GOWORK=off
export GOLANGCI_LINT_CACHE := $(CURDIR)/.cache/lint

.PHONY: build graphics-bundle fmt lint check test integration release

build: graphics-bundle
	go build -o bin/tgo ./cmd/tgo

graphics-bundle:
	python3 scripts/graphics.py bin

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
	$(GRAPHICS) && "$(LINT)" fmt ./...
	$(STARTER) && "$(LINT)" fmt ./...

lint: $(LINT)
	go mod tidy -diff
	go mod verify
	go vet ./...
	"$(LINT)" run ./...
	$(GRAPHICS) && go mod tidy -diff && go mod verify && go vet ./...
	$(GRAPHICS) && "$(LINT)" run ./...
	$(STARTER) && go mod tidy -diff && go mod verify && go vet ./... && "$(LINT)" run ./...

test: graphics-bundle
	python3 -B -m unittest discover -s scripts
	TGO_TEST_GRAPHICS_DIR="$(CURDIR)/bin" go test -race ./...
	$(GRAPHICS) && go test -race ./...
	$(GRAPHICS) && CGO_ENABLED=0 go build ./...
	$(STARTER) && CGO_ENABLED=0 go build -o /dev/null .

check: lint test build

integration: graphics-bundle
	@mkdir -p bin
	@if ! bin/dlv version 2>/dev/null | grep -Fqx 'Version: $(DLV_VERSION)'; then \
		GOBIN="$(CURDIR)/bin" go install github.com/go-delve/delve/cmd/dlv@v$(DLV_VERSION); \
	fi
	bin/dlv version
	bash scripts/gopls.sh "$(CURDIR)/bin"
	TGO_TEST_GRAPHICS_DIR="$(CURDIR)/bin" PATH="$(CURDIR)/bin:$$PATH" go test -race -count=1 ./...
	$(GRAPHICS) && go test -race -count=1 ./...

release: check integration
	./scripts/package.sh
	./scripts/smoke.sh
