import type { Prisma } from "@prisma/client";
import prisma from "../../config/prisma.js";

// Deterministic race helpers (L036, L042, L153). A test transaction takes a lock and keeps it
// until `release()`. The test starts the racing calls with `.then()` before it waits, so each
// query reaches the database and blocks on the lock. Only then the lock is released.

/** Sessions of this database that wait for a lock now (observed through pg_stat_activity). */
export async function lockWaiters(): Promise<number> {
    const [row] = await prisma.$queryRaw<Array<{ waiting: number }>>`
        SELECT COUNT(*)::int AS waiting FROM pg_stat_activity
        WHERE datname = current_database() AND wait_event_type = 'Lock'`;
    return row?.waiting ?? 0;
}

export async function waitUntil(done: () => Promise<boolean>, what = "race setup"): Promise<void> {
    for (let attempt = 0; attempt < 400; attempt += 1) {
        if (await done()) return;
        await Bun.sleep(25);
    }
    throw new Error(`${what} timed out`);
}

export async function waitForLockWaiters(count: number): Promise<void> {
    await waitUntil(async () => (await lockWaiters()) >= count, `waiting for ${count} lock waiter(s)`);
}

/** Runs `lock` inside a transaction and holds the transaction open until `release()`. */
export async function holdLock(lock: (tx: Prisma.TransactionClient) => Promise<void>): Promise<{ release: () => Promise<void> }> {
    let release!: () => void;
    const released = new Promise<void>((resolve) => { release = resolve; });
    let taken!: () => void;
    const lockTaken = new Promise<void>((resolve) => { taken = resolve; });
    const holder = prisma.$transaction(async (tx) => {
        await lock(tx);
        taken();
        await released;
    }, { timeout: 30_000, maxWait: 10_000 });
    // A failed lock must fail the test instead of hanging on lockTaken.
    await Promise.race([lockTaken, holder]);
    return { release: async () => { release(); await holder; } };
}

