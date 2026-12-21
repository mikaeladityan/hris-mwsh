import { describe, test, expect, beforeEach } from "bun:test";
import { redisClient } from "../../config/redis.js";
import {
  CLEAN_LOCK_KEY,
  acquireCleanLock,
  claimCleanLock,
  refreshCleanLock,
  releaseCleanLock,
} from "../../queues/activity-log.queue.js";

describe("activity log cleanup lock", () => {
  beforeEach(async () => {
    await redisClient.del(CLEAN_LOCK_KEY);
  });

  test("owner can acquire and release its own lock", async () => {
    const token = "job-owner";

    expect(await acquireCleanLock(token)).toBe(true);
    expect(await redisClient.get(CLEAN_LOCK_KEY)).toBe(token);

    await releaseCleanLock(token);

    expect(await redisClient.get(CLEAN_LOCK_KEY)).toBeNull();
  });

  test("stale owner cannot release a newer owner's lock", async () => {
    const staleToken = "stale-job";
    const currentToken = "current-job";

    expect(await acquireCleanLock(staleToken)).toBe(true);
    await redisClient.del(CLEAN_LOCK_KEY);
    expect(await acquireCleanLock(currentToken)).toBe(true);

    await releaseCleanLock(staleToken);

    expect(await redisClient.get(CLEAN_LOCK_KEY)).toBe(currentToken);
  });

  test("only the owner can renew the lease", async () => {
    const token = "current-job";

    expect(await acquireCleanLock(token)).toBe(true);
    expect(await refreshCleanLock(token)).toBe(true);
    expect(await refreshCleanLock("stale-job")).toBe(false);
  });
});

// docs/modules/activity-log/flow.md → Lock ownership: a queued job confirms ownership before it deletes.
describe("claimCleanLock", () => {
  beforeEach(async () => {
    await redisClient.del(CLEAN_LOCK_KEY);
  });

  test("takes an empty lock for the job and renews it", async () => {
    expect(await claimCleanLock("queued-job")).toBe("owned");
    expect(await redisClient.get(CLEAN_LOCK_KEY)).toBe("queued-job");
  });

  test("keeps and renews a lock that already holds the job id", async () => {
    await redisClient.set(CLEAN_LOCK_KEY, "queued-job", "EX", 1);

    expect(await claimCleanLock("queued-job")).toBe("owned");
    const ttl = await redisClient.ttl(CLEAN_LOCK_KEY);
    expect(ttl).toBeGreaterThan(1);
  });

  test("reports held_by_other and leaves another owner's lock alone", async () => {
    await redisClient.set(CLEAN_LOCK_KEY, "other-run", "EX", 600);

    expect(await claimCleanLock("queued-job")).toBe("held_by_other");
    expect(await redisClient.get(CLEAN_LOCK_KEY)).toBe("other-run");
  });
});
