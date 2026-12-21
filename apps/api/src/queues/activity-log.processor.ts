import type { Job } from "bullmq";
import { auditIdentityFromJob, logActivityFor } from "../lib/activity-logger.js";
import { pruneActivityLogs, type PruneActivityLogsResult } from "../modules/application/activity-log/activity-log.service.js";
import {
  ACTIVITY_LOG_RETENTION_DAYS,
  ACTIVITY_LOG_RETENTION_JOB_ID,
  CLEAN_JOB_NAME,
  LEGACY_WIPE_JOB_NAME,
  RETENTION_JOB_NAME,
  claimCleanLock,
  getCleanupQueue,
  refreshCleanLock,
  releaseCleanLock,
  type CleanJobData,
} from "./activity-log.queue.js";
import { z } from "zod";

// BR5: the manual clean deletes only rows older than 365 days. The route refuses less; the queued
// payload repeats the floor and the 36500-day ceiling, so a job written before this change cannot
// delete a newer row and cannot turn a huge `days` into an Invalid Date cutoff.
const CLEAN_MAX_DAYS = 36_500;
const CleanJobPayloadSchema = z.object({
  mode: z.literal("olderThan"),
  days: z.number().int().min(ACTIVITY_LOG_RETENTION_DAYS).max(CLEAN_MAX_DAYS, "days maksimal 36500"),
  actorEmail: z.string().email(),
  actAsActorEmail: z.string().email().optional(),
});

type ActivityLogJob = Pick<Job<CleanJobData | Record<string, never>>, "id" | "name" | "data">;

/** What both jobs report. `skipped` means another run owned the lock, so nothing was deleted. */
export type ActivityLogJobResult = PruneActivityLogsResult & { skipped: boolean };

export const activityLogProcessor = async (
  job: ActivityLogJob,
): Promise<ActivityLogJobResult> => {
  if (job.name === CLEAN_JOB_NAME) return runClean(job);
  if (job.name === RETENTION_JOB_NAME) return runRetention(job);
  // AC7: a stale delayed `wipe` job reaches a worker after the deploy and must delete nothing.
  throw new Error(`Unknown activity log job: ${job.name}`);
};

/** The manual clean: the controller took the lock at enqueue; this run confirms it still may delete. */
async function runClean(job: ActivityLogJob): Promise<ActivityLogJobResult> {
  const data = CleanJobPayloadSchema.parse(job.data);
  if (!job.id) throw new Error("Activity log clean job tidak memiliki ID");
  const lockToken = job.id;
  if ((await claimCleanLock(lockToken)) === "held_by_other") {
    return { deleted: 0, batches: 0, interrupted: false, skipped: true };
  }
  try {
    const result = await pruneActivityLogs({
      days: data.days,
      keepLock: () => refreshCleanLock(lockToken),
    });
    await logActivityFor(
      auditIdentityFromJob(data),
      "CLEAN",
      `Bersihkan ${result.deleted} log aktivitas (lebih tua dari ${data.days} hari)`,
    );
    return { ...result, skipped: false };
  } finally {
    await releaseCleanLock(lockToken);
  }
}

/** BR2, BR3: the daily run deletes rows older than 365 days and logs one CLEAN row when it deleted any. */
async function runRetention(job: ActivityLogJob): Promise<ActivityLogJobResult> {
  const lockToken = job.id ?? ACTIVITY_LOG_RETENTION_JOB_ID;
  if ((await claimCleanLock(lockToken)) === "held_by_other") {
    return { deleted: 0, batches: 0, interrupted: false, skipped: true };
  }
  try {
    const result = await pruneActivityLogs({
      days: ACTIVITY_LOG_RETENTION_DAYS,
      keepLock: () => refreshCleanLock(lockToken),
    });
    // BR3: no CLEAN row when the run deleted nothing.
    if (result.deleted > 0) {
      await logActivityFor(
        "system@system.local",
        "CLEAN",
        `Retensi log: ${result.deleted} log lebih tua dari ${ACTIVITY_LOG_RETENTION_DAYS} hari dihapus`,
      );
    }
    return { ...result, skipped: false };
  } finally {
    await releaseCleanLock(lockToken);
  }
}

/**
 * BR4, J09, ADR 0012 rule 2: BullMQ keeps a repeatable entry of another pattern, so the semiannual
 * `wipe` entry (and its delayed job) is removed by key before the daily `retention` entry is added.
 * The fixed job id keeps one schedule across worker restarts.
 */
export async function bootstrapActivityLogCleanup(): Promise<void> {
  const queue = getCleanupQueue();
  for (const entry of await queue.getRepeatableJobs()) {
    if (entry.name === LEGACY_WIPE_JOB_NAME) await queue.removeRepeatableByKey(entry.key);
  }
  await queue.add(RETENTION_JOB_NAME, {}, {
    repeat: { pattern: "0 3 * * *", tz: "Asia/Jakarta" }, // 03:00 WIB every day
    jobId: ACTIVITY_LOG_RETENTION_JOB_ID,
    attempts: 3,
    backoff: { type: "exponential", delay: 60_000 },
    removeOnComplete: { age: 7 * 24 * 3600, count: 30 },
    removeOnFail: { age: 30 * 24 * 3600, count: 100 },
  });
}
