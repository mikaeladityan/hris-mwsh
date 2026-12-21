import type { Prisma } from "@prisma/client";

// Global transaction-scoped advisory lock keys for RBAC changes (#109, spec §8).
export const DIVISION_TREE = 7_301_001;
export const POSITION_ORDER = 7_301_002;
export const RBAC_GRANT = 7_301_003;

export type RbacLockKey = typeof DIVISION_TREE | typeof POSITION_ORDER | typeof RBAC_GRANT;

/** Take the lock as the first statement of a `$transaction`. Postgres releases it at commit or rollback. */
export async function takeLock(tx: Prisma.TransactionClient, key: RbacLockKey): Promise<void> {
    await tx.$executeRaw`SELECT pg_advisory_xact_lock(${key}::bigint)`;
}

/**
 * Take the lock in shared mode, after the account session lock (plan N2). A shared holder lets other readers in and
 * waits for an exclusive holder. A code exchange uses it, so a Jabatan save cannot commit between its access check
 * and its session insert.
 */
export async function takeSharedLock(tx: Prisma.TransactionClient, key: RbacLockKey): Promise<void> {
    await tx.$executeRaw`SELECT pg_advisory_xact_lock_shared(${key}::bigint)`;
}
