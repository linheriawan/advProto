import { MongoClient, Db } from 'mongodb';

let client: MongoClient | null = null;
let database: Db | null = null;

export async function connectDatabase(): Promise<Db> {
  if (database) {
    return database;
  }

  const mongoUrl = process.env.MONGODB_URL;
  const dbName = process.env.MONGODB_DATABASE || 'aksaraIS';

  if (!mongoUrl) {
    throw new Error('MONGODB_URL environment variable is not set');
  }

  console.log('🔗 Connecting to MongoDB...');

  client = new MongoClient(mongoUrl);
  await client.connect();

  database = client.db(dbName);

  console.log(`✅ Connected to MongoDB database: ${dbName}`);

  return database;
}

export function getDatabase(): Db {
  if (!database) {
    throw new Error('Database not connected. Call connectDatabase() first.');
  }
  return database;
}

export async function closeDatabase(): Promise<void> {
  if (client) {
    await client.close();
    client = null;
    database = null;
    console.log('🔌 Disconnected from MongoDB');
  }
}

// Handle cleanup on process exit
process.on('SIGINT', async () => {
  await closeDatabase();
  process.exit(0);
});

process.on('SIGTERM', async () => {
  await closeDatabase();
  process.exit(0);
});
