#!/usr/bin/env bun

import { connectDatabase } from './database';
import { serviceRegistry } from './service-registry';
import { DynamicGRPCServer } from './grpc-server';
import { ProtoAPI } from './proto-api';

/**
 * advProto Server - Bun Implementation
 * Dynamic gRPC service server with runtime service registration
 */

const HTTP_PORT = parseInt(process.env.SERVER_PORT || '8080');
const GRPC_PORT = parseInt(process.env.GRPC_PORT || '50051');
const DEV_MODE = process.env.DEV_MODE_NO_AUTH === 'true';

console.log('🚀 Starting advProto server (Bun implementation)...');
console.log(`   HTTP Port: ${HTTP_PORT}`);
console.log(`   gRPC Port: ${GRPC_PORT}`);
if (DEV_MODE) {
  console.log('   ⚠️  DEV_MODE_NO_AUTH enabled - authentication disabled');
}

async function main() {
  try {
    // 1. Connect to MongoDB
    await connectDatabase();

    // 2. Load services from MongoDB
    await serviceRegistry.loadFromDatabase();

    // 3. Start gRPC server
    const grpcServer = new DynamicGRPCServer(GRPC_PORT);

    // Load existing services
    await grpcServer.loadServicesFromRegistry();

    // Start listening
    await grpcServer.start();

    // 4. Start HTTP API server
    const protoAPI = new ProtoAPI(grpcServer);

    const httpServer = Bun.serve({
      port: HTTP_PORT,
      async fetch(req) {
        const url = new URL(req.url);

        // CORS headers
        const headers = {
          'Access-Control-Allow-Origin': process.env.FRONTEND_URL || 'http://localhost:3000',
          'Access-Control-Allow-Methods': 'GET, POST, PUT, DELETE, OPTIONS',
          'Access-Control-Allow-Headers': 'Content-Type, Authorization',
        };

        // Handle OPTIONS preflight
        if (req.method === 'OPTIONS') {
          return new Response(null, { headers });
        }

        // Health check
        if (url.pathname === '/health') {
          return await protoAPI.handleHealth(req);
        }

        // Proto publishing API
        if (url.pathname === '/api/grpc/publish' && req.method === 'POST') {
          const response = await protoAPI.handlePublish(req);
          // Add CORS headers to response
          Object.entries(headers).forEach(([key, value]) => {
            response.headers.set(key, value);
          });
          return response;
        }

        // List services
        if (url.pathname === '/api/grpc/services' && req.method === 'GET') {
          const response = await protoAPI.handleListServices(req);
          Object.entries(headers).forEach(([key, value]) => {
            response.headers.set(key, value);
          });
          return response;
        }

        // Delete service
        if (url.pathname.startsWith('/api/grpc/services/') && req.method === 'DELETE') {
          const serviceName = url.pathname.split('/').pop();
          if (!serviceName) {
            return Response.json({ error: 'Service name required' }, { status: 400 });
          }
          const response = await protoAPI.handleDeleteService(serviceName);
          Object.entries(headers).forEach(([key, value]) => {
            response.headers.set(key, value);
          });
          return response;
        }

        // 404
        return Response.json({ error: 'Not found' }, { status: 404 });
      },
    });

    console.log(`✅ HTTP server listening on http://localhost:${httpServer.port}`);
    console.log('');
    console.log('📋 Available endpoints:');
    console.log(`   GET  http://localhost:${HTTP_PORT}/health`);
    console.log(`   GET  http://localhost:${HTTP_PORT}/api/grpc/services`);
    console.log(`   POST http://localhost:${HTTP_PORT}/api/grpc/publish`);
    console.log(`   DEL  http://localhost:${HTTP_PORT}/api/grpc/services/:name`);
    console.log('');
    console.log('🎯 Server ready!');
  } catch (error) {
    console.error('❌ Failed to start server:', error);
    process.exit(1);
  }
}

// Start the server
main();
