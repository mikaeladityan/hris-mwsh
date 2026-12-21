import { afterAll, beforeEach, describe, expect, test } from "bun:test";
import { Queue } from "bullmq";
import { bullConnection, QUEUES } from "../../config/queue.js";
import { bootstrapActivityLogCleanup } from "../../queues/activity-log.processor.js";
import { flushRedis } from "../setup.js";

// AC6, BR4, J09, ADR 0012 rule 2: a changed repeat pattern is a new BullMQ entry, so the old entry
// stays live until the bootstrap removes it by key. This suite seeds the semiannual wipe entry and
// proves the bootstrap leaves only the daily retention entry, and no delayed wipe job.
// docs/modules/activity-log/flow.md → Worker bootstrap.
const queue = new Queue(QUEUES.ACTIVITY_LOG, { connection: bullConnection });

beforeEach(async () => {
  await flushRedis();
});

afterAll(async () => {
  await queue.close();
});

const repeatablesOf = async () => queue.getRepeatableJobs();
const delayedWipeJobs = async () => (await queue.getDelayed()).filter((job) => job.name === "wipe");

describe("bootstrapActivityLogCleanup (AC6)", () => {
  test("AC6: removes the legacy wipe entry and its delayed job, and adds the daily retention entry", async () => {
    await queue.add("wipe", {}, {
      repeat: { pattern: "0 3 1 1,7 *", tz: "Asia/Jakarta" },
      jobId: "activity-log-cleanup-cron",
    });
    expect((await repeatablesOf()).map((entry) => entry.name)).toEqual(["wipe"]);
    expect((await delayedWipeJobs()).length).toBe(1);

    await bootstrapActivityLogCleanup();

    const entries = await repeatablesOf();
    expect(entries.map((entry) => entry.name)).toEqual(["retention"]);
    expect(entries[0]).toMatchObject({ pattern: "0 3 * * *", tz: "Asia/Jakarta" });
    expect(await delayedWipeJobs()).toEqual([]);
  });

  test("a second bootstrap keeps one retention entry (J09)", async () => {
    await bootstrapActivityLogCleanup();
    await bootstrapActivityLogCleanup();

    const entries = await repeatablesOf();
    expect(entries.length).toBe(1);
    expect(entries[0]?.name).toBe("retention");
  });

  test("a bootstrap with no legacy entry adds only the retention one", async () => {
    await bootstrapActivityLogCleanup();

    const entries = await repeatablesOf();
    expect(entries.map((entry) => entry.name)).toEqual(["retention"]);
    expect(await delayedWipeJobs()).toEqual([]);
  });
});
