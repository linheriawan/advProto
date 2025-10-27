.PHONY: help build run test clean docker-build docker-run proto

help: ## Show this help message
	@echo 'Usage: make [target]'
	@echo ''
	@echo 'Available targets:'
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z_-]+:.*?## / {printf "  %-15s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

build: ## Build the binary
	go build -o bin/advproto cmd/server/main.go

run: ## Run the server
	go run cmd/server/main.go

test: ## Run tests
	go test -v ./...

test-coverage: ## Run tests with coverage
	go test -cover -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out

clean: ## Clean build artifacts
	rm -rf bin/
	rm -f coverage.out

deps: ## Download dependencies
	go mod download
	go mod tidy

proto: ## Generate protobuf code
	@echo "Generating protobuf code..."
	@if [ ! -d "proto" ]; then mkdir proto; fi
	export PATH=$$PATH:$$HOME/go/bin && protoc --go_out=. --go_opt=paths=source_relative \
	    --go-grpc_out=. --go-grpc_opt=paths=source_relative \
	    -I. \
	    proto/object.proto proto/query.proto proto/stream.proto

docker-build: ## Build Docker image
	docker build -t aksara-advproto:latest .

docker-run: ## Run Docker container
	docker run -p 8080:8080 -p 50051:50051 --env-file .env aksara-advproto:latest

docker-stop: ## Stop Docker container
	docker stop $$(docker ps -q --filter ancestor=aksara-advproto:latest)

lint: ## Run linter
	golangci-lint run

fmt: ## Format code
	go fmt ./...

install-tools: ## Install development tools
	go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
	go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
	go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest

dev: ## Run in development mode with hot reload
	@which air > /dev/null || (echo "Installing air..." && go install github.com/cosmtrek/air@latest)
	air

.DEFAULT_GOAL := help
