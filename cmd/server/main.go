package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	"github.com/linheriawan/aksara-advproto/internal/auth"
	"github.com/linheriawan/aksara-advproto/internal/database"
	grpcService "github.com/linheriawan/aksara-advproto/internal/grpc"
	"github.com/linheriawan/aksara-advproto/internal/websocket"
)

func main() {
	// Load environment variables
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, using environment variables")
	}

	// Connect to MongoDB
	if err := database.Connect(); err != nil {
		log.Fatalf("Failed to connect to MongoDB: %v", err)
	}
	defer database.Disconnect()

	// Configuration
	httpPort := getEnv("SERVER_PORT", "8080")
	grpcPort := getEnv("GRPC_PORT", "50051")
	jwtSecret := getEnv("JWT_SECRET", "")
	devModeNoAuth := getEnv("DEV_MODE_NO_AUTH", "false") == "true"

	if jwtSecret == "" {
		log.Fatal("JWT_SECRET environment variable is required")
	}

	// Initialize JWT authenticator
	authenticator := auth.NewAuthenticator(jwtSecret, devModeNoAuth)
	if devModeNoAuth {
		log.Println("⚠️  DEV_MODE_NO_AUTH enabled - gRPC auth is DISABLED (for development only)")
	}

	// Start HTTP server (for health checks and WebSocket)
	httpServer := &http.Server{
		Addr:    ":" + httpPort,
		Handler: setupHTTPRoutes(authenticator),
	}

	go func() {
		log.Printf("HTTP server listening on :%s", httpPort)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("HTTP server failed: %v", err)
		}
	}()

	// Start gRPC server
	grpcServer := setupGRPCServer(authenticator)
	grpcListener, err := net.Listen("tcp", ":"+grpcPort)
	if err != nil {
		log.Fatalf("Failed to listen on gRPC port: %v", err)
	}

	go func() {
		log.Printf("gRPC server listening on :%s", grpcPort)
		if err := grpcServer.Serve(grpcListener); err != nil {
			log.Fatalf("gRPC server failed: %v", err)
		}
	}()

	// Wait for interrupt signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down servers...")

	// Graceful shutdown
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := httpServer.Shutdown(ctx); err != nil {
		log.Printf("HTTP server shutdown error: %v", err)
	}

	grpcServer.GracefulStop()

	log.Println("Servers stopped")
}

func setupHTTPRoutes(authenticator *auth.Authenticator) http.Handler {
	mux := http.NewServeMux()

	// Health check endpoint
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, `{"status":"healthy","service":"advProto","timestamp":"%s"}`, time.Now().Format(time.RFC3339))
	})

	// WebSocket endpoint
	wsHandler := websocket.NewHandler(authenticator)
	mux.HandleFunc("/ws", wsHandler.HandleConnection)

	// Proto publishing endpoints
	protoDir := getEnv("PROTO_DIR", "./proto/generated")
	protoHandler := grpcService.NewProtoHandler(protoDir)

	mux.HandleFunc("/api/grpc/publish", protoHandler.HandlePublish)
	mux.HandleFunc("/api/grpc/services", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			protoHandler.HandleListServices(w, r)
		} else {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	})
	mux.HandleFunc("/api/grpc/services/", protoHandler.HandleDeleteService) // With trailing slash for path params

	// Metrics endpoint (if enabled)
	if getEnv("ENABLE_METRICS", "false") == "true" {
		mux.HandleFunc("/metrics", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/plain")
			w.WriteHeader(http.StatusOK)
			fmt.Fprint(w, "# Metrics will be implemented in Phase 9\n")
		})
	}

	return mux
}

func setupGRPCServer(authenticator *auth.Authenticator) *grpc.Server {
	// Get service registry for dynamic services
	registry := grpcService.GetServiceRegistry()
	dynamicHandler := grpcService.NewDynamicServiceHandler(registry)

	// Create gRPC server with auth interceptor and unknown service handler
	server := grpc.NewServer(
		grpc.UnaryInterceptor(auth.UnaryInterceptor(authenticator)),
		grpc.StreamInterceptor(auth.StreamInterceptor(authenticator)),
		grpc.UnknownServiceHandler(dynamicHandler.UnknownServiceHandler),
	)

	// Register health check service
	healthServer := health.NewServer()
	grpc_health_v1.RegisterHealthServer(server, healthServer)
	healthServer.SetServingStatus("", grpc_health_v1.HealthCheckResponse_SERVING)

	// Register static gRPC services (ObjectService)
	grpcService.RegisterServices(server)

	// Enable gRPC reflection for service discovery (grpcurl support)
	reflection.Register(server)
	log.Println("✓ gRPC reflection enabled")
	log.Println("✓ Dynamic service handler registered")

	return server
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}
