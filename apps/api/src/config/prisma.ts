import { Pool } from 'pg';
import { PrismaPg } from '@prisma/adapter-pg';
import { PrismaClient } from '@prisma/client';
import { env } from './env.js';

const pool = new Pool({ connectionString: env.DATABASE_URL });
const adapter = new PrismaPg(pool);
const advisoryLockPool = new Pool({ connectionString: env.DATABASE_URL, max: 5 });
const advisoryLockAdapter = new PrismaPg(advisoryLockPool);

const prisma = new PrismaClient({ adapter });
const advisoryLockPrisma = new PrismaClient({ adapter: advisoryLockAdapter });

export { advisoryLockPrisma, prisma };
export default prisma;

export async function initializeDatabase(): Promise<void> {
  await prisma.$connect();
}

export async function closeDatabase(): Promise<void> {
  await advisoryLockPrisma.$disconnect();
  await prisma.$disconnect();
  await advisoryLockPool.end();
  await pool.end();
}
