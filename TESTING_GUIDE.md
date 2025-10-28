# advProto gRPC Service Testing Guide

## Overview

This guide shows you how to test and consume dynamically generated gRPC services from the advProto server.

## Prerequisites

- advProto server running on `localhost:50051` (gRPC) and `localhost:8080` (HTTP)
- MongoDB connection configured
- One of the following tools:
  - `grpcurl` (CLI testing)
  - Go client code
  - Frontend gRPC-Web client

## Quick Start

### 1. Enable Dev Mode (Optional - for testing without JWT)

Add to `.env`:
```bash
DEV_MODE_NO_AUTH=true
```

Then restart the server:
```bash
# Kill existing server
pkill -f advproto

# Start with new config
./bin/advproto
```

### 2. List Available Services

Using grpcurl:
```bash
# List all services
grpcurl -plaintext localhost:50051 list

# Expected output:
# aksara.rmdb_kategori_dan_taksonomi_risiko.v1.RmdbKategoriDanTaksonomiRisikoService
# grpc.reflection.v1alpha.ServerReflection
# object.ObjectService
```

### 3. Describe a Service

```bash
# Get service definition
grpcurl -plaintext localhost:50051 describe aksara.rmdb_kategori_dan_taksonomi_risiko.v1.RmdbKategoriDanTaksonomiRisikoService

# Output shows available methods:
# service RmdbKategoriDanTaksonomiRisikoService {
#   rpc GetRmdbKategoriDanTaksonomiRisiko ( .aksara.rmdb_kategori_dan_taksonomi_risiko.v1.GetRmdbKategoriDanTaksonomiRisikoRequest ) returns ( .aksara.rmdb_kategori_dan_taksonomi_risiko.v1.GetRmdbKategoriDanTaksonomiRisikoResponse );
#   rpc ListRmdbKategoriDanTaksonomiRisikos ( .aksara.rmdb_kategori_dan_taksonomi_risiko.v1.ListRmdbKategoriDanTaksonomiRisikosRequest ) returns ( .aksara.rmdb_kategori_dan_taksonomi_risiko.v1.ListRmdbKategoriDanTaksonomiRisikosResponse );
# }
```

---

## Method 1: Testing with grpcurl (CLI)

### List Items

```bash
grpcurl -plaintext \
  -d '{
    "page": 1,
    "page_size": 10
  }' \
  localhost:50051 \
  aksara.rmdb_kategori_dan_taksonomi_risiko.v1.RmdbKategoriDanTaksonomiRisikoService/ListRmdbKategoriDanTaksonomiRisikos
```

**Expected Response:**
```json
{
  "items": [
    {
      "data": {
        "id": "1",
        "kategori_name": "Mock Data",
        "description": "This is mock data - datasource querying not implemented yet"
      }
    }
  ],
  "pagination": {
    "page": 1,
    "page_size": 10,
    "has_prev": false
  }
}
```

### Get Single Item

```bash
grpcurl -plaintext \
  -d '{
    "id": "123"
  }' \
  localhost:50051 \
  aksara.rmdb_kategori_dan_taksonomi_risiko.v1.RmdbKategoriDanTaksonomiRisikoService/GetRmdbKategoriDanTaksonomiRisiko
```

**Expected Response:**
```json
{
  "data": {
    "id": "123",
    "kategori_name": "Mock Data",
    "description": "This is mock data - datasource querying not implemented yet"
  }
}
```

### With JWT Authentication (Production Mode)

If `DEV_MODE_NO_AUTH=false`, you need to pass a JWT token:

```bash
# Get JWT token from frontend login
TOKEN="eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9..."

grpcurl -plaintext \
  -H "authorization: Bearer $TOKEN" \
  -d '{"page": 1, "page_size": 10}' \
  localhost:50051 \
  aksara.rmdb_kategori_dan_taksonomi_risiko.v1.RmdbKategoriDanTaksonomiRisikoService/ListRmdbKategoriDanTaksonomiRisikos
```

---

## Method 2: Go Client

### Install Dependencies

```bash
go get google.golang.org/grpc
go get google.golang.org/grpc/credentials/insecure
```

### Client Code

Create `test_client.go`:

```go
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/structpb"
)

func main() {
	// Connect to gRPC server
	conn, err := grpc.Dial(
		"localhost:50051",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		log.Fatalf("Failed to connect: %v", err)
	}
	defer conn.Close()

	// Create context with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Optional: Add JWT token
	// md := metadata.New(map[string]string{
	// 	"authorization": "Bearer YOUR_JWT_TOKEN",
	// })
	// ctx = metadata.NewOutgoingContext(ctx, md)

	// Invoke dynamic method using streaming
	stream, err := conn.NewStream(
		ctx,
		&grpc.StreamDesc{
			StreamName:    "DynamicCall",
			ServerStreams: false,
			ClientStreams: false,
		},
		"/aksara.rmdb_kategori_dan_taksonomi_risiko.v1.RmdbKategoriDanTaksonomiRisikoService/ListRmdbKategoriDanTaksonomiRisikos",
	)
	if err != nil {
		log.Fatalf("Failed to create stream: %v", err)
	}

	// Build request
	request, _ := structpb.NewStruct(map[string]interface{}{
		"page":      1,
		"page_size": 10,
	})

	// Send request
	if err := stream.SendMsg(request); err != nil {
		log.Fatalf("Failed to send: %v", err)
	}

	// Receive response
	var response structpb.Struct
	if err := stream.RecvMsg(&response); err != nil {
		log.Fatalf("Failed to receive: %v", err)
	}

	// Close stream
	stream.CloseSend()

	// Print response
	fmt.Printf("Response: %+v\n", response.AsMap())
}
```

### Run Client

```bash
go run test_client.go
```

**Expected Output:**
```
Response: map[items:[map[id:1 kategori_name:Mock Data description:This is mock data...]] pagination:map[page:1 page_size:10 has_prev:false]]
```

---

## Method 3: Frontend gRPC-Web Client

### Install Dependencies

```bash
npm install @grpc/grpc-js @grpc/proto-loader
# or
bun add @grpc/grpc-js @grpc/proto-loader
```

### TypeScript Client

Create `advproto-client.ts`:

```typescript
import * as grpc from '@grpc/grpc-js';
import * as protoLoader from '@grpc/proto-loader';

const PROTO_PATH = './proto/generated/RMDB_kategori_dan_taksonomi_risikoService.proto';

// Load proto file
const packageDefinition = protoLoader.loadSync(PROTO_PATH, {
  keepCase: true,
  longs: String,
  enums: String,
  defaults: true,
  oneofs: true
});

const protoDescriptor = grpc.loadPackageDefinition(packageDefinition);
const rmdbService = (protoDescriptor.aksara.rmdb_kategori_dan_taksonomi_risiko.v1 as any)
  .RmdbKategoriDanTaksonomiRisikoService;

// Create client
const client = new rmdbService(
  'localhost:50051',
  grpc.credentials.createInsecure()
);

// Call List method
client.ListRmdbKategoriDanTaksonomiRisikos(
  { page: 1, page_size: 10 },
  (error: any, response: any) => {
    if (error) {
      console.error('Error:', error);
      return;
    }
    console.log('Response:', response);
  }
);

// Call Get method
client.GetRmdbKategoriDanTaksonomiRisiko(
  { id: '123' },
  (error: any, response: any) => {
    if (error) {
      console.error('Error:', error);
      return;
    }
    console.log('Response:', response);
  }
);
```

### With JWT Token

```typescript
import * as grpc from '@grpc/grpc-js';

// Create metadata with JWT
const metadata = new grpc.Metadata();
metadata.add('authorization', `Bearer ${jwtToken}`);

// Call with metadata
client.ListRmdbKategoriDanTaksonomiRisikos(
  { page: 1, page_size: 10 },
  metadata,
  (error: any, response: any) => {
    if (error) {
      console.error('Error:', error);
      return;
    }
    console.log('Response:', response);
  }
);
```

---

## Method 4: HTTP API (Publishing New Services)

### Publish a New gRPC Service

```bash
curl -X POST http://localhost:8080/api/grpc/publish \
  -H "Content-Type: application/json" \
  -d '{
    "object_definition_id": "6721234567890abcdef12345",
    "service_name": "UserService",
    "proto_content": "syntax = \"proto3\";\n\npackage aksara.user.v1;\n\noption go_package = \"github.com/linheriawan/aksara-advproto/proto/gen/user/v1;userv1\";\n\nimport \"google/protobuf/timestamp.proto\";\nimport \"google/protobuf/struct.proto\";\n\nservice UserService {\n  rpc GetUser(GetUserRequest) returns (GetUserResponse);\n  rpc ListUsers(ListUsersRequest) returns (ListUsersResponse);\n}\n\nmessage User {\n  string id = 1;\n  string name = 2;\n  string email = 3;\n  google.protobuf.Timestamp created_at = 4;\n}\n\nmessage GetUserRequest {\n  string id = 1;\n}\n\nmessage GetUserResponse {\n  User data = 1;\n}\n\nmessage ListUsersRequest {\n  int32 page = 1;\n  int32 page_size = 2;\n}\n\nmessage ListUsersResponse {\n  repeated User items = 1;\n  PaginationInfo pagination = 2;\n}\n\nmessage PaginationInfo {\n  int32 page = 1;\n  int32 page_size = 2;\n  int32 total_items = 3;\n  int32 total_pages = 4;\n  bool has_next = 5;\n  bool has_prev = 6;\n}\n"
  }'
```

**Expected Response:**
```json
{
  "success": true,
  "service_url": "localhost:50051"
}
```

### List Published Services

```bash
curl http://localhost:8080/api/grpc/services
```

**Expected Response:**
```json
{
  "services": [
    {
      "name": "RMDB_kategori_dan_taksonomi_risikoService",
      "object_definition_id": "672123...",
      "status": "active",
      "endpoint": "localhost:50051",
      "proto_file": "./proto/generated/RMDB_kategori_dan_taksonomi_risikoService.proto",
      "published_at": "2025-10-28T12:34:56Z"
    },
    {
      "name": "UserService",
      "object_definition_id": "672123...",
      "status": "active",
      "endpoint": "localhost:50051",
      "proto_file": "./proto/generated/UserService.proto",
      "published_at": "2025-10-28T12:45:00Z"
    }
  ]
}
```

### Delete/Unpublish a Service

```bash
curl -X DELETE http://localhost:8080/api/grpc/services/UserService
```

**Expected Response:**
```json
{
  "success": true
}
```

---

## Troubleshooting

### Issue: "missing authorization header"

**Solution:** Enable dev mode in `.env`:
```bash
DEV_MODE_NO_AUTH=true
```

Or pass JWT token:
```bash
grpcurl -plaintext -H "authorization: Bearer $TOKEN" ...
```

### Issue: "service not found"

**Check registered services:**
```bash
curl http://localhost:8080/api/grpc/services
```

**Re-publish the service if needed** (see Method 4 above).

### Issue: "protoc-gen-go not found"

**Install protoc plugins:**
```bash
make install-tools
```

Or manually:
```bash
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
export PATH=$PATH:$HOME/go/bin
```

### Issue: "connection refused"

**Check if server is running:**
```bash
lsof -i :50051
```

**Start server:**
```bash
./bin/advproto
```

### Issue: "Proto compilation failed"

**Check logs:**
```bash
tail -50 advproto.log
```

**Common causes:**
- Invalid proto syntax
- Missing imports (google/protobuf/timestamp.proto, etc.)
- Invalid go_package option

---

## Current Limitations (Phase 5.2)

### Mock Data Only

Currently, Get/List operations return **mock data** because datasource querying is not yet implemented (Phase 5.3).

**Mock Response Example:**
```json
{
  "id": "1",
  "kategori_name": "Mock Data",
  "description": "This is mock data - datasource querying not implemented yet"
}
```

### Read-Only Operations

Only `Get*` and `List*` methods are implemented. Create/Update/Delete operations return:
```
code = Unimplemented
desc = Create not implemented yet
```

### Phase 5.3 TODO

To connect to real datasources:

1. Parse `ObjectDefinition` to get datasource connection info
2. Build SQL/MongoDB queries based on field mappings
3. Execute queries against actual datasources (MySQL/PostgreSQL/MongoDB)
4. Transform results to protobuf format

---

## Next Steps

1. **Enable Dev Mode** for easy testing
2. **Publish a service** via HTTP API
3. **Test with grpcurl** to verify service works
4. **Integrate with frontend** using gRPC client
5. **Implement datasource querying** (Phase 5.3)

---

## Useful Commands Reference

```bash
# List all services
grpcurl -plaintext localhost:50051 list

# Describe a service
grpcurl -plaintext localhost:50051 describe ServiceName

# Call a method
grpcurl -plaintext -d '{"id": "123"}' localhost:50051 ServiceName/MethodName

# With JWT
grpcurl -plaintext -H "authorization: Bearer $TOKEN" -d '{}' localhost:50051 ServiceName/MethodName

# List published services (HTTP)
curl http://localhost:8080/api/grpc/services

# Publish new service (HTTP)
curl -X POST http://localhost:8080/api/grpc/publish -H "Content-Type: application/json" -d @service.json

# Check server health
curl http://localhost:8080/health

# View server logs
tail -f advproto.log
```

---

## Architecture Diagram

```
┌─────────────┐
│  Frontend   │
│  (Svelte)   │
└──────┬──────┘
       │ HTTP POST /api/grpc/publish
       │ (Proto content + Object ID)
       ▼
┌─────────────────────────────────────┐
│     advProto Server (Go)            │
│                                     │
│  ┌────────────────────────────┐    │
│  │  proto_handler.go          │    │
│  │  - Save proto to disk      │    │
│  │  - Compile proto → .pb.go  │◄───┼─── Phase 5.2 (FIXED!)
│  │  - Register in registry    │    │
│  └────────────────────────────┘    │
│                                     │
│  ┌────────────────────────────┐    │
│  │  dynamic_service_handler   │    │
│  │  - Intercept gRPC calls    │    │
│  │  - Route to Get/List       │    │
│  │  - Return mock data        │◄───┼─── Phase 5.3 (TODO)
│  └────────────────────────────┘    │
│                                     │
│  Port 8080 (HTTP)                   │
│  Port 50051 (gRPC)                  │
└─────────────────────────────────────┘
       ▲
       │ gRPC calls
       │
┌──────┴──────┐
│  grpcurl    │
│  Go Client  │
│  Frontend   │
└─────────────┘
```

---

## Summary

✅ **What Works Now (Phase 5.2):**
- Publish proto files via HTTP API
- Auto-compile proto to Go code
- Register services dynamically
- Call services via gRPC
- Get/List operations (with mock data)

⏳ **What's Coming (Phase 5.3):**
- Connect to real datasources
- Query actual MySQL/PostgreSQL/MongoDB data
- Transform database results to protobuf format

🚀 **How to Test:**
1. Start server
2. Enable dev mode (optional)
3. Use grpcurl to list and call services
4. Verify responses work (currently mock data)
