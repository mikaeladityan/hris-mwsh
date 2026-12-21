import { afterEach, beforeEach, describe, expect, spyOn, test } from "bun:test";
import prisma from "../../config/prisma.js";
import { redisClient } from "../../config/redis.js";
import { logger } from "../../lib/logger.js";
import { REFRESH_TOKEN_CLEANUP_LOCK_KEY } from "../../modules/auth/cleanup/cleanup.queue.js";
import * as cleanupService from "../../modules/auth/cleanup/cleanup.service.js";
import { processRefreshTokenCleanupJob } from "../../modules/auth/cleanup/cleanup.worker.js";
import { TEST_STAFF_ID } from "../setup.js";

// Refresh token retention (issue #341): AC10, AC11, AC13, AB3 (BR5, BR7); J06 payload parse (N4, N6).
const PREFIX = `rtw${Date.now().toString(36)}`;
const DAY_MS = 86_400_000;
const job = (data: unknown = {}) => ({ id: "cleanup-job-1", data });

// reason: winston types `info` as a one-argument overload; the worker passes (message, meta).
function cleanupLogEntries(calls: unknown[][]): unknown[][] {
    return calls.filter(([message]) => String(message).includes("refresh token cleanup"));
}

async function createExpiredRow(name: string): Promise<void> {
    await prisma.refreshToken.create({
        data: {
            jti: `${PREFIX}-${name}`,
            family_id: `${PREFIX}-f`,
            account_id: TEST_STAFF_ID,
            expires_at: new Date(Date.now() - 45 * DAY_MS),
        },
    });
}

async function ownRowCount(): Promise<number> {
    return prisma.refreshToken.count({ where: { family_id: `${PREFIX}-f` } });
}

async function cleanup(): Promise<void> {
    await prisma.refreshToken.deleteMany({ where: { family_id: { startsWith: PREFIX } } });
    await redisClient.del(REFRESH_TOKEN_CLEANUP_LOCK_KEY);
}

beforeEach(cleanup);
afterEach(cleanup);

describe("processRefreshTokenCleanupJob", () => {
    test("deletes an eligible row, reports the count, and releases the lock", async () => {
        await createExpiredRow("old");

        const result = await processRefreshTokenCleanupJob(job());

        expect(result.skipped).toBe(false);
        expect(result.deleted).toBeGreaterThanOrEqual(1);
        expect(await ownRowCount()).toBe(0);
        expect(await redisClient.get(REFRESH_TOKEN_CLEANUP_LOCK_KEY)).toBeNull();
    });

    test("AC10: skips the run while another run holds the lock and leaves its token unchanged", async () => {
        await createExpiredRow("old");
        await redisClient.set(REFRESH_TOKEN_CLEANUP_LOCK_KEY, "other-run", "EX", 60, "NX");

        const result = await processRefreshTokenCleanupJob(job());

        expect(result).toEqual({ deleted: 0, batches: 0, skipped: true });
        expect(await ownRowCount()).toBe(1);
        expect(await redisClient.get(REFRESH_TOKEN_CLEANUP_LOCK_KEY)).toBe("other-run");
    });

    test("AC11: releases the lock when the delete throws", async () => {
        const spy = spyOn(cleanupService, "cleanupRefreshTokens").mockRejectedValue(new Error("delete failed"));
        try {
            await expect(processRefreshTokenCleanupJob(job())).rejects.toThrow("delete failed");

            expect(await redisClient.get(REFRESH_TOKEN_CLEANUP_LOCK_KEY)).toBeNull();
        } finally {
            spy.mockRestore();
        }
    });

    test("AC13: writes one log entry with the deleted count and no activity log row", async () => {
        const spy = spyOn(cleanupService, "cleanupRefreshTokens").mockResolvedValue({ deleted: 2500, batches: 3 });
        const info = spyOn(logger, "info");
        const before = await prisma.loggingActivity.count();
        try {
            await processRefreshTokenCleanupJob(job());

            const entries = cleanupLogEntries(info.mock.calls);
            expect(entries).toHaveLength(1);
            expect(entries[0]?.[1]).toMatchObject({ deleted: 2500, skipped: false });
            expect(await prisma.loggingActivity.count()).toBe(before);
        } finally {
            spy.mockRestore();
            info.mockRestore();
        }
    });

    test("a skipped run logs the skip with deleted 0", async () => {
        await redisClient.set(REFRESH_TOKEN_CLEANUP_LOCK_KEY, "other-run", "EX", 60, "NX");
        const info = spyOn(logger, "info");
        try {
            await processRefreshTokenCleanupJob(job());

            const entries = cleanupLogEntries(info.mock.calls);
            expect(entries).toHaveLength(1);
            expect(entries[0]?.[1]).toMatchObject({ deleted: 0, skipped: true });
        } finally {
            info.mockRestore();
        }
    });

    test("J06: rejects a payload with data before any delete or lock", async () => {
        const spy = spyOn(cleanupService, "cleanupRefreshTokens");
        try {
            await expect(processRefreshTokenCleanupJob(job({ x: 1 }))).rejects.toThrow();

            expect(spy).not.toHaveBeenCalled();
            expect(await redisClient.get(REFRESH_TOKEN_CLEANUP_LOCK_KEY)).toBeNull();
        } finally {
            spy.mockRestore();
        }
    });

    test("AB3: two parallel runs, one deletes and the other is skipped", async () => {
        for (let i = 0; i < 5; i += 1) await createExpiredRow(`r${i}`);
        const original = cleanupService.cleanupRefreshTokens;
        let release: () => void = () => undefined;
        const gate = new Promise<void>((resolve) => { release = resolve; });
        let entered: () => void = () => undefined;
        const running = new Promise<void>((resolve) => { entered = resolve; });
        // The first run waits inside the service, so the second run starts while the lock is held.
        const spy = spyOn(cleanupService, "cleanupRefreshTokens").mockImplementation(async (now) => {
            entered();
            await gate;
            return original(now);
        });
        try {
            const first = processRefreshTokenCleanupJob({ id: "run-1", data: {} });
            await running;
            const second = await processRefreshTokenCleanupJob({ id: "run-2", data: {} });
            const heldToken = await redisClient.get(REFRESH_TOKEN_CLEANUP_LOCK_KEY);
            release();
            const firstResult = await first;

            expect(second).toEqual({ deleted: 0, batches: 0, skipped: true });
            expect(heldToken).toStartWith("run-1:");
            expect(firstResult.skipped).toBe(false);
            expect(firstResult.deleted).toBeGreaterThanOrEqual(5);
            expect(spy).toHaveBeenCalledTimes(1);
            expect(await ownRowCount()).toBe(0);
        } finally {
            release();
            spy.mockRestore();
        }
    });
});
