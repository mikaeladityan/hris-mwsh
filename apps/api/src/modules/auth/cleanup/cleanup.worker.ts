import { randomUUID } from "node:crypto";
import { Worker } from "bullmq";
import { z } from "zod";
import { bullConnection, QUEUES } from "../../../config/queue.js";
import { logger } from "../../../lib/logger.js";
import { cleanupRefreshTokens } from "./cleanup.service.js";
import { acquireRefreshTokenCleanupLock, releaseRefreshTokenCleanupLock, type RefreshTokenCleanupJobData } from "./cleanup.queue.js";

// The repeatable job carries no data; reject anything else before work starts (J06).
const CleanupJobPayloadSchema = z.strictObject({});

// `data` is unknown on purpose: the processor must not trust the payload type (J06).
type CleanupJob = { id?: string | undefined; data: unknown };
export type RefreshTokenCleanupJobResult = { deleted: number; batches: number; skipped: boolean };

export async function processRefreshTokenCleanupJob(job: CleanupJob): Promise<RefreshTokenCleanupJobResult> {
    CleanupJobPayloadSchema.parse(job.data);
    const token = `${job.id ?? "refresh-token-cleanup"}:${randomUUID()}`;
    let result: RefreshTokenCleanupJobResult = { deleted: 0, batches: 0, skipped: true };
    if (await acquireRefreshTokenCleanupLock(token)) {
        try {
            result = { ...(await cleanupRefreshTokens()), skipped: false };
        } finally {
            await releaseRefreshTokenCleanupLock(token);
        }
    }
    // BR7: the worker log is the record of a run; the activity log gets no entry.
    logger.info("refresh token cleanup finished", result);
    return result;
}

export function createRefreshTokenCleanupWorker(): Worker<RefreshTokenCleanupJobData> {
    return new Worker<RefreshTokenCleanupJobData>(QUEUES.REFRESH_TOKEN_CLEANUP, processRefreshTokenCleanupJob, {
        connection: bullConnection,
        concurrency: 1,
        lockDuration: 600_000,
    });
}
