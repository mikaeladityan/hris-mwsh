// Seeds the generic RBAC base only (System Division, system Positions and Roles,
// level Positions). Create-only and idempotent: safe on a database with data.
// Usage (apps/api): SEED_TARGET_DB=<database> bun run db:seed:rbac
import prisma from "../src/config/prisma.js";
import { assertSeedTarget } from "../src/lib/seed-guard.js";
import { seedRbac } from "./seed-data/rbac.js";

const target = assertSeedTarget(process.env.DATABASE_URL, process.env.SEED_TARGET_DB);
try {
    const result = await seedRbac(prisma);
    console.log(
        `RBAC seed on ${target}: divisions +${result.divisions}, positions +${result.positions}, roles +${result.roles}.`,
    );
} finally {
    await prisma.$disconnect();
}
