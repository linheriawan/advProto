package grpc

import (
	"log"

	"google.golang.org/grpc"
)

// RegisterServices registers all gRPC services
func RegisterServices(server *grpc.Server) {
	log.Println("Registering gRPC services...")

	// Register gRPC services here as they are implemented
	// Example:
	// pb.RegisterObjectServiceServer(server, NewObjectService())
	// pb.RegisterQueryServiceServer(server, NewQueryService())

	log.Println("gRPC services registered")
}

// TODO: Implement actual gRPC services in Phase 5
// These will include:
// - ObjectService - CRUD operations on business objects
// - QueryService - Advanced querying capabilities
// - StreamService - Real-time data streaming
