import * as grpc from '@grpc/grpc-js';
import * as protoLoader from '@grpc/proto-loader';
import { ReflectionService } from '@grpc/reflection';
import { serviceRegistry } from './service-registry';
import { createDynamicServiceImplementation } from './dynamic-service';
import type { ServiceInfo } from './types';

/**
 * Dynamic gRPC Server
 * Registers services at runtime based on proto files
 */
export class DynamicGRPCServer {
  private server: grpc.Server;
  private port: number;
  private packageDefinitions: Map<string, protoLoader.PackageDefinition> = new Map();
  private reflectionService: ReflectionService | null = null;

  constructor(port: number = 50051) {
    this.port = port;
    this.server = new grpc.Server();
  }

  /**
   * Register a service dynamically from proto file
   * This is the KEY function - works in JavaScript but not in Go!
   */
  async registerService(serviceInfo: ServiceInfo): Promise<void> {
    try {
      console.log(`📝 Registering service: ${serviceInfo.name}`);
      console.log(`   Proto file: ${serviceInfo.protoFile}`);
      console.log(`   Object definition ID: ${serviceInfo.objectDefinitionId}`);

      // Load proto file at runtime (resolve to absolute path)
      const absoluteProtoPath = serviceInfo.protoFile.startsWith('/')
        ? serviceInfo.protoFile
        : require('path').resolve(serviceInfo.protoFile);

      const packageDefinition = protoLoader.loadSync(absoluteProtoPath, {
        keepCase: true,
        longs: String,
        enums: String,
        defaults: true,
        oneofs: true,
        includeDirs: [
          require('path').dirname(absoluteProtoPath),
          require('path').resolve('proto'), // For google/protobuf/* imports
        ],
      });

      const protoDescriptor = grpc.loadPackageDefinition(packageDefinition);

      // Navigate to service (e.g., aksara.rmdb.v1.RmdbService)
      const serviceClass = this.getServiceClass(protoDescriptor, serviceInfo);

      if (!serviceClass) {
        throw new Error(`Service class not found in proto: ${serviceInfo.fullServiceName}`);
      }

      // Create dynamic implementation using Proxy magic!
      const implementation = createDynamicServiceImplementation(serviceInfo.objectDefinitionId);

      // THIS IS THE KEY: addService works at runtime in JavaScript!
      // Go cannot do this because it requires compile-time types
      this.server.addService(serviceClass.service, implementation);

      // Store PackageDefinition for reflection
      this.packageDefinitions.set(serviceInfo.name, packageDefinition);

      // Rebuild reflection service with all registered services
      this.updateReflectionService();

      console.log(`✅ Service registered: ${serviceInfo.name}`);
    } catch (error: any) {
      console.error(`❌ Failed to register service ${serviceInfo.name}:`, error.message);
      throw error;
    }
  }

  /**
   * Navigate proto descriptor to find service class
   */
  private getServiceClass(protoDescriptor: any, serviceInfo: ServiceInfo): any {
    // Parse package name (e.g., "aksara.rmdb.v1")
    const packageName = serviceInfo.protoPackage || this.extractPackageName(serviceInfo);
    const parts = packageName.split('.');

    // Navigate through package structure
    let current = protoDescriptor;
    for (const part of parts) {
      current = current[part];
      if (!current) {
        throw new Error(`Package part not found: ${part} in ${packageName}`);
      }
    }

    // Get service class (e.g., RmdbService)
    const serviceClass = current[serviceInfo.name];
    if (!serviceClass) {
      throw new Error(`Service not found: ${serviceInfo.name} in package ${packageName}`);
    }

    return serviceClass;
  }

  /**
   * Extract package name from proto file
   */
  private extractPackageName(serviceInfo: ServiceInfo): string {
    // If fullServiceName exists, extract package
    if (serviceInfo.fullServiceName) {
      const parts = serviceInfo.fullServiceName.split('.');
      parts.pop(); // Remove service name
      return parts.join('.');
    }

    // Default fallback
    return 'aksara.default.v1';
  }

  /**
   * Load services from registry and register them
   */
  async loadServicesFromRegistry(): Promise<void> {
    const services = serviceRegistry.getAll().filter((s) => s.status === 'active');

    console.log(`📥 Loading ${services.length} services from registry...`);

    for (const service of services) {
      try {
        await this.registerService(service);
      } catch (error) {
        console.error(`Failed to load service ${service.name}:`, error);
        // Continue with other services
      }
    }
  }

  /**
   * Update reflection service with all registered proto definitions
   * This allows grpcurl to discover services without explicit .proto files
   */
  private updateReflectionService(): void {
    // Load google protobuf well-known types
    const googleProtoPath = require('path').resolve('proto');
    const timestampPkg = protoLoader.loadSync('google/protobuf/timestamp.proto', {
      keepCase: true,
      includeDirs: [googleProtoPath],
    });
    const structPkg = protoLoader.loadSync('google/protobuf/struct.proto', {
      keepCase: true,
      includeDirs: [googleProtoPath],
    });

    console.log('  📦 Loaded google.protobuf types:', Object.keys(timestampPkg));

    // Merge all PackageDefinitions into one
    const mergedPackageDef: protoLoader.PackageDefinition = {
      ...timestampPkg,
      ...structPkg,
    };

    for (const [serviceName, pkgDef] of this.packageDefinitions.entries()) {
      Object.assign(mergedPackageDef, pkgDef);
      console.log(`  🔍 Added ${serviceName} to reflection`);
    }

    // Create new reflection service with merged definitions
    this.reflectionService = new ReflectionService(mergedPackageDef);
    console.log(`✓ Reflection service updated with ${this.packageDefinitions.size} service(s)`);
  }

  /**
   * Start the gRPC server
   */
  async start(): Promise<void> {
    return new Promise((resolve, reject) => {
      // Add reflection service if we have registered services
      if (this.reflectionService) {
        this.reflectionService.addToServer(this.server);
        console.log('✓ gRPC reflection enabled');
      }

      // Bind and start
      this.server.bindAsync(
        `0.0.0.0:${this.port}`,
        grpc.ServerCredentials.createInsecure(),
        (error, port) => {
          if (error) {
            reject(error);
            return;
          }

          console.log(`🚀 gRPC server listening on port ${port}`);
          resolve();
        }
      );
    });
  }

  /**
   * Stop the server
   */
  async stop(): Promise<void> {
    return new Promise((resolve) => {
      this.server.tryShutdown(() => {
        console.log('🛑 gRPC server stopped');
        resolve();
      });
    });
  }

  /**
   * Get the server instance (for adding more services)
   */
  getServer(): grpc.Server {
    return this.server;
  }
}
