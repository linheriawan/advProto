package grpc

import (
	"context"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/linheriawan/aksara-advproto/internal/database"
	pb "github.com/linheriawan/aksara-advproto/proto"
)

// ObjectServiceServer implements the gRPC ObjectService
type ObjectServiceServer struct {
	pb.UnimplementedObjectServiceServer
	db *mongo.Database
}

// NewObjectServiceServer creates a new ObjectService server
func NewObjectServiceServer() *ObjectServiceServer {
	return &ObjectServiceServer{
		db: database.GetDatabase(),
	}
}

// CreateObject creates a new object instance
func (s *ObjectServiceServer) CreateObject(ctx context.Context, req *pb.CreateObjectRequest) (*pb.CreateObjectResponse, error) {
	if req.ObjectDefinitionId == "" {
		return nil, status.Error(codes.InvalidArgument, "object_definition_id is required")
	}

	if req.Data == nil {
		return nil, status.Error(codes.InvalidArgument, "data is required")
	}

	// Convert protobuf Struct to bson.M
	dataMap, err := structToMap(req.Data)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid data structure: %v", err)
	}

	// Prepare document
	now := time.Now()
	userId := getUserIdFromContext(ctx)

	document := bson.M{
		"objectDefinitionId": req.ObjectDefinitionId,
		"data":               dataMap,
		"createdAt":          now,
		"updatedAt":          now,
		"createdBy":          userId,
		"updatedBy":          userId,
		"deleted":            false,
	}

	// TODO: If req.Validate is true, validate against object definition
	// TODO: If req.Transform is true, apply transformations

	// Insert into collection
	collectionName := fmt.Sprintf("objects_%s", req.ObjectDefinitionId)
	collection := s.db.Collection(collectionName)

	result, err := collection.InsertOne(ctx, document)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to create object: %v", err)
	}

	// Retrieve created object
	insertedId := result.InsertedID.(primitive.ObjectID)
	var createdDoc bson.M
	if err := collection.FindOne(ctx, bson.M{"_id": insertedId}).Decode(&createdDoc); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to retrieve created object: %v", err)
	}

	// Convert to ObjectData
	objectData, err := bsonToObjectData(createdDoc, req.ObjectDefinitionId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to convert object data: %v", err)
	}

	return &pb.CreateObjectResponse{
		Object:           objectData,
		ValidationErrors: nil, // TODO: Add validation
	}, nil
}

// GetObject retrieves an object instance by ID
func (s *ObjectServiceServer) GetObject(ctx context.Context, req *pb.GetObjectRequest) (*pb.GetObjectResponse, error) {
	if req.ObjectDefinitionId == "" {
		return nil, status.Error(codes.InvalidArgument, "object_definition_id is required")
	}

	if req.Id == "" {
		return nil, status.Error(codes.InvalidArgument, "id is required")
	}

	objectId, err := primitive.ObjectIDFromHex(req.Id)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid object id: %v", err)
	}

	// Build query
	query := bson.M{"_id": objectId}
	if !req.IncludeDeleted {
		query["deleted"] = bson.M{"$ne": true}
	}

	// Find object
	collectionName := fmt.Sprintf("objects_%s", req.ObjectDefinitionId)
	collection := s.db.Collection(collectionName)

	var doc bson.M
	if err := collection.FindOne(ctx, query).Decode(&doc); err != nil {
		if err == mongo.ErrNoDocuments {
			return nil, status.Error(codes.NotFound, "object not found")
		}
		return nil, status.Errorf(codes.Internal, "failed to retrieve object: %v", err)
	}

	// Convert to ObjectData
	objectData, err := bsonToObjectData(doc, req.ObjectDefinitionId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to convert object data: %v", err)
	}

	return &pb.GetObjectResponse{
		Object: objectData,
	}, nil
}

// ListObjects lists object instances with filtering and pagination
func (s *ObjectServiceServer) ListObjects(ctx context.Context, req *pb.ListObjectsRequest) (*pb.ListObjectsResponse, error) {
	if req.ObjectDefinitionId == "" {
		return nil, status.Error(codes.InvalidArgument, "object_definition_id is required")
	}

	// Set defaults
	page := req.Page
	if page < 1 {
		page = 1
	}
	pageSize := req.PageSize
	if pageSize < 1 {
		pageSize = 10
	}
	if pageSize > 100 {
		pageSize = 100 // Max page size
	}

	// Build query
	query := bson.M{}
	if !req.IncludeDeleted {
		query["deleted"] = bson.M{"$ne": true}
	}

	// Apply filters
	if req.Filters != nil {
		filtersMap, err := structToMap(req.Filters)
		if err == nil {
			for k, v := range filtersMap {
				query[fmt.Sprintf("data.%s", k)] = v
			}
		}
	}

	// Build sort
	sortOpts := bson.D{}
	if len(req.Sort) > 0 {
		for _, sortField := range req.Sort {
			if len(sortField) > 0 && sortField[0] == '-' {
				sortOpts = append(sortOpts, bson.E{Key: sortField[1:], Value: -1})
			} else {
				sortOpts = append(sortOpts, bson.E{Key: sortField, Value: 1})
			}
		}
	} else {
		sortOpts = append(sortOpts, bson.E{Key: "createdAt", Value: -1})
	}

	// Count total
	collectionName := fmt.Sprintf("objects_%s", req.ObjectDefinitionId)
	collection := s.db.Collection(collectionName)

	total, err := collection.CountDocuments(ctx, query)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to count objects: %v", err)
	}

	// Calculate pagination
	skip := (page - 1) * pageSize
	totalPages := int32((total + int64(pageSize) - 1) / int64(pageSize))

	// Find documents
	findOptions := options.Find().
		SetSort(sortOpts).
		SetSkip(int64(skip)).
		SetLimit(int64(pageSize))

	cursor, err := collection.Find(ctx, query, findOptions)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to query objects: %v", err)
	}
	defer cursor.Close(ctx)

	// Convert results
	var objects []*pb.ObjectData
	for cursor.Next(ctx) {
		var doc bson.M
		if err := cursor.Decode(&doc); err != nil {
			continue
		}

		objectData, err := bsonToObjectData(doc, req.ObjectDefinitionId)
		if err != nil {
			continue
		}

		objects = append(objects, objectData)
	}

	return &pb.ListObjectsResponse{
		Objects: objects,
		Pagination: &pb.PaginationInfo{
			Page:       page,
			PageSize:   pageSize,
			TotalItems: int32(total),
			TotalPages: totalPages,
			HasNext:    page < totalPages,
			HasPrev:    page > 1,
		},
	}, nil
}

// UpdateObject updates an object instance
func (s *ObjectServiceServer) UpdateObject(ctx context.Context, req *pb.UpdateObjectRequest) (*pb.UpdateObjectResponse, error) {
	if req.ObjectDefinitionId == "" {
		return nil, status.Error(codes.InvalidArgument, "object_definition_id is required")
	}

	if req.Id == "" {
		return nil, status.Error(codes.InvalidArgument, "id is required")
	}

	if req.Data == nil {
		return nil, status.Error(codes.InvalidArgument, "data is required")
	}

	objectId, err := primitive.ObjectIDFromHex(req.Id)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid object id: %v", err)
	}

	// Convert data
	dataMap, err := structToMap(req.Data)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid data structure: %v", err)
	}

	// TODO: If req.Validate is true, validate
	// TODO: If req.Transform is true, apply transformations

	// Update document
	userId := getUserIdFromContext(ctx)
	update := bson.M{
		"$set": bson.M{
			"data":      dataMap,
			"updatedAt": time.Now(),
			"updatedBy": userId,
		},
	}

	collectionName := fmt.Sprintf("objects_%s", req.ObjectDefinitionId)
	collection := s.db.Collection(collectionName)

	query := bson.M{"_id": objectId, "deleted": bson.M{"$ne": true}}
	opts := options.FindOneAndUpdate().SetReturnDocument(options.After)

	var updatedDoc bson.M
	if err := collection.FindOneAndUpdate(ctx, query, update, opts).Decode(&updatedDoc); err != nil {
		if err == mongo.ErrNoDocuments {
			return nil, status.Error(codes.NotFound, "object not found")
		}
		return nil, status.Errorf(codes.Internal, "failed to update object: %v", err)
	}

	// Convert to ObjectData
	objectData, err := bsonToObjectData(updatedDoc, req.ObjectDefinitionId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to convert object data: %v", err)
	}

	return &pb.UpdateObjectResponse{
		Object:           objectData,
		ValidationErrors: nil, // TODO: Add validation
	}, nil
}

// DeleteObject deletes an object instance (soft delete by default)
func (s *ObjectServiceServer) DeleteObject(ctx context.Context, req *pb.DeleteObjectRequest) (*pb.DeleteObjectResponse, error) {
	if req.ObjectDefinitionId == "" {
		return nil, status.Error(codes.InvalidArgument, "object_definition_id is required")
	}

	if req.Id == "" {
		return nil, status.Error(codes.InvalidArgument, "id is required")
	}

	objectId, err := primitive.ObjectIDFromHex(req.Id)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid object id: %v", err)
	}

	collectionName := fmt.Sprintf("objects_%s", req.ObjectDefinitionId)
	collection := s.db.Collection(collectionName)

	query := bson.M{"_id": objectId, "deleted": bson.M{"$ne": true}}

	if req.HardDelete {
		// Hard delete
		result, err := collection.DeleteOne(ctx, query)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "failed to delete object: %v", err)
		}

		if result.DeletedCount == 0 {
			return nil, status.Error(codes.NotFound, "object not found")
		}

		return &pb.DeleteObjectResponse{
			Success: true,
			Object:  nil,
		}, nil
	}

	// Soft delete
	userId := getUserIdFromContext(ctx)
	update := bson.M{
		"$set": bson.M{
			"deleted":   true,
			"deletedAt": time.Now(),
			"deletedBy": userId,
			"updatedAt": time.Now(),
		},
	}

	opts := options.FindOneAndUpdate().SetReturnDocument(options.After)

	var deletedDoc bson.M
	if err := collection.FindOneAndUpdate(ctx, query, update, opts).Decode(&deletedDoc); err != nil {
		if err == mongo.ErrNoDocuments {
			return nil, status.Error(codes.NotFound, "object not found")
		}
		return nil, status.Errorf(codes.Internal, "failed to delete object: %v", err)
	}

	// Convert to ObjectData
	objectData, err := bsonToObjectData(deletedDoc, req.ObjectDefinitionId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to convert object data: %v", err)
	}

	return &pb.DeleteObjectResponse{
		Success: true,
		Object:  objectData,
	}, nil
}

// BatchCreateObjects creates multiple object instances
func (s *ObjectServiceServer) BatchCreateObjects(ctx context.Context, req *pb.BatchCreateObjectsRequest) (*pb.BatchCreateObjectsResponse, error) {
	if req.ObjectDefinitionId == "" {
		return nil, status.Error(codes.InvalidArgument, "object_definition_id is required")
	}

	if len(req.Objects) == 0 {
		return &pb.BatchCreateObjectsResponse{
			Objects:   []*pb.ObjectData{},
			Errors:    map[int32]*pb.BatchError{},
			Total:     0,
			Succeeded: 0,
			Failed:    0,
		}, nil
	}

	collectionName := fmt.Sprintf("objects_%s", req.ObjectDefinitionId)
	collection := s.db.Collection(collectionName)

	userId := getUserIdFromContext(ctx)
	now := time.Now()

	var documents []interface{}
	for i, objStruct := range req.Objects {
		dataMap, err := structToMap(objStruct)
		if err != nil {
			if req.StopOnError {
				return nil, status.Errorf(codes.InvalidArgument, "invalid data at index %d: %v", i, err)
			}
			continue
		}

		document := bson.M{
			"objectDefinitionId": req.ObjectDefinitionId,
			"data":               dataMap,
			"createdAt":          now,
			"updatedAt":          now,
			"createdBy":          userId,
			"updatedBy":          userId,
			"deleted":            false,
		}

		documents = append(documents, document)
	}

	// Insert all documents
	result, err := collection.InsertMany(ctx, documents)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to insert objects: %v", err)
	}

	// Retrieve inserted objects
	var insertedIds []primitive.ObjectID
	for _, id := range result.InsertedIDs {
		insertedIds = append(insertedIds, id.(primitive.ObjectID))
	}

	cursor, err := collection.Find(ctx, bson.M{"_id": bson.M{"$in": insertedIds}})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to retrieve inserted objects: %v", err)
	}
	defer cursor.Close(ctx)

	var objects []*pb.ObjectData
	for cursor.Next(ctx) {
		var doc bson.M
		if err := cursor.Decode(&doc); err != nil {
			continue
		}

		objectData, err := bsonToObjectData(doc, req.ObjectDefinitionId)
		if err != nil {
			continue
		}

		objects = append(objects, objectData)
	}

	return &pb.BatchCreateObjectsResponse{
		Objects:   objects,
		Errors:    map[int32]*pb.BatchError{},
		Total:     int32(len(req.Objects)),
		Succeeded: int32(len(objects)),
		Failed:    int32(len(req.Objects) - len(objects)),
	}, nil
}

// BatchUpdateObjects updates multiple object instances
func (s *ObjectServiceServer) BatchUpdateObjects(ctx context.Context, req *pb.BatchUpdateObjectsRequest) (*pb.BatchUpdateObjectsResponse, error) {
	if req.ObjectDefinitionId == "" {
		return nil, status.Error(codes.InvalidArgument, "object_definition_id is required")
	}

	if len(req.Updates) == 0 {
		return &pb.BatchUpdateObjectsResponse{
			Objects:   map[string]*pb.ObjectData{},
			Errors:    map[string]*pb.BatchError{},
			Total:     0,
			Succeeded: 0,
			Failed:    0,
		}, nil
	}

	collectionName := fmt.Sprintf("objects_%s", req.ObjectDefinitionId)
	collection := s.db.Collection(collectionName)

	userId := getUserIdFromContext(ctx)
	now := time.Now()

	updatedObjects := make(map[string]*pb.ObjectData)
	errors := make(map[string]*pb.BatchError)

	for id, dataStruct := range req.Updates {
		objectId, err := primitive.ObjectIDFromHex(id)
		if err != nil {
			errors[id] = &pb.BatchError{Message: "invalid object id"}
			if req.StopOnError {
				break
			}
			continue
		}

		dataMap, err := structToMap(dataStruct)
		if err != nil {
			errors[id] = &pb.BatchError{Message: "invalid data structure"}
			if req.StopOnError {
				break
			}
			continue
		}

		update := bson.M{
			"$set": bson.M{
				"data":      dataMap,
				"updatedAt": now,
				"updatedBy": userId,
			},
		}

		query := bson.M{"_id": objectId, "deleted": bson.M{"$ne": true}}
		opts := options.FindOneAndUpdate().SetReturnDocument(options.After)

		var updatedDoc bson.M
		if err := collection.FindOneAndUpdate(ctx, query, update, opts).Decode(&updatedDoc); err != nil {
			errors[id] = &pb.BatchError{Message: err.Error()}
			if req.StopOnError {
				break
			}
			continue
		}

		objectData, err := bsonToObjectData(updatedDoc, req.ObjectDefinitionId)
		if err != nil {
			errors[id] = &pb.BatchError{Message: err.Error()}
			continue
		}

		updatedObjects[id] = objectData
	}

	return &pb.BatchUpdateObjectsResponse{
		Objects:   updatedObjects,
		Errors:    errors,
		Total:     int32(len(req.Updates)),
		Succeeded: int32(len(updatedObjects)),
		Failed:    int32(len(errors)),
	}, nil
}

// Helper functions

func structToMap(s *structpb.Struct) (map[string]interface{}, error) {
	if s == nil {
		return nil, fmt.Errorf("struct is nil")
	}
	return s.AsMap(), nil
}

func bsonToObjectData(doc bson.M, objectDefinitionId string) (*pb.ObjectData, error) {
	id := doc["_id"].(primitive.ObjectID).Hex()

	data, ok := doc["data"].(bson.M)
	if !ok {
		data = bson.M{}
	}

	dataStruct, err := structpb.NewStruct(convertBsonToMap(data))
	if err != nil {
		return nil, err
	}

	objectData := &pb.ObjectData{
		Id:                 id,
		ObjectDefinitionId: objectDefinitionId,
		Data:               dataStruct,
		Deleted:            getBool(doc, "deleted"),
	}

	if createdAt, ok := doc["createdAt"].(primitive.DateTime); ok {
		objectData.CreatedAt = timestamppb.New(createdAt.Time())
	}

	if updatedAt, ok := doc["updatedAt"].(primitive.DateTime); ok {
		objectData.UpdatedAt = timestamppb.New(updatedAt.Time())
	}

	if deletedAt, ok := doc["deletedAt"].(primitive.DateTime); ok {
		objectData.DeletedAt = timestamppb.New(deletedAt.Time())
	}

	if createdBy, ok := doc["createdBy"].(string); ok {
		objectData.CreatedBy = createdBy
	}

	if updatedBy, ok := doc["updatedBy"].(string); ok {
		objectData.UpdatedBy = updatedBy
	}

	if deletedBy, ok := doc["deletedBy"].(string); ok {
		objectData.DeletedBy = deletedBy
	}

	return objectData, nil
}

func convertBsonToMap(m bson.M) map[string]interface{} {
	result := make(map[string]interface{})
	for k, v := range m {
		switch val := v.(type) {
		case bson.M:
			result[k] = convertBsonToMap(val)
		case primitive.A:
			arr := make([]interface{}, len(val))
			for i, item := range val {
				if m, ok := item.(bson.M); ok {
					arr[i] = convertBsonToMap(m)
				} else {
					arr[i] = item
				}
			}
			result[k] = arr
		default:
			result[k] = v
		}
	}
	return result
}

func getBool(m bson.M, key string) bool {
	if v, ok := m[key].(bool); ok {
		return v
	}
	return false
}

func getUserIdFromContext(ctx context.Context) string {
	// TODO: Extract user ID from JWT token in context metadata
	// For now, return a placeholder
	return "system"
}
