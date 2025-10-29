import { serviceRegistry } from './service-registry';
import type { DynamicGRPCServer } from './grpc-server';
import type { PublishRequest, PublishResponse, ServiceInfo } from './types';
import { mkdir, writeFile } from 'fs/promises';
import { existsSync } from 'fs';
import path from 'path';

/**
 * HTTP API handlers for proto publishing
 */
export class ProtoAPI {
  private grpcServer: DynamicGRPCServer;
  private protoDir: string;

  constructor(grpcServer: DynamicGRPCServer, protoDir: string = './proto/generated') {
    this.grpcServer = grpcServer;
    this.protoDir = protoDir;
  }

  /**
   * Handle POST /api/grpc/publish
   */
  async handlePublish(req: Request): Promise<Response> {
    try {
      const body = (await req.json()) as PublishRequest;

      // Validate request
      if (!body.object_definition_id || !body.proto_content || !body.service_name) {
        return Response.json(
          {
            success: false,
            error: 'Missing required fields: object_definition_id, proto_content, service_name',
          },
          { status: 400 }
        );
      }

      console.log(`📥 Received proto publish request for service: ${body.service_name}`);

      // Save proto file
      const protoFilePath = await this.saveProtoFile(body.service_name, body.proto_content);
      console.log(`✓ Proto file saved to: ${protoFilePath}`);

      // Extract package name from proto content
      const protoPackage = this.extractPackageName(body.proto_content);
      const fullServiceName = protoPackage ? `${protoPackage}.${body.service_name}` : body.service_name;

      // Create service info
      const serviceInfo: ServiceInfo = {
        name: body.service_name,
        objectDefinitionId: body.object_definition_id,
        status: 'active',
        endpoint: 'localhost:50051',
        protoFile: protoFilePath,
        protoPackage,
        fullServiceName,
        publishedAt: new Date(),
      };

      // Register in registry (persists to MongoDB)
      await serviceRegistry.register(serviceInfo);

      // Register with gRPC server (THIS IS THE KEY - works at runtime!)
      await this.grpcServer.registerService(serviceInfo);

      console.log(`✅ Service ${body.service_name} published successfully`);

      const response: PublishResponse = {
        success: true,
        service_url: `localhost:50051`,
      };

      return Response.json(response);
    } catch (error: any) {
      console.error('❌ Failed to publish service:', error);

      const response: PublishResponse = {
        success: false,
        error: error.message || 'Internal server error',
      };

      return Response.json(response, { status: 500 });
    }
  }

  /**
   * Handle GET /api/grpc/services
   */
  async handleListServices(_req: Request): Promise<Response> {
    const services = serviceRegistry.getAll();

    return Response.json({
      services: services.map((s) => ({
        name: s.name,
        object_definition_id: s.objectDefinitionId,
        status: s.status,
        endpoint: s.endpoint,
        proto_file: s.protoFile,
        proto_package: s.protoPackage,
        full_service_name: s.fullServiceName,
        published_at: s.publishedAt,
        error: s.error,
      })),
    });
  }

  /**
   * Handle DELETE /api/grpc/services/:serviceName
   */
  async handleDeleteService(serviceName: string): Promise<Response> {
    const success = await serviceRegistry.unregister(serviceName);

    if (!success) {
      return Response.json(
        {
          success: false,
          error: 'Service not found',
        },
        { status: 404 }
      );
    }

    // Note: We don't remove from gRPC server as that would require restart
    // The service will be marked as inactive and won't be loaded on next restart

    return Response.json({ success: true });
  }

  /**
   * Handle GET /health
   */
  async handleHealth(_req: Request): Promise<Response> {
    return Response.json({
      status: 'healthy',
      service: 'advProto',
      timestamp: new Date().toISOString(),
      services_count: serviceRegistry.getAll().length,
    });
  }

  /**
   * Save proto file to disk
   */
  private async saveProtoFile(serviceName: string, protoContent: string): Promise<string> {
    // Ensure proto directory exists (use absolute path)
    const absoluteProtoDir = path.resolve(this.protoDir);

    if (!existsSync(absoluteProtoDir)) {
      await mkdir(absoluteProtoDir, { recursive: true });
    }

    // Sanitize filename
    const filename = this.sanitizeFilename(serviceName) + '.proto';
    const filePath = path.join(absoluteProtoDir, filename);

    // Write file
    await writeFile(filePath, protoContent);

    return filePath;
  }

  /**
   * Sanitize filename
   */
  private sanitizeFilename(name: string): string {
    return name.replace(/[^a-zA-Z0-9_-]/g, '_');
  }

  /**
   * Extract package name from proto content
   */
  private extractPackageName(protoContent: string): string | undefined {
    const match = protoContent.match(/package\s+([\w.]+)\s*;/);
    return match ? match[1] : undefined;
  }
}
