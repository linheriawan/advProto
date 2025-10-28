package grpc

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// PublishRequest represents the request to publish a gRPC service
type PublishRequest struct {
	ObjectDefinitionID string `json:"object_definition_id"`
	ProtoContent       string `json:"proto_content"`
	ServiceName        string `json:"service_name"`
}

// PublishResponse represents the response after publishing
type PublishResponse struct {
	Success    bool   `json:"success"`
	ServiceURL string `json:"service_url,omitempty"`
	Error      string `json:"error,omitempty"`
}

// ServiceInfo holds information about a published service
type ServiceInfo struct {
	Name               string    `json:"name"`
	ObjectDefinitionID string    `json:"object_definition_id"`
	Status             string    `json:"status"` // active, inactive, error
	Endpoint           string    `json:"endpoint"`
	ProtoFile          string    `json:"proto_file"`
	ProtoPackage       string    `json:"proto_package,omitempty"`        // e.g., "aksara.rmdb_kategori_dan_taksonomi_risiko.v1"
	FullServiceName    string    `json:"full_service_name,omitempty"`    // e.g., "aksara.rmdb_kategori_dan_taksonomi_risiko.v1.RmdbKategoriDanTaksonomiRisikoService"
	PublishedAt        time.Time `json:"published_at"`
	Error              string    `json:"error,omitempty"`
}

// ServiceRegistry holds published services
type ServiceRegistry struct {
	mu       sync.RWMutex
	services map[string]*ServiceInfo
}

var registry = &ServiceRegistry{
	services: make(map[string]*ServiceInfo),
}

// GetServiceRegistry returns the global service registry
func GetServiceRegistry() *ServiceRegistry {
	return registry
}

// ProtoHandler handles proto file operations
type ProtoHandler struct {
	protoDir string
}

// NewProtoHandler creates a new proto handler
func NewProtoHandler(protoDir string) *ProtoHandler {
	return &ProtoHandler{
		protoDir: protoDir,
	}
}

// HandlePublish handles the HTTP POST request to publish a proto service
func (h *ProtoHandler) HandlePublish(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req PublishRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.sendError(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// Validate request
	if req.ObjectDefinitionID == "" || req.ProtoContent == "" || req.ServiceName == "" {
		h.sendError(w, "Missing required fields", http.StatusBadRequest)
		return
	}

	log.Printf("📥 Received proto publish request for service: %s", req.ServiceName)

	// Save proto file to disk
	protoFilePath, err := h.saveProtoFile(req.ServiceName, req.ProtoContent)
	if err != nil {
		log.Printf("❌ Failed to save proto file: %v", err)
		h.sendError(w, fmt.Sprintf("Failed to save proto file: %v", err), http.StatusInternalServerError)
		return
	}

	log.Printf("✓ Proto file saved to: %s", protoFilePath)

	// Phase 5.2: Compile proto file to Go code
	compiler := NewProtoCompiler(h.protoDir, h.protoDir)
	if err := compiler.CompileProto(protoFilePath); err != nil {
		log.Printf("❌ Failed to compile proto file: %v", err)

		// Register service with error status
		serviceInfo := &ServiceInfo{
			Name:               req.ServiceName,
			ObjectDefinitionID: req.ObjectDefinitionID,
			Status:             "error",
			Endpoint:           "localhost:50051",
			ProtoFile:          protoFilePath,
			PublishedAt:        time.Now(),
			Error:              fmt.Sprintf("Proto compilation failed: %v", err),
		}

		registry.mu.Lock()
		registry.services[req.ServiceName] = serviceInfo
		registry.mu.Unlock()

		h.sendError(w, fmt.Sprintf("Failed to compile proto file: %v", err), http.StatusInternalServerError)
		return
	}

	log.Printf("✓ Proto file compiled successfully")

	// Register the service
	serviceInfo := &ServiceInfo{
		Name:               req.ServiceName,
		ObjectDefinitionID: req.ObjectDefinitionID,
		Status:             "active",
		Endpoint:           "localhost:50051", // gRPC endpoint (no path, service name used in RPC calls)
		ProtoFile:          protoFilePath,
		PublishedAt:        time.Now(),
	}

	registry.mu.Lock()
	registry.services[req.ServiceName] = serviceInfo
	registry.mu.Unlock()

	log.Printf("✅ Service %s published successfully", req.ServiceName)

	// Send success response
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(PublishResponse{
		Success:    true,
		ServiceURL: serviceInfo.Endpoint,
	})
}

// HandleListServices lists all published services
func (h *ProtoHandler) HandleListServices(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	registry.mu.RLock()
	services := make([]*ServiceInfo, 0, len(registry.services))
	for _, svc := range registry.services {
		services = append(services, svc)
	}
	registry.mu.RUnlock()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"services": services,
	})
}

// HandleDeleteService unpublishes a service
func (h *ProtoHandler) HandleDeleteService(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Extract service name from path: /api/grpc/services/{serviceName}
	serviceName := filepath.Base(r.URL.Path)

	registry.mu.Lock()
	service, exists := registry.services[serviceName]
	if !exists {
		registry.mu.Unlock()
		h.sendError(w, "Service not found", http.StatusNotFound)
		return
	}

	// Mark as inactive (soft delete)
	service.Status = "inactive"
	registry.mu.Unlock()

	log.Printf("🗑️  Service %s unpublished", serviceName)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]bool{
		"success": true,
	})
}

// saveProtoFile saves the proto content to a file
func (h *ProtoHandler) saveProtoFile(serviceName, protoContent string) (string, error) {
	// Ensure proto directory exists
	if err := os.MkdirAll(h.protoDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create proto directory: %w", err)
	}

	// Generate filename
	filename := fmt.Sprintf("%s.proto", sanitizeFilename(serviceName))
	filePath := filepath.Join(h.protoDir, filename)

	// Write proto content
	if err := os.WriteFile(filePath, []byte(protoContent), 0644); err != nil {
		return "", fmt.Errorf("failed to write proto file: %w", err)
	}

	return filePath, nil
}

// sendError sends a JSON error response
func (h *ProtoHandler) sendError(w http.ResponseWriter, message string, statusCode int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	json.NewEncoder(w).Encode(PublishResponse{
		Success: false,
		Error:   message,
	})
}

// sanitizeFilename removes invalid characters from filename
func sanitizeFilename(name string) string {
	// Remove special characters, keep alphanumeric and underscore
	result := ""
	for _, ch := range name {
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '_' {
			result += string(ch)
		} else if ch == ' ' || ch == '-' {
			result += "_"
		}
	}
	return result
}
