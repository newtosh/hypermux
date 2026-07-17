# Makefile for HyperMux
# Common development tasks

.PHONY: help build test lint fmt clean install run dev check pre-commit

# Default target
help:
	@echo "HyperMux Development Commands:"
	@echo ""
	@echo "  make build       - Build the hypermux binary"
	@echo "  make install     - Install hypermux to GOPATH/bin"
	@echo "  make test        - Run all tests"
	@echo "  make lint        - Run linters (golangci-lint)"
	@echo "  make fmt         - Format code (gofmt + goimports)"
	@echo "  make check       - Run fmt, lint, and test"
	@echo "  make pre-commit  - Run all pre-commit checks"
	@echo "  make clean       - Remove build artifacts"
	@echo "  make run         - Build and run hypermux"
	@echo "  make dev         - Run with debug logging"
	@echo ""

# Build the binary
build:
	@echo "Building hypermux..."
	@go build -o hypermux ./cmd/hypermux
	@echo " Build complete"

# Install to GOPATH/bin
install:
	@echo "Installing hypermux..."
	@go install ./cmd/hypermux
	@echo " Installed to $(shell go env GOPATH)/bin/hypermux"

# Run tests
test:
	@echo "Running tests..."
	@go test -v -race -cover ./...
	@echo " Tests complete"

# Run linters
lint:
	@echo "Running linters..."
	@which golangci-lint > /dev/null || (echo "golangci-lint not found. Install: https://golangci-lint.run/usage/install/" && exit 1)
	@golangci-lint run --timeout=5m
	@echo " Linting complete"

# Format code
fmt:
	@echo "Formatting code..."
	@go fmt ./...
	@which goimports > /dev/null && goimports -w . || echo "goimports not found, skipping import formatting"
	@echo " Formatting complete"

# Run all checks
check: fmt lint test
	@echo " All checks passed"

# Run pre-commit hooks manually
pre-commit:
	@echo "Running pre-commit hooks..."
	@which pre-commit > /dev/null || (echo "pre-commit not found. Install: pip install pre-commit" && exit 1)
	@pre-commit run --all-files
	@echo " Pre-commit checks complete"

# Clean build artifacts
clean:
	@echo "Cleaning build artifacts..."
	@rm -f hypermux
	@rm -rf /tmp/hypermux-*
	@go clean
	@echo " Clean complete"

# Build and run
run: build
	@echo "Running hypermux..."
	@./hypermux

# Run with debug logging
dev: build
	@echo "Running hypermux in debug mode..."
	@DEBUG=1 ./hypermux

# Download dependencies
deps:
	@echo "Downloading dependencies..."
	@go mod download
	@go mod tidy
	@echo " Dependencies updated"

# Show project info
info:
	@echo "Project: HyperMux"
	@echo "Go version: $(shell go version)"
	@echo "Build path: $(PWD)"
	@echo "Module: $(shell go list -m)"
	@echo ""
	@echo "Architecture:"
	@echo "  cmd/hypermux/     - Main entry point"
	@echo "  internal/app/     - Application model and state"
	@echo "  internal/agent/   - Agent implementations (Claude, Copilot, Codex, Cursor)"
	@echo "  internal/components/ - UI components (panes, input, status)"
	@echo "  internal/workspace/  - Ephemeral workspace management"
	@echo "  internal/messages/   - Bubbletea message types"
	@echo "  internal/styles/     - UI theming and colors"
	@echo "  pkg/ansi/         - ANSI escape sequence handling"
	@echo "  pkg/vterm/        - Virtual terminal emulator"
