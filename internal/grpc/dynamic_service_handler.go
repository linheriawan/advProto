package grpc

import (
	"context"
	"fmt"
	"log"
	"strings"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/dynamicpb"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/linheriawan/aksara-advproto/internal/database"
)

// DynamicServiceHandler handles calls to dynamically published services
type DynamicServiceHandler struct {
	serviceRegistry *ServiceRegistry
}

// NewDynamicServiceHandler creates a new dynamic service handler
func NewDynamicServiceHandler(registry *ServiceRegistry) *DynamicServiceHandler {
	return &DynamicServiceHandler{
		serviceRegistry: registry,
	}
}

// UnknownServiceHandler is a gRPC StreamHandler that handles unknown services
func (h *DynamicServiceHandler) UnknownServiceHandler(srv interface{}, stream grpc.ServerStream) error {
	method, ok := grpc.Method(stream.Context())
	if !ok {
		return status.Error(codes.Internal, "failed to get method from context")
	}

	log.Printf("🔍 Dynamic service call: %s", method)

	// Parse method: /ServiceName/MethodName
	parts := strings.Split(method, "/")
	if len(parts) != 3 {
		return status.Errorf(codes.InvalidArgument, "invalid method format: %s", method)
	}

	fullServiceName := parts[1] // e.g., aksara.rmdb_kategori_dan_taksonomi_risiko.v1.RmdbKategoriDanTaksonomiRisikoService
	methodName := parts[2]

	// Extract simple service name from fully qualified name
	// e.g., "aksara.rmdb_kategori_dan_taksonomi_risiko.v1.RmdbKategoriDanTaksonomiRisikoService" -> "RmdbKategoriDanTaksonomiRisikoService"
	serviceNameParts := strings.Split(fullServiceName, ".")
	simpleServiceName := serviceNameParts[len(serviceNameParts)-1]

	log.Printf("🔍 Looking for service: %s (from full: %s)", simpleServiceName, fullServiceName)

	// Check if service is registered (try multiple matching strategies)
	h.serviceRegistry.mu.RLock()
	var serviceInfo *ServiceInfo
	var exists bool

	// Try simple name first (exact match)
	serviceInfo, exists = h.serviceRegistry.services[simpleServiceName]
	if !exists {
		// Try full name (exact match)
		serviceInfo, exists = h.serviceRegistry.services[fullServiceName]
	}
	if !exists {
		// Try fuzzy matching with multiple strategies
		for regName, svc := range h.serviceRegistry.services {
			// Strategy 1: Case-insensitive exact match
			if strings.EqualFold(regName, simpleServiceName) {
				serviceInfo = svc
				exists = true
				log.Printf("✓ Found service by case-insensitive match: %s -> %s", regName, simpleServiceName)
				break
			}

			// Strategy 2: Normalize both names and compare
			normalizedReg := normalizeServiceName(regName)
			normalizedSimple := normalizeServiceName(simpleServiceName)
			if normalizedReg == normalizedSimple {
				serviceInfo = svc
				exists = true
				log.Printf("✓ Found service by normalized match: %s -> %s", regName, simpleServiceName)
				break
			}

			// Strategy 3: Try converting registry name to PascalCase
			if toPascalCase(regName) == simpleServiceName {
				serviceInfo = svc
				exists = true
				log.Printf("✓ Found service by PascalCase match: %s -> %s", regName, simpleServiceName)
				break
			}
		}
	}
	h.serviceRegistry.mu.RUnlock()

	if !exists {
		// Log all registered service names for debugging
		h.serviceRegistry.mu.RLock()
		registeredNames := make([]string, 0, len(h.serviceRegistry.services))
		for name := range h.serviceRegistry.services {
			registeredNames = append(registeredNames, name)
		}
		h.serviceRegistry.mu.RUnlock()

		log.Printf("❌ Service not found. Looking for: %s. Registered services: %v", simpleServiceName, registeredNames)
		return status.Errorf(codes.NotFound, "service %s not found (tried: %s, %s). Registered: %v",
			fullServiceName, simpleServiceName, fullServiceName, registeredNames)
	}

	// Route to appropriate handler based on method name
	return h.handleDynamicMethod(stream.Context(), simpleServiceName, methodName, serviceInfo, stream)
}

// normalizeServiceName converts service name to lowercase without underscores or special chars
// e.g., "RMDB_kategori_dan_taksonomi_risikoService" -> "rmdbkategoridantaksonomirisikoservice"
func normalizeServiceName(s string) string {
	// Remove underscores and convert to lowercase
	normalized := strings.ReplaceAll(s, "_", "")
	normalized = strings.ReplaceAll(normalized, "-", "")
	normalized = strings.ToLower(normalized)
	return normalized
}

// toPascalCase converts a string to PascalCase
// e.g., "RMDB_kategori_dan_taksonomi_risikoService" -> "RmdbKategoriDanTaksonomiRisikoService"
func toPascalCase(s string) string {
	// Split by underscore
	parts := strings.Split(s, "_")
	result := ""
	for _, part := range parts {
		if len(part) > 0 {
			// Capitalize first letter, lowercase rest
			result += strings.ToUpper(string(part[0])) + strings.ToLower(part[1:])
		}
	}
	return result
}

// handleDynamicMethod routes to the appropriate CRUD operation
func (h *DynamicServiceHandler) handleDynamicMethod(
	ctx context.Context,
	serviceName string,
	methodName string,
	serviceInfo *ServiceInfo,
	stream grpc.ServerStream,
) error {
	// Determine operation from method name
	if strings.HasPrefix(methodName, "Get") && !strings.HasPrefix(methodName, "GetAll") {
		return h.handleGet(ctx, serviceInfo, stream)
	} else if strings.HasPrefix(methodName, "List") {
		return h.handleList(ctx, serviceInfo, stream)
	} else if strings.HasPrefix(methodName, "Create") {
		return h.handleCreate(ctx, serviceInfo, stream)
	} else if strings.HasPrefix(methodName, "Update") {
		return h.handleUpdate(ctx, serviceInfo, stream)
	} else if strings.HasPrefix(methodName, "Delete") {
		return h.handleDelete(ctx, serviceInfo, stream)
	}

	return status.Errorf(codes.Unimplemented, "method %s not implemented", methodName)
}

// handleGet handles Get operations
func (h *DynamicServiceHandler) handleGet(
	ctx context.Context,
	serviceInfo *ServiceInfo,
	stream grpc.ServerStream,
) error {
	// Receive request - accept any protobuf message and convert to map
	var reqData *dynamicpb.Message
	reqStruct := &structpb.Struct{}

	// Try to receive as Struct first (for generic clients)
	if err := stream.RecvMsg(reqStruct); err != nil {
		// If that fails, the message is typed - we'll get its JSON representation
		// For now, return a helpful error
		return status.Errorf(codes.Unimplemented,
			"This service currently only accepts google.protobuf.Struct format. "+
			"Use REST API or wait for Phase 5.5 (typed message support). Error: %v", err)
	}

	reqMap := reqStruct.AsMap()
	idStr, ok := reqMap["id"].(string)
	if !ok {
		return status.Error(codes.InvalidArgument, "id field is required")
	}

	log.Printf("📥 Get request - ObjectID: %s, ID: %s", serviceInfo.ObjectDefinitionID, idStr)

	// Get object definition from MongoDB
	objectDef, err := h.getObjectDefinition(ctx, serviceInfo.ObjectDefinitionID)
	if err != nil {
		return status.Errorf(codes.Internal, "failed to get object definition: %v", err)
	}

	// Query the actual datasource
	result, err := h.queryDatasource(ctx, objectDef, "get", map[string]interface{}{"id": idStr})
	if err != nil {
		return status.Errorf(codes.Internal, "failed to query datasource: %v", err)
	}

	if result == nil {
		return status.Error(codes.NotFound, "record not found")
	}

	// Build response
	resultMap, ok := result.(map[string]interface{})
	if !ok {
		return status.Error(codes.Internal, "invalid result format from datasource")
	}

	dataStruct, err := structpb.NewStruct(resultMap)
	if err != nil {
		return status.Errorf(codes.Internal, "failed to create response: %v", err)
	}

	response := &structpb.Struct{
		Fields: map[string]*structpb.Value{
			"data": structpb.NewStructValue(dataStruct),
		},
	}

	// Send response
	if err := stream.SendMsg(response); err != nil {
		return status.Errorf(codes.Internal, "failed to send response: %v", err)
	}

	return nil
}

// handleList handles List operations
func (h *DynamicServiceHandler) handleList(
	ctx context.Context,
	serviceInfo *ServiceInfo,
	stream grpc.ServerStream,
) error {
	// Receive request
	reqStruct := &structpb.Struct{}
	if err := stream.RecvMsg(reqStruct); err != nil {
		return status.Errorf(codes.Unimplemented,
			"This service currently only accepts google.protobuf.Struct format. "+
				"Use REST API or wait for Phase 5.5 (typed message support). Error: %v", err)
	}

	reqMap := reqStruct.AsMap()
	page, _ := reqMap["page"].(float64)
	pageSize, _ := reqMap["page_size"].(float64)

	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 10
	}
	if pageSize > 100 {
		pageSize = 100
	}

	log.Printf("📥 List request - ObjectID: %s, Page: %.0f, PageSize: %.0f", serviceInfo.ObjectDefinitionID, page, pageSize)

	// Get object definition from MongoDB
	objectDef, err := h.getObjectDefinition(ctx, serviceInfo.ObjectDefinitionID)
	if err != nil {
		return status.Errorf(codes.Internal, "failed to get object definition: %v", err)
	}

	// Query the actual datasource
	results, err := h.queryDatasource(ctx, objectDef, "list", map[string]interface{}{
		"page":      int(page),
		"page_size": int(pageSize),
	})
	if err != nil {
		return status.Errorf(codes.Internal, "failed to query datasource: %v", err)
	}

	// Build response
	items := []interface{}{}
	if resultsSlice, ok := results.([]interface{}); ok {
		items = resultsSlice
	}

	itemStructs := make([]*structpb.Value, len(items))
	for i, item := range items {
		if itemMap, ok := item.(map[string]interface{}); ok {
			itemStruct, _ := structpb.NewStruct(itemMap)
			itemStructs[i] = structpb.NewStructValue(itemStruct)
		}
	}

	response := &structpb.Struct{
		Fields: map[string]*structpb.Value{
			"items": structpb.NewListValue(&structpb.ListValue{Values: itemStructs}),
			"pagination": structpb.NewStructValue(&structpb.Struct{
				Fields: map[string]*structpb.Value{
					"page":        structpb.NewNumberValue(page),
					"page_size":   structpb.NewNumberValue(pageSize),
					"total_items": structpb.NewNumberValue(0), // TODO: Count
					"total_pages": structpb.NewNumberValue(0),
					"has_next":    structpb.NewBoolValue(false),
					"has_prev":    structpb.NewBoolValue(page > 1),
				},
			}),
		},
	}

	// Send response
	if err := stream.SendMsg(response); err != nil {
		return status.Errorf(codes.Internal, "failed to send response: %v", err)
	}

	return nil
}

// handleCreate handles Create operations
func (h *DynamicServiceHandler) handleCreate(
	ctx context.Context,
	serviceInfo *ServiceInfo,
	stream grpc.ServerStream,
) error {
	return status.Error(codes.Unimplemented, "Create not implemented yet")
}

// handleUpdate handles Update operations
func (h *DynamicServiceHandler) handleUpdate(
	ctx context.Context,
	serviceInfo *ServiceInfo,
	stream grpc.ServerStream,
) error {
	return status.Error(codes.Unimplemented, "Update not implemented yet")
}

// handleDelete handles Delete operations
func (h *DynamicServiceHandler) handleDelete(
	ctx context.Context,
	serviceInfo *ServiceInfo,
	stream grpc.ServerStream,
) error {
	return status.Error(codes.Unimplemented, "Delete not implemented yet")
}

// getObjectDefinition retrieves object definition from MongoDB
func (h *DynamicServiceHandler) getObjectDefinition(ctx context.Context, objectID string) (map[string]interface{}, error) {
	db := database.GetDatabase()
	collection := db.Collection("object_definitions")

	oid, err := primitive.ObjectIDFromHex(objectID)
	if err != nil {
		return nil, fmt.Errorf("invalid object ID: %w", err)
	}

	var objectDef bson.M
	if err := collection.FindOne(ctx, bson.M{"_id": oid}).Decode(&objectDef); err != nil {
		return nil, fmt.Errorf("object definition not found: %w", err)
	}

	// Convert to map[string]interface{}
	result := make(map[string]interface{})
	bsonBytes, _ := bson.Marshal(objectDef)
	bson.Unmarshal(bsonBytes, &result)

	return result, nil
}

// queryDatasource queries the actual datasource (MySQL/PostgreSQL/etc)
func (h *DynamicServiceHandler) queryDatasource(
	ctx context.Context,
	objectDef map[string]interface{},
	operation string,
	params map[string]interface{},
) (interface{}, error) {
	// TODO Phase 5.3: Implement actual datasource querying
	// For now, return mock data
	log.Printf("⚠️  queryDatasource not implemented - returning mock data")

	if operation == "list" {
		return []interface{}{
			map[string]interface{}{
				"id":             "1",
				"kategori_name":  "Mock Data",
				"description":    "This is mock data - datasource querying not implemented yet",
			},
		}, nil
	}

	return map[string]interface{}{
		"id":            params["id"],
		"kategori_name": "Mock Data",
		"description":   "This is mock data - datasource querying not implemented yet",
	}, nil
}
