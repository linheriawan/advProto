package grpc

import (
	"log"

	"google.golang.org/grpc"

	pb "github.com/linheriawan/aksara-advproto/proto"
)

// RegisterServices registers all gRPC services
func RegisterServices(server *grpc.Server) {
	log.Println("Registering gRPC services...")

	// Register ObjectService
	pb.RegisterObjectServiceServer(server, NewObjectServiceServer())
	log.Println("✓ ObjectService registered")

	// TODO: Register QueryService (Phase 5.2)
	// pb.RegisterQueryServiceServer(server, NewQueryServiceServer())

	// TODO: Register StreamService (Phase 5.3)
	// pb.RegisterStreamServiceServer(server, NewStreamServiceServer())

	log.Println("gRPC services registered successfully")
}
