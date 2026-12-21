import { describe, test, expect, beforeEach, afterEach, spyOn } from "bun:test";
import type { Job } from "bullmq";
import prisma from "../../config/prisma.js";
import { redisClient } from "../../config/redis.js";
import { activityLogProcessor } from "../../queues/activity-log.processor.js";
import { CLEAN_LOCK_KEY, type CleanJobData } from "../../queues/activity-log.queue.js";

const DAY = 24 * 60 * 60 * 1000;
const EMAIL = "proc-actlog@test.local";

type TestJob = Pick<Job<CleanJobData | Record<string, never>>, "id" | "name" | "data">;
const fakeJob = (name: string, data: CleanJobData | Record<string, never>, id = "processor-job"): TestJob => ({ id, name, data });

/** `count` rows of this suite's email, `ageDays` before now. */
async function seedAged(count: number, ageDays: number): Promise<void> {
  await prisma.loggingActivity.createMany({
    data: Array.from({ length: count }, (_unused, index) => ({
      email: EMAIL,
      activity: "LOGIN" as const,
      description: `aged ${index}`,
      created_at: new Date(Date.now() - ageDays * DAY),
    })),
  });
}

const rowsOf = (email = EMAIL) => prisma.loggingActivity.count({ where: { email } });
const cleanRows = () => prisma.loggingActivity.count({ where: { email: "system@system.local", activity: "CLEAN" } });

const spies: Array<{ mockRestore: () => void }> = [];

beforeEach(async () => {
  await redisClient.del(CLEAN_LOCK_KEY);
  await prisma.loggingActivity.deleteMany({ where: { email: { startsWith: "proc-actlog" } } });
  await prisma.loggingActivity.deleteMany({ where: { email: "system@system.local" } });
});

afterEach(() => {
  spies.forEach((spy) => spy.mockRestore());
  spies.length = 0;
});

describe("activityLogProcessor — the manual clean", () => {
  test("clean/olderThan deletes old rows and writes one CLEAN audit log", async () => {
    await seedAged(1, 366);
    await seedAged(1, 1);

    const result = await activityLogProcessor(fakeJob("clean", { mode: "olderThan", days: 365, actorEmail: EMAIL }));

    expect(result).toEqual({ deleted: 1, batches: 1, interrupted: false, skipped: false });
    const logs = await prisma.loggingActivity.findMany({ where: { email: EMAIL, activity: "CLEAN" } });
    expect(logs.length).toBe(1);
    expect(logs[0]?.description).toContain("Bersihkan 1");
    expect(await rowsOf()).toBe(2); // the surviving row plus the CLEAN breadcrumb
  });

  test("AC3b: skips when another token holds the lock, and deletes nothing", async () => {
    await seedAged(2, 366);
    // The controller lock expired and another run took it before this queued job started.
    await redisClient.set(CLEAN_LOCK_KEY, "other-run", "EX", 600);

    const result = await activityLogProcessor(fakeJob("clean", { mode: "olderThan", days: 365, actorEmail: EMAIL }, "queued-job"));

    expect(result).toEqual({ deleted: 0, batches: 0, interrupted: false, skipped: true });
    expect(await rowsOf()).toBe(2);
    expect(await redisClient.get(CLEAN_LOCK_KEY)).toBe("other-run");
  });

  test("AC3b: takes an empty lock and runs", async () => {
    await seedAged(2, 366);

    const result = await activityLogProcessor(fakeJob("clean", { mode: "olderThan", days: 365, actorEmail: EMAIL }, "queued-job"));

    expect(result).toEqual({ deleted: 2, batches: 1, interrupted: false, skipped: false });
    expect(await redisClient.get(CLEAN_LOCK_KEY)).toBeNull(); // released in finally
  });

  test("rejects a clean payload below the 365-day floor before deleting", async () => {
    await seedAged(2, 40);

    await expect(
      activityLogProcessor(fakeJob("clean", { mode: "olderThan", days: 30, actorEmail: EMAIL })),
    ).rejects.toThrow();
    expect(await rowsOf()).toBe(2);
  });

  test("rejects a clean payload above the 36500-day ceiling before deleting", async () => {
    // BR5, a-F2 of CODE review be r1: a window this large overflows the cutoff Date. The worker refuses the
    // payload before the lock and before any delete, so the row the job would have removed survives.
    await seedAged(1, 36_502);

    await expect(
      activityLogProcessor(fakeJob("clean", { mode: "olderThan", days: 36_501, actorEmail: EMAIL })),
    ).rejects.toThrow(/days maksimal 36500/);

    expect(await rowsOf()).toBe(1);
    expect(await prisma.loggingActivity.count({ where: { email: EMAIL, activity: "CLEAN" } })).toBe(0);
  });

  test("rejects a malformed clean payload before deleting", async () => {
    await seedAged(2, 366);
    const malformed = { mode: "invalid", actorEmail: EMAIL } as unknown as CleanJobData;

    await expect(activityLogProcessor(fakeJob("clean", malformed))).rejects.toThrow();
    expect(await rowsOf()).toBe(2);
  });
});

describe("activityLogProcessor — the daily retention run", () => {
  test("AC3: a lock held by another run makes the retention run skip", async () => {
    await seedAged(2, 366);
    await redisClient.set(CLEAN_LOCK_KEY, "other-run", "EX", 600);

    const result = await activityLogProcessor(fakeJob("retention", {}, "retention-run"));

    expect(result).toEqual({ deleted: 0, batches: 0, interrupted: false, skipped: true });
    expect(await rowsOf()).toBe(2);
    expect(await cleanRows()).toBe(0);
    expect(await redisClient.get(CLEAN_LOCK_KEY)).toBe("other-run");
  });

  test("AC3c: a lock lost before the next batch stops the run with the rows deleted so far", async () => {
    await seedAged(1_500, 366);
    // The claim and the first batch gate renew this run's lock; every later renewal answers "not ours".
    let renewals = 0;
    const evalSpy = spyOn(redisClient, "eval").mockImplementation(
      (async (script: string) => {
        if (!String(script).includes("pexpire")) return 1;
        renewals += 1;
        return renewals <= 2 ? 1 : 0;
      }) as never,
    );
    spies.push(evalSpy);

    const result = await activityLogProcessor(fakeJob("retention", {}, "retention-run"));

    expect(result).toEqual({ deleted: 1_000, batches: 1, interrupted: true, skipped: false });
    expect(await rowsOf()).toBe(500);
  });

  test("AC4: a run that finds no old row writes no CLEAN row", async () => {
    await seedAged(2, 1);

    const result = await activityLogProcessor(fakeJob("retention", {}, "retention-run"));

    expect(result).toEqual({ deleted: 0, batches: 0, interrupted: false, skipped: false });
    expect(await cleanRows()).toBe(0);
    expect(await rowsOf()).toBe(2);
  });

  test("AC5: a run that deletes 3 rows writes one CLEAN row by system@system.local", async () => {
    await seedAged(3, 366);

    await activityLogProcessor(fakeJob("retention", {}, "retention-run"));

    const logs = await prisma.loggingActivity.findMany({ where: { email: "system@system.local", activity: "CLEAN" } });
    expect(logs.length).toBe(1);
    expect(logs[0]?.description).toContain("3");
    expect(await rowsOf()).toBe(0);
  });
});

describe("activityLogProcessor — the legacy wipe job (AC7)", () => {
  test("AC7: a stale wipe job fails as an unknown job and deletes nothing", async () => {
    await seedAged(2, 366);
    await seedAged(1, 1);

    await expect(activityLogProcessor(fakeJob("wipe", {}))).rejects.toThrow(/Unknown activity log job/);

    expect(await rowsOf()).toBe(3);
  });
});
