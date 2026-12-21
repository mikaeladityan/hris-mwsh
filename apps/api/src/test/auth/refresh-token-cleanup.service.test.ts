import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import prisma from "../../config/prisma.js";
import { cleanupRefreshTokens } from "../../modules/auth/cleanup/cleanup.service.js";
import { TEST_STAFF_ID } from "../setup.js";

// Refresh token retention (issue #341): AC1-AC5, AC7, AC12. Each row is created relative to the
// run time, so rows of other test files (expired a moment ago) never fall inside the cutoff (N5).
const PREFIX = `rtc${Date.now().toString(36)}`;
const DAY_MS = 86_400_000;
const RETENTION_DAYS = 30;
const NOW = new Date();
const CUTOFF = new Date(NOW.getTime() - RETENTION_DAYS * DAY_MS);
const MINUTE_MS = 60_000;

type RowInput = { name: string; expires_at: Date; revoked_at?: Date | null; replaced_by_id?: string | null };

async function createRows(rows: RowInput[]): Promise<void> {
    await prisma.refreshToken.createMany({
        data: rows.map((row) => ({
            jti: `${PREFIX}-${row.name}`,
            family_id: `${PREFIX}-f`,
            account_id: TEST_STAFF_ID,
            expires_at: row.expires_at,
            revoked_at: row.revoked_at ?? null,
            replaced_by_id: row.replaced_by_id ?? null,
        })),
    });
}

async function remaining(): Promise<string[]> {
    const rows = await prisma.refreshToken.findMany({ where: { family_id: `${PREFIX}-f` }, select: { jti: true }, orderBy: { jti: "asc" } });
    return rows.map((row) => row.jti.slice(PREFIX.length + 1));
}

async function cleanOwnRows(): Promise<void> {
    await prisma.refreshToken.deleteMany({ where: { family_id: { startsWith: PREFIX } } });
}

beforeEach(cleanOwnRows);
afterEach(cleanOwnRows);

describe("cleanupRefreshTokens (BR1, BR2, BR6)", () => {
    test("AC1: deletes a revoked row that expired before the cutoff", async () => {
        await createRows([{ name: "old", expires_at: new Date(CUTOFF.getTime() - MINUTE_MS), revoked_at: new Date(CUTOFF.getTime() - DAY_MS) }]);

        const result = await cleanupRefreshTokens(NOW);

        expect(result).toEqual({ deleted: 1, batches: 1 });
        expect(await remaining()).toEqual([]);
    });

    test("AC2: keeps a row that expired after the cutoff", async () => {
        await createRows([{ name: "recent", expires_at: new Date(CUTOFF.getTime() + MINUTE_MS) }]);

        const result = await cleanupRefreshTokens(NOW);

        expect(result).toEqual({ deleted: 0, batches: 0 });
        expect(await remaining()).toEqual(["recent"]);
    });

    test("AC3: keeps a row that expires exactly at the cutoff", async () => {
        await createRows([{ name: "edge", expires_at: CUTOFF }]);

        await cleanupRefreshTokens(NOW);

        expect(await remaining()).toEqual(["edge"]);
    });

    test("AC4: keeps a live row that expires in the future", async () => {
        await createRows([{ name: "live", expires_at: new Date(NOW.getTime() + 15 * DAY_MS) }]);

        await cleanupRefreshTokens(NOW);

        expect(await remaining()).toEqual(["live"]);
    });

    test("AC5: keeps a rotated row that expired inside the retention period", async () => {
        await createRows([{
            name: "rotated",
            expires_at: new Date(NOW.getTime() - 10 * DAY_MS),
            revoked_at: new Date(NOW.getTime() - 11 * DAY_MS),
            replaced_by_id: "next-row-id",
        }]);

        await cleanupRefreshTokens(NOW);

        expect(await remaining()).toEqual(["rotated"]);
    });

    test("BR2: deletes a live (never revoked) row when only its expires_at is old enough", async () => {
        await createRows([{ name: "stale-live", expires_at: new Date(CUTOFF.getTime() - DAY_MS), revoked_at: null, replaced_by_id: null }]);

        await cleanupRefreshTokens(NOW);

        expect(await remaining()).toEqual([]);
    });

    test("AC7: uses 30 days when REFRESH_TOKEN_RETENTION_DAYS is not set", async () => {
        await createRows([
            { name: "d31", expires_at: new Date(NOW.getTime() - 31 * DAY_MS) },
            { name: "d29", expires_at: new Date(NOW.getTime() - 29 * DAY_MS) },
        ]);

        await cleanupRefreshTokens(NOW);

        expect(await remaining()).toEqual(["d29"]);
    });

    test("AC12: deletes 2,500 eligible rows in 3 batches and keeps the 3 other rows", async () => {
        const eligible: RowInput[] = Array.from({ length: 2500 }, (_, i) => ({
            name: `e${String(i).padStart(4, "0")}`,
            expires_at: new Date(CUTOFF.getTime() - (i + 1) * MINUTE_MS),
        }));
        await createRows([
            ...eligible,
            { name: "k1", expires_at: new Date(CUTOFF.getTime() + MINUTE_MS) },
            { name: "k2", expires_at: CUTOFF },
            { name: "k3", expires_at: new Date(NOW.getTime() + DAY_MS) },
        ]);

        const result = await cleanupRefreshTokens(NOW);

        expect(result).toEqual({ deleted: 2500, batches: 3 });
        expect(await remaining()).toEqual(["k1", "k2", "k3"]);
    });

    test("stops after one batch when exactly 1,000 rows are eligible and a second find returns none", async () => {
        await createRows(Array.from({ length: 1000 }, (_, i) => ({
            name: `b${String(i).padStart(4, "0")}`,
            expires_at: new Date(CUTOFF.getTime() - (i + 1) * MINUTE_MS),
        })));

        const result = await cleanupRefreshTokens(NOW);

        expect(result).toEqual({ deleted: 1000, batches: 1 });
        expect(await remaining()).toEqual([]);
    });

    test("derives the cutoff from the run time it receives (N1)", async () => {
        await createRows([{ name: "edge", expires_at: CUTOFF }]);

        // A later run time moves the cutoff; the same row is then eligible.
        const later = new Date(NOW.getTime() + MINUTE_MS);
        const result = await cleanupRefreshTokens(later);

        expect(result).toEqual({ deleted: 1, batches: 1 });
    });
});
