import { getDatabase } from './database';
import type { ServiceInfo } from './types';

/**
 * Service Registry - Manages published gRPC services
 * - In-memory for fast lookups
 * - Persisted to MongoDB for durability across restarts
 */
export class ServiceRegistry {
  private services: Map<string, ServiceInfo> = new Map();
  private collectionName = 'grpc_services';

  /**
   * Register a new service
   */
  async register(serviceInfo: ServiceInfo): Promise<void> {
    this.services.set(serviceInfo.name, serviceInfo);

    // Persist to MongoDB
    try {
      const db = getDatabase();
      const collection = db.collection(this.collectionName);

      await collection.updateOne(
        { name: serviceInfo.name },
        {
          $set: {
            ...serviceInfo,
            updatedAt: new Date(),
          },
          $setOnInsert: {
            createdAt: new Date(),
          },
        },
        { upsert: true }
      );

      console.log(`✅ Service registered: ${serviceInfo.name}`);
    } catch (error) {
      console.error(`Failed to persist service to MongoDB:`, error);
      // Don't throw - service is still registered in-memory
    }
  }

  /**
   * Get service by name
   */
  get(serviceName: string): ServiceInfo | undefined {
    return this.services.get(serviceName);
  }

  /**
   * Get all services
   */
  getAll(): ServiceInfo[] {
    return Array.from(this.services.values());
  }

  /**
   * Check if service exists
   */
  has(serviceName: string): boolean {
    return this.services.has(serviceName);
  }

  /**
   * Unregister a service
   */
  async unregister(serviceName: string): Promise<boolean> {
    const service = this.services.get(serviceName);
    if (!service) {
      return false;
    }

    // Mark as inactive
    service.status = 'inactive';
    this.services.set(serviceName, service);

    // Update in MongoDB
    try {
      const db = getDatabase();
      const collection = db.collection(this.collectionName);

      await collection.updateOne(
        { name: serviceName },
        {
          $set: {
            status: 'inactive',
            updatedAt: new Date(),
          },
        }
      );

      console.log(`🗑️  Service unregistered: ${serviceName}`);
      return true;
    } catch (error) {
      console.error(`Failed to unregister service in MongoDB:`, error);
      return false;
    }
  }

  /**
   * Load services from MongoDB on startup
   */
  async loadFromDatabase(): Promise<void> {
    try {
      const db = getDatabase();
      const collection = db.collection(this.collectionName);

      const services = await collection.find<ServiceInfo>({
        status: 'active',
      }).toArray();

      for (const service of services) {
        this.services.set(service.name, service);
      }

      console.log(`📥 Loaded ${services.length} services from MongoDB`);
    } catch (error) {
      console.error('Failed to load services from MongoDB:', error);
      // Continue anyway - will start with empty registry
    }
  }

  /**
   * Clear all services (for testing)
   */
  clear(): void {
    this.services.clear();
  }
}

// Singleton instance
export const serviceRegistry = new ServiceRegistry();
