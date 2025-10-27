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

	if jwtSecret == "" {
		log.Fatal("JWT_SECRET environment variable is required")
	}

	// Initialize JWT authenticator
	authenticator := auth.NewAuthenticator(jwtSecret)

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
	// Create gRPC server with auth interceptor
	server := grpc.NewServer(
		grpc.UnaryInterceptor(auth.UnaryInterceptor(authenticator)),
		grpc.StreamInterceptor(auth.StreamInterceptor(authenticator)),
	)

	// Register health check service
	healthServer := health.NewServer()
	grpc_health_v1.RegisterHealthServer(server, healthServer)
	healthServer.SetServingStatus("", grpc_health_v1.HealthCheckResponse_SERVING)

	// Register gRPC services
	grpcService.RegisterServices(server)

	return server
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}
