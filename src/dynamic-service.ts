import { getDatabase } from './database';
import type { ObjectDefinition, GRPCServiceImplementation } from './types';
import { ObjectId } from 'mongodb';

/**
 * Create dynamic gRPC service implementation using JavaScript Proxy
 * This is the MAGIC that makes dynamic services work in JavaScript/Bun but not in Go!
 *
 * The Proxy intercepts ANY method call and handles it generically.
 */
export function createDynamicServiceImplementation(
  objectDefinitionId: string
): GRPCServiceImplementation {
  const handler = {
    objectDefinitionId,
  };

  // JavaScript Proxy - intercepts ALL property access!
  return new Proxy(handler as any, {
    get(target, methodName: string) {
      // Return a function for ANY method name
      // This works because JavaScript is dynamically typed!
      return async (call: any, callback: (error: Error | null, response?: any) => void) => {
        try {
          console.log(`📞 Handling method: ${methodName}`, {
            objectDefId: target.objectDefinitionId,
            request: call.request,
          });

          // Route based on method name prefix
          if (methodName.startsWith('Get') && !methodName.startsWith('GetAll')) {
            const response = await handleGet(target.objectDefinitionId, call.request);
            callback(null, response);
          } else if (methodName.startsWith('List')) {
            const response = await handleList(target.objectDefinitionId, call.request);
            callback(null, response);
          } else if (methodName.startsWith('Create')) {
            const response = await handleCreate(target.objectDefinitionId, call.request);
            callback(null, response);
          } else if (methodName.startsWith('Update')) {
            const response = await handleUpdate(target.objectDefinitionId, call.request);
            callback(null, response);
          } else if (methodName.startsWith('Delete')) {
            const response = await handleDelete(target.objectDefinitionId, call.request);
            callback(null, response);
          } else {
            throw new Error(`Method ${methodName} not implemented`);
          }
        } catch (error: any) {
          console.error(`❌ Error handling ${methodName}:`, error);
          callback(error);
        }
      };
    },
  });
}

/**
 * Handle Get operation
 */
async function handleGet(objectDefId: string, request: any): Promise<any> {
  console.log(`📥 Get request - ObjectID: ${objectDefId}, ID: ${request.id}`);

  // Get object definition
  const objectDef = await getObjectDefinition(objectDefId);
  if (!objectDef) {
    throw new Error('Object definition not found');
  }

  // Query datasource (TODO: Phase 5.3 - implement real datasource querying)
  const data = await queryDatasource(objectDef, 'get', { id: request.id });

  return { data };
}

/**
 * Handle List operation
 */
async function handleList(objectDefId: string, request: any): Promise<any> {
  const page = request.page || 1;
  const pageSize = Math.min(request.page_size || 10, 100);

  console.log(`📥 List request - ObjectID: ${objectDefId}, Page: ${page}, PageSize: ${pageSize}`);

  // Get object definition
  const objectDef = await getObjectDefinition(objectDefId);
  if (!objectDef) {
    throw new Error('Object definition not found');
  }

  // Query datasource (TODO: Phase 5.3 - implement real datasource querying)
  const items = await queryDatasource(objectDef, 'list', { page, pageSize });

  return {
    items,
    pagination: {
      page,
      page_size: pageSize,
      total_items: 0, // TODO: Implement count
      total_pages: 0,
      has_next: false,
      has_prev: page > 1,
    },
  };
}

/**
 * Handle Create operation
 */
async function handleCreate(objectDefId: string, request: any): Promise<any> {
  console.log(`📥 Create request - ObjectID: ${objectDefId}`);

  // TODO: Implement create
  throw new Error('Create operation not implemented yet (Phase 5.4)');
}

/**
 * Handle Update operation
 */
async function handleUpdate(objectDefId: string, request: any): Promise<any> {
  console.log(`📥 Update request - ObjectID: ${objectDefId}, ID: ${request.id}`);

  // TODO: Implement update
  throw new Error('Update operation not implemented yet (Phase 5.4)');
}

/**
 * Handle Delete operation
 */
async function handleDelete(objectDefId: string, request: any): Promise<any> {
  console.log(`📥 Delete request - ObjectID: ${objectDefId}, ID: ${request.id}`);

  // TODO: Implement delete
  throw new Error('Delete operation not implemented yet (Phase 5.4)');
}

/**
 * Get object definition from MongoDB
 */
async function getObjectDefinition(objectDefId: string): Promise<ObjectDefinition | null> {
  const db = getDatabase();
  const collection = db.collection('object_definitions');

  const objectDef = await collection.findOne<ObjectDefinition>({
    _id: new ObjectId(objectDefId),
  });

  return objectDef;
}

/**
 * Query datasource
 * TODO: Phase 5.3 - Implement real datasource querying
 */
async function queryDatasource(
  objectDef: ObjectDefinition,
  operation: string,
  params: any
): Promise<any> {
  console.log(`⚠️  queryDatasource not implemented - returning mock data`);

  // Return mock data for now
  if (operation === 'list') {
    return [
      {
        id: '1',
        kategori_name: 'Mock Data',
        description: 'This is mock data - datasource querying not implemented yet (Phase 5.3)',
      },
    ];
  }

  if (operation === 'get') {
    return {
      id: params.id,
      kategori_name: 'Mock Data',
      description: 'This is mock data - datasource querying not implemented yet (Phase 5.3)',
    };
  }

  return {};
}
