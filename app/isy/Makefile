GOPATH := $(shell go env GOPATH 2>/dev/null)
export PATH := $(HOME)/go/bin:$(GOPATH)/bin:/opt/homebrew/bin:$(PATH)

.PHONY: config wire build test

config:
	@echo "Configure internal/conf proto when protoc is installed."

wire:
	cd cmd/isy && wire

build:
	go build -o bin/isy-server ./cmd/isy

test:
	go test -race ./...
