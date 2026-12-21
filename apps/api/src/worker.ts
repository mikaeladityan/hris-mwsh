import { Worker } from 'bullmq';
import { logger } from './lib/logger.js';
import { bullConnection, QUEUES } from './config/queue.js';
import { activityLogProcessor, bootstrapActivityLogCleanup } from './queues/activity-log.processor.js';
import { ACTIVITY_LOG_QUEUE, releaseCleanLock } from './queues/activity-log.queue.js';
import { createRefreshTokenCleanupWorker } from './modules/auth/cleanup/cleanup.worker.js';
import { bootstrapRefreshTokenCleanup } from './modules/auth/cleanup/cleanup.queue.js';

const workers: Worker[] = [];

// `error` fires for worker/connection-level faults (rare). `failed` fires per job
// whose processor threw, so a job failure reaches the console/log file.
function attachWorkerLogging(name: string, worker: Worker) {
  worker.on('error', (err) => {
    logger.error(`Worker error on queue '${name}'`, { error: err.message, stack: err.stack });
  });
  worker.on('failed', (job, err) => {
    logger.error(`Job failed on queue '${name}'`, {
      jobId: job?.id,
      jobName: job?.name,
      attemptsMade: job?.attemptsMade,
      error: err.message,
      stack: err.stack,
    });
  });
  workers.push(worker);
  logger.info(`Registered worker for queue: ${name}`);
}

const activityLogWorker = new Worker(ACTIVITY_LOG_QUEUE, activityLogProcessor, { connection: bullConnection });
activityLogWorker.on('completed', async (job) => {
  if (job.name === 'clean' && job.id) await releaseCleanLock(job.id);
});
activityLogWorker.on('failed', async (job) => {
  if (job?.name === 'clean' && job.id) await releaseCleanLock(job.id);
});
attachWorkerLogging(ACTIVITY_LOG_QUEUE, activityLogWorker);

attachWorkerLogging(QUEUES.REFRESH_TOKEN_CLEANUP, createRefreshTokenCleanupWorker());
bootstrapRefreshTokenCleanup().catch((error: unknown) =>
  logger.error('Refresh token cleanup bootstrap failed', {
    error: error instanceof Error ? error.message : String(error),
  }),
);

bootstrapActivityLogCleanup().catch((error: unknown) =>
  logger.error('Activity log cleanup bootstrap failed', {
    error: error instanceof Error ? error.message : String(error),
  }),
);

const shutdown = async () => {
  logger.info('Shutting down worker process...');
  // close() without force=true waits for the active job to finish before closing
  await Promise.all(workers.map((w) => w.close()));
  logger.info('Workers shutdown complete.');
  process.exit(0);
};

process.on('SIGTERM', shutdown);
process.on('SIGINT', shutdown);

logger.info('BullMQ Worker registry started and listening for jobs.');
