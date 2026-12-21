import prisma from "../src/config/prisma.js";
import { hashPassword } from "../src/lib/password.js";
import { assertSeedTarget } from "../src/lib/seed-guard.js";
import { seedRbac } from "./seed-data/rbac.js";

// HRIS seed: the generic RBAC base (System Division, system Positions and Roles, level Positions)
// and one Super Admin account. It holds no organisation data; build the structure in the UI.
// Usage (apps/api): SEED_TARGET_DB=<database> bun run db:seed

// Refuse to run unless SEED_TARGET_DB names the database DATABASE_URL points at.
const SEED_TARGET = assertSeedTarget(process.env.DATABASE_URL, process.env.SEED_TARGET_DB);

const DEFAULT_SUPERADMIN_EMAIL = "superadmin@hris.local";
const DEV_SUPERADMIN_PASSWORD = "ChangeMe123!";

/** The Super Admin password. Production must set SEED_SUPERADMIN_PASSWORD; other targets fall back to a dev value. */
function superadminPassword(): string {
    const configured = process.env.SEED_SUPERADMIN_PASSWORD;
    if (configured) return configured;
    if (process.env.NODE_ENV === "production") {
        throw new Error("Seed refused: set SEED_SUPERADMIN_PASSWORD for a production target.");
    }
    return DEV_SUPERADMIN_PASSWORD;
}

async function main() {
    console.log("Seeding database %s...", SEED_TARGET);

    console.log("Seeding RBAC base...");
    const result = await seedRbac(prisma);
    console.log("  divisions +%d, positions +%d, roles +%d", result.divisions, result.positions, result.roles);

    console.log("Seeding Super Admin account...");
    const superadminRole = await prisma.role.findUniqueOrThrow({ where: { slug: "superadmin" } });
    const email = process.env.SEED_SUPERADMIN_EMAIL ?? DEFAULT_SUPERADMIN_EMAIL;
    const password = await hashPassword(superadminPassword());
    await prisma.account.upsert({
        where: { email },
        update: { password, status: "ACTIVE", role_id: superadminRole.id },
        create: {
            email,
            password,
            status: "ACTIVE",
            role_id: superadminRole.id,
            user: { create: { first_name: "Super Admin" } },
        },
    });

    console.log("Seed complete.");
}

main()
    .catch((e) => {
        console.error(e);
        process.exit(1);
    })
    .finally(() => prisma.$disconnect());
