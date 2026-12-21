import type { Prisma } from "@prisma/client";
import { NotFoundError } from "./errors.js";

// One transaction-scoped advisory lock per account for everything that creates or revokes the refresh tokens of the
// account (D14). Code review be r1 b6-F1, b5-F1, b7-F1.
// Lock order: take this lock FIRST in a transaction, before RBAC_GRANT (lib/rbac/locks.ts) and before any row write.
// A writer that took RBAC_GRANT or an accounts row first and this lock second deadlocked with refresh (40P01).
const ACCOUNT_SESSION_LOCK_NAMESPACE = 7_302_001;

/** Take the lock as an early statement of a `$transaction`. Postgres releases it at commit or rollback. */
export async function lockAccountSessions(tx: Prisma.TransactionClient, accountId: string): Promise<void> {
    await tx.$executeRaw`SELECT pg_advisory_xact_lock(${ACCOUNT_SESSION_LOCK_NAMESPACE}::int, hashtext(${accountId}))`;
}

// `sessions_revoked_at` is a `timestamptz`. Prisma maps that column to a JS Date in the session time zone of the
// connection, and it sends a Date parameter as a naive value of the same kind, so both shift with that time zone.
// These two helpers therefore cross the boundary as epoch milliseconds from the Postgres clock (BR3, BR4b): the
// value is the same instant in every session time zone.

const epochMs = (value: number | null | undefined): number | null =>
    value === null || value === undefined ? null : Math.round(Number(value));

/**
 * Write and return the revocation time of the account (BR3). Call it inside the transaction that holds the account
 * lock, after the write of that transaction (L168). The time comes from the Postgres clock, and the trigger keeps it
 * from going down. Throws when the account row is absent.
 */
export async function stampAccountRevocation(
    tx: Prisma.TransactionClient,
    accountId: string,
): Promise<Date> {
    const rows = await tx.$queryRaw<Array<{ revoked_ms: number | null }>>`
        UPDATE accounts
        SET sessions_revoked_at = GREATEST(sessions_revoked_at, clock_timestamp())
        WHERE id = ${accountId}
        RETURNING (extract(epoch FROM sessions_revoked_at) * 1000)::float8 AS revoked_ms`;
    const ms = epochMs(rows[0]?.revoked_ms);
    if (ms === null) throw new NotFoundError("Account not found");
    return new Date(ms);
}

/**
 * The `iat` of a token issued now (BR4b): the Postgres clock, or 1 ms after the account revocation time when that is
 * later, so a revocation that lands in the same millisecond never ends a token issued after it. Call it inside the
 * transaction that holds the account lock. `null` when the account row is absent.
 */
export async function accountTokenIssuedAt(
    tx: Prisma.TransactionClient,
    accountId: string,
): Promise<Date | null> {
    const rows = await tx.$queryRaw<Array<{ issued_ms: number | null }>>`
        SELECT (extract(epoch FROM GREATEST(
                    clock_timestamp(), sessions_revoked_at + interval '1 millisecond'
                )) * 1000)::float8 AS issued_ms
        FROM accounts
        WHERE id = ${accountId}`;
    const ms = epochMs(rows[0]?.issued_ms);
    return ms === null ? null : new Date(ms);
}
