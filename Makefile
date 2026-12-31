# Prevent stale shell GOROOT overrides from causing compiler version mismatches.
unexport GOROOT
GOPATH := $(shell go env GOPATH 2>/dev/null)
export PATH := $(HOME)/go/bin:$(GOPATH)/bin:/opt/homebrew/bin:$(PATH)

VERSION := $(shell git describe --tags --always 2>/dev/null || echo "v0.1.0")

.PHONY: init api config wire tidy vet lint build test isy-build isy-install isy-antigravity pb-ts web-check run-isy run-admin dev-isy dev-admin all help

init:
	go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
	go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
	go install github.com/go-kratos/kratos/cmd/protoc-gen-go-http/v2@latest
	go install github.com/go-kratos/kratos/cmd/protoc-gen-go-errors/v2@latest
	go install github.com/envoyproxy/protoc-gen-validate@latest
	go install github.com/google/gnostic/cmd/protoc-gen-openapi@latest
	go install github.com/google/wire/cmd/wire@latest
	go install github.com/air-verse/air@latest

api:
	$(MAKE) -C idl api

config:
	$(MAKE) -C app/isy config
	$(MAKE) -C app/admin config

wire:
	$(MAKE) -C app/isy wire
	$(MAKE) -C app/admin wire

tidy:
	cd idl && go mod tidy
	cd atreus && go mod tidy
	cd app/isy && go mod tidy
	cd app/admin && go mod tidy
	cd tools/isy && go mod tidy

vet:
	go vet ./atreus/... ./idl/... ./app/isy/... ./app/admin/... ./tools/isy/...

lint:
	@if ! command -v golangci-lint >/dev/null 2>&1; then \
		echo "golangci-lint not found. Install with: brew install golangci-lint"; \
		exit 1; \
	fi
	@for mod in atreus app/isy app/admin tools/isy; do \
		echo "[lint] $$mod"; \
		(cd $$mod && golangci-lint run ./...) || exit 1; \
	done

test:
	go test -race ./atreus/... ./idl/... ./app/isy/... ./app/admin/... ./tools/isy/...

build:
	$(MAKE) -C app/isy build
	$(MAKE) -C app/admin build
	$(MAKE) isy-build

isy-build:
	sh scripts/build-isy.sh

isy-install:
	sh scripts/build-isy.sh --install

isy-antigravity:
	sh scripts/install-antigravity.sh

pb-ts:
	pnpm --dir tools/pb_to_ts build && pnpm --dir tools/pb_to_ts test

web-check:
	pnpm exec biome check tools/pb_to_ts web/admin
	pnpm --dir tools/pb_to_ts typecheck
	pnpm --dir web/admin typecheck

run-isy:
	cd app/isy && ATREUS_INTERNAL_SERVICE_TOKEN=$${ATREUS_INTERNAL_SERVICE_TOKEN:-dev-local-internal-token} go run ./cmd/isy -conf ./configs/config.$${ISY_ENV:-local}.yaml

run-admin:
	cd app/admin && ATREUS_INTERNAL_SERVICE_TOKEN=$${ATREUS_INTERNAL_SERVICE_TOKEN:-dev-local-internal-token} go run ./cmd/admin -conf ./configs/config.$${ISY_ENV:-local}.yaml

dev-isy:
	@if ! command -v air >/dev/null 2>&1; then \
		echo "air not found. Install with: go install github.com/air-verse/air@latest"; \
		exit 1; \
	fi
	cd app/isy && ATREUS_INTERNAL_SERVICE_TOKEN=$${ATREUS_INTERNAL_SERVICE_TOKEN:-dev-local-internal-token} air -c .air.toml

dev-admin:
	@if ! command -v air >/dev/null 2>&1; then \
		echo "air not found. Install with: go install github.com/air-verse/air@latest"; \
		exit 1; \
	fi
	cd app/admin && ATREUS_INTERNAL_SERVICE_TOKEN=$${ATREUS_INTERNAL_SERVICE_TOKEN:-dev-local-internal-token} air -c .air.toml

all: api config wire vet build test pb-ts web-check

help:
	@echo "Usage: make [target]"
	@echo ""
	@echo "Targets:"
	@echo "  init       Install protoc & wire code generation plugins"
	@echo "  api        Compile IDL protobufs & OpenAPI v3 spec"
	@echo "  config     Compile internal service config protobufs"
	@echo "  wire       Regenerate Google Wire dependency injection code"
	@echo "  tidy       Run go mod tidy across all Go modules"
	@echo "  vet        Run go vet across all Go modules"
	@echo "  test       Run unit tests (-race) across all Go modules"
	@echo "  build      Build app/isy, app/admin, and tools/isy binaries"
	@echo "  pb-ts      Build and test tools/pb_to_ts tool"
	@echo "  web-check  Run Biome check and strict TypeScript typecheck"
	@echo "  run-isy    Run app/isy locally (HTTP :8000, gRPC :9000)"
	@echo "  run-admin  Run app/admin locally (HTTP :8001, gRPC :9001)"
	@echo "  all        Execute full Go + TS verification pipeline"

.DEFAULT_GOAL := help
