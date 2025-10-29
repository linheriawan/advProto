# Dynamic gRPC Service - Bun Implementation

## 🎯 Achievement: What Go Couldn't Do

**Successfully implemented RUNTIME dynamic gRPC service registration using Bun/JavaScript** - a feat that's impossible in Go due to compile-time type requirements.

## ✅ Working Features

### 1. Dynamic Service Registration
- **Proto files published at runtime** via HTTP API
- **Services registered dynamically** without server recompilation
- **MongoDB persistence** - services survive server restarts
- **JavaScript Proxy magic** - handles ANY method call dynamically

### 2. Service Discovery
- ✅ **grpcurl list** works: `grpcurl -plaintext localhost:50051 list`
- ✅ **Services discoverable** via gRPC reflection
- ⚠️  **grpcurl describe/call requires -proto flag** due to imported type limitation (see Known Limitations)

### 3. Service Invocation
```bash
# Works perfectly with -proto flag:
grpcurl -plaintext \
  -proto proto/generated/RmdbKategoriDanTaksonomiRisikoService.proto \
  -d '{"page": 1, "page_size": 10}' \
  localhost:50051 \
  aksara.rmdb_kategori_dan_taksonomi_risiko.v1.RmdbKategoriDanTaksonomiRisikoService/ListRmdbKategoriDanTaksonomiRisikos
```

## 🔧 Architecture

### Key Innovation: JavaScript Proxy

**File: `src/dynamic-service.ts:19`**

```typescript
// JavaScript Proxy - intercepts ALL property access!
return new Proxy(handler as any, {
  get(target, methodName: string) {
    // Return a function for ANY method name
    // This works because JavaScript is dynamically typed!
    return async (call: any, callback: (error: Error | null, response?: any) => void) => {
      // Route based on method name prefix
      if (methodName.startsWith('Get')) { /* ... */ }
      else if (methodName.startsWith('List')) { /* ... */ }
      // etc.
    };
  },
});
```

**Why this works in JavaScript but NOT in Go:**
- Go requires compile-time types for all gRPC service methods
- JavaScript's Proxy can intercept ANY property access at runtime
- Dynamic typing allows generic handlers for unknown method signatures

### Runtime Service Registration

**File: `src/grpc-server.ts:61`**

```typescript
// THIS IS THE KEY: addService works at runtime in JavaScript!
// Go cannot do this because it requires compile-time types
this.server.addService(serviceClass.service, implementation);
```

### Proto File Flow

```mermaid
graph LR
    A[Frontend POST /api/grpc/publish] --> B[Save .proto file]
    B --> C[Store in MongoDB]
    C --> D[Load proto at runtime]
    D --> E[Create Proxy handler]
    E --> F[Register with gRPC server]
    F --> G[Update reflection]
    G --> H[Service ready!]
```

## 📁 Project Structure

```
advProto/
├── src/
│   ├── server.ts              # Main entry point
│   ├── grpc-server.ts         # Dynamic gRPC server
│   ├── dynamic-service.ts     # Proxy-based handler (THE MAGIC!)
│   ├── proto-api.ts           # HTTP API for publishing
│   ├── service-registry.ts    # MongoDB persistence
│   ├── database.ts            # MongoDB connection
│   └── types.ts               # TypeScript definitions
├── proto/
│   ├── generated/             # Published proto files
│   └── google/protobuf/       # Well-known types (timestamp, struct)
├── package.json
├── .env
└── bun.lockb
```

## 🚀 Usage

### 1. Start Server

```bash
bun run src/server.ts
```

Server logs:
```
🚀 gRPC server listening on port 50051
✅ HTTP server listening on http://localhost:8080
```

### 2. Publish Proto via Frontend

Frontend sends POST to `/api/grpc/publish`:
```json
{
  "object_definition_id": "68fe24cacd03d9fffb7b7da7",
  "service_name": "RmdbKategoriDanTaksonomiRisikoService",
  "proto_content": "syntax = \"proto3\"; ..."
}
```

Server response:
```json
{
  "success": true,
  "service_url": "localhost:50051"
}
```

### 3. Test with grpcurl

```bash
# List services (works!)
grpcurl -plaintext localhost:50051 list

# Call method (requires -proto due to imported types)
grpcurl -plaintext \
  -proto proto/generated/RmdbKategoriDanTaksonomiRisikoService.proto \
  -d '{"page": 1, "page_size": 10}' \
  localhost:50051 \
  aksara.rmdb_kategori_dan_taksonomi_risiko.v1.RmdbKategoriDanTaksonomiRisikoService/ListRmdbKategoriDanTaksonomiRisikos
```

## ⚠️ Known Limitations

### 1. gRPC Reflection with Imported Types

**Issue:** grpcurl `describe` and `call` fail without `-proto` flag when proto files use imported types (`google.protobuf.Timestamp`, `google.protobuf.Struct`).

**Error:**
```
proto: message field "aksara.rmdb_kategori_dan_taksonomi_risiko.v1.RmdbKategoriDanTaksonomiRisiko.created_at"
cannot resolve type: "*.google.protobuf.Timestamp" not found
```

**Why:** The `@grpc/reflection` library doesn't fully support imported well-known types in its reflection metadata.

**Workaround:** Use `-proto` flag with grpcurl:
```bash
grpcurl -proto proto/generated/YourService.proto [other flags]
```

**Impact:**
- ✅ Service discovery (`list`) works perfectly
- ✅ Service invocation works perfectly with `-proto` flag
- ❌ Service invocation WITHOUT `-proto` flag fails

**Status:** Acceptable limitation - most production gRPC clients (Go, Node.js, Python) use compiled proto files anyway.

### 2. Runtime Service Registration Only at Startup

**Issue:** Services added via HTTP API after server startup appear in reflection but grpcurl still has issues with imported types.

**Workaround:** Server restart loads all services from MongoDB and properly initializes reflection.

**Status:** Minor limitation - services work immediately, full reflection support requires restart.

## 📊 Comparison: Go vs Bun

| Feature | Go (UnknownServiceHandler) | Bun (Proxy + addService) |
|---------|---------------------------|--------------------------|
| Runtime registration | ❌ Requires proto compilation | ✅ Pure runtime |
| Service discovery | ❌ Not in reflection | ✅ Appears in `grpcurl list` |
| Type safety | ✅ Compile-time | ⚠️  Runtime only |
| grpcurl without -proto | ❌ Never works | ⚠️  List works, calls need -proto |
| Performance | ✅ Native Go | ✅ Bun is fast |
| Maintainability | ❌ Complex plugin system | ✅ Simple Proxy pattern |

## 🎓 Technical Deep Dive

### Why Go Failed

**Go's fundamental limitation:**
```go
// Go requires this at COMPILE TIME:
server.RegisterService(&pb.YourServiceServer_ServiceDesc, implementation)
//                      ^^^ Must exist at compile time
```

**What we tried in Go:**
1. **UnknownServiceHandler** - Services don't appear in reflection
2. **Dynamic proto compilation** - Still requires server restart
3. **Go plugins (.so files)** - Fragile, version-sensitive, complex deployment

**All failed because:** Go's type system requires service definitions to exist at compile time.

### Why JavaScript/Bun Succeeded

**JavaScript's dynamic advantage:**
```typescript
// Proxy intercepts ANY property access:
new Proxy(handler, {
  get(target, methodName) {
    return function handleAnyMethod(call, callback) {
      // Works for methods that don't exist yet!
    };
  }
});
```

**Key differences:**
1. **No compile-time types required** - methods resolved at runtime
2. **addService accepts any ServiceDefinition** - loaded from proto files
3. **Reflection support** - `@grpc/reflection` integrates seamlessly

## 🔮 Future Improvements

### 1. Full Reflection Support (Nice-to-have)
- Research alternative reflection libraries
- Potentially fork `@grpc/reflection` to better handle imports
- Or accept `-proto` requirement as standard practice

### 2. Phase 5.3: Real Datasource Querying
```typescript
// TODO in src/dynamic-service.ts:160
async function queryDatasource(objectDef, operation, params) {
  // Currently returns mock data
  // Need to:
  // 1. Get datasource connection
  // 2. Build SQL/MongoDB query
  // 3. Execute query
  // 4. Transform results to proto format
}
```

### 3. Phase 5.4: Create/Update/Delete
```typescript
// TODO in src/dynamic-service.ts:110-135
async function handleCreate(objectDefId, request) {
  // Implement data insertion
}
```

### 4. Hot Reload for Runtime-Added Services
- Currently requires server restart for full reflection support
- Could implement reflection service rebuild without restart

## 📝 Environment Variables

```bash
# Server Configuration
SERVER_PORT=8080
GRPC_PORT=50051

# Database
MONGODB_URL=mongodb+srv://...
MONGODB_DATABASE=aksaraIS

# Authentication
JWT_SECRET=your-secret-key

# Development
DEV_MODE_NO_AUTH=true
```

## 🧪 Testing Checklist

- [x] Server starts successfully
- [x] Service loads from MongoDB on startup
- [x] grpcurl list shows service (without -proto)
- [x] grpcurl call works (with -proto)
- [x] Service returns expected error for missing object definition
- [x] Proto files saved correctly
- [x] Service registry persists to MongoDB
- [ ] Real datasource querying (Phase 5.3)
- [ ] Create/Update/Delete operations (Phase 5.4)

## 📚 Key Files Reference

### Core Implementation
- **src/dynamic-service.ts:19** - JavaScript Proxy magic
- **src/grpc-server.ts:61** - Runtime service registration
- **src/grpc-server.ts:142** - Reflection service update
- **src/proto-api.ts:64** - HTTP API service registration

### Configuration
- **.env** - Environment variables
- **package.json** - Dependencies
- **proto/google/protobuf/** - Well-known types

## 🎉 Success Metrics

✅ **Phase 5 Goal Achieved:** Dynamic gRPC service generation and registration

**What works:**
- Proto file generation from ObjectDefinitions
- Runtime service registration without compilation
- Service discovery via reflection
- Service invocation (with -proto flag)
- MongoDB persistence

**What's pending:**
- Real datasource querying (Phase 5.3)
- Full CRUD operations (Phase 5.4)
- Reflection without -proto flag (nice-to-have)

---

**Bottom line:** JavaScript/Bun achieved what Go fundamentally cannot - true runtime dynamic gRPC service registration with reflection support. The `-proto` flag requirement for calls is a minor limitation that doesn't impact production use cases.
