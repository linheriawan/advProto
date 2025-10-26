# advProto Service

Advanced protocol handler service for Aksara Platform. Handles heavy protocol processing including gRPC, ISO 8583, FIX Protocol, and WebSocket.

## Overview

The advProto service is a Go-based microservice that handles advanced protocols that are better suited for Go's performance characteristics:

- **gRPC** - High-performance RPC for microservices
- **ISO 8583** - Financial transaction messaging (banking)
- **FIX Protocol** - Financial Information eXchange (trading)
- **WebSocket** - Real-time bidirectional communication

## Architecture

```
advProto/
├── cmd/                    # Application entry points
│   └── server/
│       └── main.go        # Main server
├── internal/              # Private application code
│   ├── grpc/             # gRPC service implementation
│   ├── websocket/        # WebSocket server
│   ├── iso8583/          # ISO 8583 handler
│   ├── fix/              # FIX Protocol handler
│   └── auth/             # JWT authentication
├── pkg/                   # Public libraries
├── proto/                 # Protocol buffer definitions
└── go.mod                # Go module definition
```

## Prerequisites

- Go 1.21+
- Protocol Buffers compiler (protoc)
- Docker (optional, for containerization)

## Getting Started

### 1. Install Dependencies

```bash
go mod download
go mod tidy
```

### 2. Generate Protocol Buffers (if any)

```bash
# Install protoc-gen-go if not already installed
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest

# Generate Go code from .proto files
protoc --go_out=. --go_opt=paths=source_relative \
    --go-grpc_out=. --go-grpc_opt=paths=source_relative \
    proto/*.proto
```

### 3. Configure Environment

Create a `.env` file:

```env
# Server Configuration
SERVER_PORT=8080
GRPC_PORT=50051

# Authentication
JWT_SECRET=your-secret-key

# Frontend Service
FRONTEND_URL=http://localhost:3000

# Monitoring
ENABLE_METRICS=true
METRICS_PORT=9090
```

### 4. Run the Service

```bash
# Development
go run cmd/server/main.go

# Build
go build -o bin/advproto cmd/server/main.go

# Run binary
./bin/advproto
```

### 5. Run with Docker

```bash
# Build image
docker build -t aksara-advproto .

# Run container
docker run -p 8080:8080 -p 50051:50051 --env-file .env aksara-advproto
```

## API Endpoints

### Health Check
```bash
GET http://localhost:8080/health
```

### gRPC
```bash
grpcurl -plaintext localhost:50051 list
```

## Development

### Project Structure

- `cmd/server/main.go` - Main application entry point
- `internal/grpc/` - gRPC service handlers
- `internal/websocket/` - WebSocket server implementation
- `internal/auth/` - JWT authentication middleware
- `proto/` - Protocol buffer definitions

### Adding a New Protocol

1. Create handler in `internal/{protocol}/`
2. Register in `cmd/server/main.go`
3. Update documentation

## Testing

```bash
# Run all tests
go test ./...

# Run with coverage
go test -cover ./...

# Run specific package
go test ./internal/grpc/...
```

## Deployment

### Docker Compose (with frontend)

See `../docker-compose.yml` in the parent directory for full stack deployment.

### Kubernetes

Helm charts available in `../k8s/` directory.

## Integration with Frontend

The frontend (SvelteKit + Bun) communicates with advProto via:

1. **gRPC Client** - For object-to-gRPC conversion
2. **WebSocket** - For real-time subscriptions
3. **HTTP API** - For protocol-specific operations

## Monitoring

Prometheus metrics exposed at:
```
http://localhost:9090/metrics
```

## License

Private - Aksara Platform

## Contributing

This is part of the Aksara Platform project. See main repository for contribution guidelines.
