import { afterAll, describe, expect, test } from "bun:test";
import { QUEUES } from "../../config/queue.js";
import {
    bootstrapRefreshTokenCleanup,
    getRefreshTokenCleanupQueue,
    REFRESH_TOKEN_CLEANUP_JOB_ID,
} from "../../modules/auth/cleanup/cleanup.queue.js";

// Refresh token retention (issue #341): AC9 (BR4), J05, J07, J09.
afterAll(async () => {
    const queue = getRefreshTokenCleanupQueue();
    await queue.obliterate({ force: true });
    await queue.close();
});

describe("refresh token cleanup schedule", () => {
    test("J07: the queue name is registered in QUEUES", () => {
        expect(QUEUES.REFRESH_TOKEN_CLEANUP).toEndWith("refresh-token-cleanup");
        expect(getRefreshTokenCleanupQueue().name).toBe(QUEUES.REFRESH_TOKEN_CLEANUP);
    });

    test("AC9: registers one repeatable job at 04:00 Asia/Jakarta with a fixed id, however often it bootstraps", async () => {
        await bootstrapRefreshTokenCleanup();
        await bootstrapRefreshTokenCleanup();
        const queue = getRefreshTokenCleanupQueue();

        const repeatables = await queue.getRepeatableJobs();
        const [next] = await queue.getDelayed();

        expect(repeatables).toHaveLength(1);
        expect(repeatables[0]).toMatchObject({ pattern: "0 4 * * *", tz: "Asia/Jakarta" });
        expect(next?.opts.repeat?.jobId ?? next?.repeatJobKey ?? "").toContain(REFRESH_TOKEN_CLEANUP_JOB_ID);
        expect(REFRESH_TOKEN_CLEANUP_JOB_ID).toBe("refresh-token-cleanup-cron");
    });

    test("J05: the job retries 3 times with exponential backoff and keeps bounded history", async () => {
        await bootstrapRefreshTokenCleanup();
        const [next] = await getRefreshTokenCleanupQueue().getDelayed();

        expect(next?.opts.attempts).toBe(3);
        expect(next?.opts.backoff).toEqual({ type: "exponential", delay: 60_000 });
        expect(next?.opts.removeOnComplete).toEqual({ age: 7 * 24 * 3600, count: 30 });
        expect(next?.opts.removeOnFail).toEqual({ age: 30 * 24 * 3600, count: 100 });
    });
});
