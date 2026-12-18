# Kpivia developer tasks. Run `make help` for a list.

SHELL := /usr/bin/env bash
.SHELLFLAGS := -eu -o pipefail -c
.DEFAULT_GOAL := help

GO        ?= go
# cgo links the embedded DuckDB engine; CGO_ENABLED=0 builds without it.
CGO_ENABLED ?= 1
PNPM      ?= pnpm
GOTOOL    := $(GO) tool -modfile=tools/go.mod
BIN       := bin/kpivia
# Go build tags. embedui embeds the web UI; add community (or use
# `make build-community`) to leave ee/ out and get a pure AGPL-3.0-only binary.
GO_TAGS   ?= embedui
WEB       := web
# OpenAPI linter, pinned by digest (Renovate updates it; see renovate.json).
REDOCLY_IMAGE ?= redocly/cli:2.93.0@sha256:2c27fb71165caf9d6d5ccbe85e04b25369da51adc44f41759f9e11259e8f6667

VERSION    ?= $(shell git describe --tags --match 'v*' --dirty 2>/dev/null || echo dev)
COMMIT     ?= $(shell git rev-parse HEAD 2>/dev/null)
BUILD_TIME ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
IMAGE      ?= kpivia:dev
COMPOSE    := docker compose --project-directory deploy/compose -f deploy/compose/docker-compose.yml
BUILDINFO  := github.com/AxelBroberg/kpivia/internal/platform/buildinfo
LDFLAGS    := -s -w -X $(BUILDINFO).version=$(VERSION) -X $(BUILDINFO).commit=$(COMMIT) -X $(BUILDINFO).buildTime=$(BUILD_TIME)

# Development defaults; override in the environment as needed.
export KPIVIA_LOG_FORMAT ?= text
export KPIVIA_LOG_LEVEL  ?= debug

.PHONY: help
help: ## Show this help
	@awk 'BEGIN {FS = ":.*##"} /^[a-zA-Z_-]+:.*##/ {printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)

.PHONY: deps
deps: ## Install JavaScript dependencies and download Go modules
	$(PNPM) -C $(WEB) install --frozen-lockfile
	$(GO) mod download
	$(GO) mod download -modfile=tools/go.mod

# `make dev` expects a local PostgreSQL without TLS; override as needed.
dev: export KPIVIA_DATABASE_URL ?= postgres://kpivia:kpivia@localhost:5432/kpivia?sslmode=disable
dev: export KPIVIA_DATABASE_AUTO_MIGRATE ?= true
# Plain-HTTP development: session cookies without Secure, links to Vite.
dev: export KPIVIA_AUTH_COOKIE_SECURE ?= false
dev: export KPIVIA_PUBLIC_URL ?= http://localhost:5173
# Publicly known development key: never use it for real data.
dev: export KPIVIA_ENCRYPTION_KEYS ?= dev-insecure:a3BpdmlhLWRldmVsb3BtZW50LWtleS1ub3QtcHJvZCE=

.PHONY: dev
dev: ## Run the Go server (live reload) and the Vite dev server together
	@test -d $(WEB)/node_modules || $(PNPM) -C $(WEB) install --frozen-lockfile
	@echo "UI: http://localhost:5173 (proxies /api, /healthz, /readyz)  API: http://127.0.0.1:8080"
	@air="$$($(GOTOOL) -n air)"; \
	  trap 'kill $$(jobs -p) 2>/dev/null; wait' EXIT INT TERM; \
	  "$$air" & \
	  $(PNPM) -C $(WEB) exec vite & \
	  wait -n

.PHONY: build
build: build-web build-go ## Build the web UI, then a server binary embedding it (bin/kpivia)

.PHONY: build-community
build-community: build-web ## Build the Community edition: no ee/ code, pure AGPL-3.0-only (bin/kpivia)
	$(MAKE) build-go GO_TAGS='embedui community'

.PHONY: build-web
build-web:
	$(PNPM) -C $(WEB) build

.PHONY: build-go
build-go:
	CGO_ENABLED=$(CGO_ENABLED) $(GO) build -trimpath -tags '$(GO_TAGS)' -ldflags '$(LDFLAGS)' -o $(BIN) ./cmd/kpivia

.PHONY: generate
generate: ## Regenerate code (OpenAPI server and client, sqlc queries)
	$(GO) generate ./...
	$(PNPM) -C $(WEB) gen:api

.PHONY: test
test: test-go test-web ## Run all tests

.PHONY: test-go
test-go:
	$(GO) test -race ./...

.PHONY: test-integration
test-integration: ## Run Go tests including integration tests against PostgreSQL in Docker
	KPIVIA_INTEGRATION=1 $(GO) test -race -count=1 ./...

.PHONY: fuzz
fuzz: ## Run every Go fuzz target briefly (FUZZTIME=20s)
	scripts/fuzz.sh $${FUZZTIME:-20s}

.PHONY: test-web
test-web:
	$(PNPM) -C $(WEB) test

.PHONY: lint
lint: lint-go lint-web ## Run all linters and type checks

.PHONY: lint-go
lint-go:
	$(GO) vet ./...
	$(GOTOOL) golangci-lint run ./...

.PHONY: lint-web
lint-web:
	$(PNPM) -C $(WEB) typecheck
	$(PNPM) -C $(WEB) lint
	$(PNPM) -C $(WEB) format:check

.PHONY: lint-api
lint-api: ## Lint api/openapi.yaml with Redocly CLI (runs in Docker; config in redocly.yaml)
	docker run --rm --network none -e REDOCLY_TELEMETRY=off -e REDOCLY_SUPPRESS_UPDATE_NOTICE=true \
	  -v "$(CURDIR):/spec:ro" -w /spec $(REDOCLY_IMAGE) lint $(REDOCLY_FLAGS) api/openapi.yaml

.PHONY: fmt
fmt: ## Format Go and web sources
	$(GOTOOL) golangci-lint fmt ./...
	$(PNPM) -C $(WEB) format

.PHONY: docker
docker: ## Build the container image (IMAGE, default kpivia:dev)
	docker build -t $(IMAGE) \
	  --build-arg VERSION=$(VERSION) --build-arg REVISION=$(COMMIT) --build-arg CREATED=$(BUILD_TIME) .

.PHONY: docker-community
docker-community: ## Build the Community (pure AGPL) container image
	docker build -t $(IMAGE) --build-arg BUILD_TAGS=community \
	  --build-arg VERSION=$(VERSION) --build-arg REVISION=$(COMMIT) --build-arg CREATED=$(BUILD_TIME) .

.PHONY: compose-up
compose-up: docker ## Build the image and start Kpivia + PostgreSQL with docker compose
	@test -f deploy/compose/.env || { \
	  sed "s/^POSTGRES_PASSWORD=$$/POSTGRES_PASSWORD=$$(openssl rand -hex 32)/" deploy/compose/.env.example > deploy/compose/.env; \
	  echo "Created deploy/compose/.env with a random POSTGRES_PASSWORD"; }
	@test -f deploy/compose/secrets/encryption-keys || { \
	  mkdir -p -m 700 deploy/compose/secrets; \
	  docker run --rm $(IMAGE) keys generate > deploy/compose/secrets/encryption-keys.tmp; \
	  chmod 644 deploy/compose/secrets/encryption-keys.tmp; \
	  mv deploy/compose/secrets/encryption-keys.tmp deploy/compose/secrets/encryption-keys; \
	  echo "Created deploy/compose/secrets/encryption-keys: back it up, stored secrets cannot be decrypted without it"; }
	KPIVIA_IMAGE=$(IMAGE) $(COMPOSE) up -d --wait
	@echo "Kpivia: http://127.0.0.1:$${KPIVIA_PORT:-8080}  (stop with: $(COMPOSE) down)"

.PHONY: clean
clean: ## Remove build output
	rm -rf bin tmp $(WEB)/dist
