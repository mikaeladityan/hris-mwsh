import { Queue } from "bullmq";
import { bullConnection, QUEUES } from "../../../config/queue.js";
import { redisClient } from "../../../config/redis.js";

export const REFRESH_TOKEN_CLEANUP_JOB_ID = "refresh-token-cleanup-cron";
export const REFRESH_TOKEN_CLEANUP_LOCK_KEY = "refresh-token:cleanup:lock";
export const REFRESH_TOKEN_CLEANUP_LOCK_TTL_SECONDS = 900;

export type RefreshTokenCleanupJobData = Record<string, never>;

let queue: Queue<RefreshTokenCleanupJobData> | undefined;

// Lazy: importing app.ts must not open a BullMQ socket.
export function getRefreshTokenCleanupQueue(): Queue<RefreshTokenCleanupJobData> {
    if (!queue) queue = new Queue<RefreshTokenCleanupJobData>(QUEUES.REFRESH_TOKEN_CLEANUP, { connection: bullConnection });
    return queue;
}

/** Daily at 04:00 WIB. A fixed job id keeps one schedule across worker restarts (J09). */
export async function bootstrapRefreshTokenCleanup(): Promise<void> {
    await getRefreshTokenCleanupQueue().add("cleanup", {}, {
        repeat: { pattern: "0 4 * * *", tz: "Asia/Jakarta" },
        jobId: REFRESH_TOKEN_CLEANUP_JOB_ID,
        attempts: 3,
        backoff: { type: "exponential", delay: 60_000 },
        removeOnComplete: { age: 7 * 24 * 3600, count: 30 },
        removeOnFail: { age: 30 * 24 * 3600, count: 100 },
    });
}

export async function acquireRefreshTokenCleanupLock(token: string): Promise<boolean> {
    const result = await redisClient.set(REFRESH_TOKEN_CLEANUP_LOCK_KEY, token, "EX", REFRESH_TOKEN_CLEANUP_LOCK_TTL_SECONDS, "NX");
    return result === "OK";
}

export async function releaseRefreshTokenCleanupLock(token: string): Promise<void> {
    await redisClient.eval(
        `if redis.call("get", KEYS[1]) == ARGV[1] then return redis.call("del", KEYS[1]) end return 0`,
        1,
        REFRESH_TOKEN_CLEANUP_LOCK_KEY,
        token,
    );
}
