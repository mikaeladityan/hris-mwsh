import { describe, test, expect, beforeEach } from "bun:test";
import { randomUUID } from "node:crypto";
import { MAX_LIST_WINDOW } from "@hris/shared/lib/boundary";
import prisma from "../../config/prisma.js";
import { listActivityLogs, pruneActivityLogs } from "../../modules/application/activity-log/activity-log.service.js";

const DAY = 24 * 60 * 60 * 1000;
const EMAIL = "svc-actlog@test.local";

/** Every case owns its rows by a unique email: other suites write activity rows to the same database. */
function uniqueEmail(label: string): string {
  return `albc-${label}-${randomUUID()}@test.local`;
}

async function seed() {
  await prisma.loggingActivity.deleteMany();
  await prisma.loggingActivity.createMany({
    data: [
      { email: EMAIL, activity: "LOGIN",  description: "recent login",  created_at: new Date(Date.now() - 1 * DAY) },
      { email: EMAIL, activity: "UPDATE", description: "mid update",    created_at: new Date(Date.now() - 10 * DAY) },
      { email: EMAIL, activity: "DELETE", description: "old delete",    created_at: new Date(Date.now() - 40 * DAY) },
    ],
  });
}

/** `count` rows of one email, `ageDays` before now. */
async function seedAged(email: string, count: number, ageDays: number): Promise<void> {
  await prisma.loggingActivity.createMany({
    data: Array.from({ length: count }, (_unused, index) => ({
      email,
      activity: "LOGIN" as const,
      description: `aged ${index}`,
      created_at: new Date(Date.now() - ageDays * DAY),
    })),
  });
}

describe("listActivityLogs", () => {
  beforeEach(seed);

  test("filters by activity and returns newest first", async () => {
    const res = await listActivityLogs({ email: EMAIL, activity: "DELETE" });
    expect(res.items.every((i) => i.activity === "DELETE")).toBe(true);
    expect(res.items[0]?.description).toBe("old delete");
  });

  test("paginates with page/take and reports total", async () => {
    const res = await listActivityLogs({ email: EMAIL, page: 1, take: 2 });
    expect(res.items.length).toBe(2);
    expect(res.total).toBeGreaterThanOrEqual(3);
    expect(res.page).toBe(1);
    expect(res.take).toBe(2);
  });

  test("date_to is an exclusive next-day boundary", async () => {
    const boundaryEmail = "svc-actlog-boundary@test.local";
    await prisma.loggingActivity.deleteMany({ where: { email: boundaryEmail } });
    await prisma.loggingActivity.createMany({
      data: [
        { email: boundaryEmail, activity: "LOGIN", description: "selected day", created_at: new Date("2026-01-01T12:00:00.000Z") },
        { email: boundaryEmail, activity: "LOGIN", description: "next day boundary", created_at: new Date("2026-01-02T00:00:00.000Z") },
      ],
    });

    const result = await listActivityLogs({
      email: boundaryEmail,
      date_to: new Date("2026-01-02T00:00:00.000Z"),
    });

    expect(result.items.map((item) => item.description)).toEqual(["selected day"]);
    await prisma.loggingActivity.deleteMany({ where: { email: boundaryEmail } });
  });
});

describe("listActivityLogs: stable order and bounded count", () => {
  // A clean table per case keeps the count cases exact and short.
  beforeEach(async () => {
    await prisma.loggingActivity.deleteMany();
  });

  /** `count` rows for one email, newest first, one minute apart from `newestAt`. */
  async function seedSeries(email: string, count: number, newestAt = Date.now()): Promise<number[]> {
    await prisma.loggingActivity.createMany({
      data: Array.from({ length: count }, (_unused, index) => ({
        email,
        activity: "LOGIN" as const,
        description: `${email} row ${index}`,
        created_at: new Date(newestAt - index * 60_000),
      })),
    });
    const rows = await prisma.loggingActivity.findMany({
      where: { email },
      orderBy: { id: "asc" },
      select: { id: true },
    });
    return rows.map((row) => row.id);
  }

  test("AC12: equal created_at orders by id descending across page 1 and page 2", async () => {
    const email = uniqueEmail("ac12");
    const moment = new Date("2026-02-01T08:00:00.000Z");
    await prisma.loggingActivity.createMany({
      data: Array.from({ length: 3 }, (_unused, index) => ({
        email,
        activity: "LOGIN" as const,
        description: `tie ${index}`,
        created_at: moment,
      })),
    });
    const ids = (await prisma.loggingActivity.findMany({
      where: { email },
      orderBy: { id: "asc" },
      select: { id: true },
    })).map((row) => row.id);

    const page1 = await listActivityLogs({ email, page: 1, take: 2 });
    const page2 = await listActivityLogs({ email, page: 2, take: 2 });

    expect(ids).toHaveLength(3);
    expect(page1.items.map((item) => item.id)).toEqual([...ids].reverse().slice(0, 2));
    expect(page2.items.map((item) => item.id)).toEqual(ids.slice(0, 1));
  });

  test("AC13: the last page holds the remaining row and the next page is empty with the exact total", async () => {
    const email = uniqueEmail("ac13");
    await seedSeries(email, 5);

    const page3 = await listActivityLogs({ email, page: 3, take: 2 });
    const page4 = await listActivityLogs({ email, page: 4, take: 2 });

    expect(page3.items).toHaveLength(1);
    expect(page4.items).toHaveLength(0);
    expect(page4.total).toBe(5);
    expect(page4.total_capped).toBe(false);
  });

  test("AC14: a row written between pages repeats the page-edge row and skips none", async () => {
    const email = uniqueEmail("ac14");
    const ids = await seedSeries(email, 3);

    const page1 = await listActivityLogs({ email, page: 1, take: 2 });
    await prisma.loggingActivity.create({
      data: { email, activity: "LOGIN", description: "row 13", created_at: new Date() },
    });
    const page2 = await listActivityLogs({ email, page: 2, take: 2 });

    expect(page1.items.map((item) => item.id)).toEqual(ids.slice(0, 2));
    expect(page2.items.map((item) => item.id)).toEqual(ids.slice(1, 3));
  });

  test("AC15: a retention delete between pages shifts the next page without a gap", async () => {
    const email = uniqueEmail("ac15");
    const now = Date.now();
    await prisma.loggingActivity.createMany({
      data: [
        { email, activity: "LOGIN" as const, description: "row 12", created_at: new Date(now - 1 * 3_600_000) },
        { email, activity: "LOGIN" as const, description: "row 11", created_at: new Date(now - 2 * 3_600_000) },
        { email, activity: "LOGIN" as const, description: "row 10", created_at: new Date(now - 3 * 3_600_000) },
        { email, activity: "LOGIN" as const, description: "row 9", created_at: new Date(now - 366 * DAY) },
      ],
    });

    const page1 = await listActivityLogs({ email, page: 1, take: 2 });
    expect(page1.items.map((item) => item.description)).toEqual(["row 12", "row 11"]);

    // The daily retention job deletes row 9, the row below page 2.
    const pruned = await pruneActivityLogs({ days: 365 });
    expect(pruned.deleted).toBe(1);

    const page2 = await listActivityLogs({ email, page: 2, take: 2 });
    expect(page2.items.map((item) => item.description)).toEqual(["row 10"]);
  });

  test("AC16: 10,001 matching rows report total 10,000 and total_capped true", async () => {
    const email = uniqueEmail("ac16");
    await prisma.loggingActivity.createMany({
      data: Array.from({ length: MAX_LIST_WINDOW + 1 }, (_unused, index) => ({
        email,
        activity: "LOGIN" as const,
        description: `bulk ${index}`,
        created_at: new Date(Date.now() - index * 1_000),
      })),
    });

    const page = await listActivityLogs({ email, take: 20 });

    expect(page.items).toHaveLength(20);
    expect(page.total).toBe(MAX_LIST_WINDOW);
    expect(page.total_capped).toBe(true);
  });

  test("AC17: exactly 10,000 matching rows report an exact total and total_capped false", async () => {
    const email = uniqueEmail("ac17");
    await prisma.loggingActivity.createMany({
      data: Array.from({ length: MAX_LIST_WINDOW }, (_unused, index) => ({
        email,
        activity: "LOGIN" as const,
        description: `bulk ${index}`,
        created_at: new Date(Date.now() - index * 1_000),
      })),
    });

    const page = await listActivityLogs({ email, take: 20 });

    expect(page.items).toHaveLength(20);
    expect(page.total).toBe(MAX_LIST_WINDOW);
    expect(page.total_capped).toBe(false);
  });

  test("AC27: 10,001 matching descriptions report total 10,000 and total_capped true with search", async () => {
    const email = uniqueEmail("ac27");
    const needle = `qzalbc27${randomUUID().slice(0, 8)}`;
    await prisma.loggingActivity.createMany({
      data: Array.from({ length: MAX_LIST_WINDOW + 1 }, (_unused, index) => ({
        email,
        activity: "UPDATE" as const,
        description: `${needle} note ${index}`,
        created_at: new Date(Date.now() - index * 1_000),
      })),
    });

    const page = await listActivityLogs({ search: needle, take: 20 });

    expect(page.items).toHaveLength(20);
    expect(page.items.every((item) => item.description.includes(needle))).toBe(true);
    expect(page.total).toBe(MAX_LIST_WINDOW);
    expect(page.total_capped).toBe(true);
  });

  test("AC18: no matching row gives empty items, total 0, and total_capped false", async () => {
    const page = await listActivityLogs({ email: uniqueEmail("ac18-empty") });

    expect(page.items).toEqual([]);
    expect(page.total).toBe(0);
    expect(page.total_capped).toBe(false);
  });

  test("AC19: the activity filter applies to the rows and to the count", async () => {
    const email = uniqueEmail("ac19");
    await prisma.loggingActivity.createMany({
      data: Array.from({ length: 20_000 }, (_unused, index) => ({
        email,
        activity: (index < 30 ? "LOGIN" : "UPDATE") as "LOGIN" | "UPDATE",
        description: `row ${index}`,
        created_at: new Date(Date.now() - index * 1_000),
      })),
    });

    const page = await listActivityLogs({ email, activity: "LOGIN", take: 20 });

    expect(page.total).toBe(30);
    expect(page.total_capped).toBe(false);
    expect(page.items).toHaveLength(20);
    expect(page.items.every((item) => item.activity === "LOGIN")).toBe(true);
  });

  test("AC26 search: the description filter applies to the rows and to the count", async () => {
    const email = uniqueEmail("ac26-search");
    const needle = `qzalbc${randomUUID().slice(0, 8)}`;
    await prisma.loggingActivity.createMany({
      data: Array.from({ length: 20_000 }, (_unused, index) => ({
        email,
        activity: "UPDATE" as const,
        description: index < 30 ? `${needle} note ${index}` : `note ${index}`,
        created_at: new Date(Date.now() - index * 1_000),
      })),
    });

    const page = await listActivityLogs({ email, search: needle, take: 20 });

    expect(page.total).toBe(30);
    expect(page.total_capped).toBe(false);
    expect(page.items.every((item) => item.description.includes(needle))).toBe(true);
  });

  test("AC26 email: the email filter applies to the rows and to the count", async () => {
    const needleEmail = uniqueEmail("ac26-email-match");
    const otherEmail = uniqueEmail("ac26-email-other");
    await prisma.loggingActivity.createMany({
      data: Array.from({ length: 20_000 }, (_unused, index) => ({
        email: index < 30 ? needleEmail : otherEmail,
        activity: "UPDATE" as const,
        description: `row ${index}`,
        created_at: new Date(Date.now() - index * 1_000),
      })),
    });

    const page = await listActivityLogs({ email: needleEmail, take: 20 });

    expect(page.total).toBe(30);
    expect(page.total_capped).toBe(false);
    expect(page.items.every((item) => item.email.includes(needleEmail))).toBe(true);
  });

  test("AC26 date range: the date filter applies to the rows and to the count", async () => {
    const email = uniqueEmail("ac26-date");
    const dateFrom = new Date("2026-01-01T00:00:00.000Z");
    const dateTo = new Date("2026-02-01T00:00:00.000Z");
    await prisma.loggingActivity.createMany({
      data: Array.from({ length: 20_000 }, (_unused, index) => ({
        email,
        activity: "UPDATE" as const,
        description: `row ${index}`,
        created_at:
          index < 30
            ? new Date(dateFrom.getTime() + (index + 1) * 3_600_000)
            : new Date(Date.UTC(2025, 5, 1) + index * 60_000),
      })),
    });

    const page = await listActivityLogs({ email, date_from: dateFrom, date_to: dateTo, take: 20 });

    expect(page.total).toBe(30);
    expect(page.total_capped).toBe(false);
    expect(page.items.every((item) => item.created_at >= dateFrom && item.created_at < dateTo)).toBe(true);
  });
});

describe("pruneActivityLogs", () => {
  beforeEach(seed);

  test("AC1: a row of 364 days stays and a row of 366 days is gone", async () => {
    const email = "svc-actlog-ac1@test.local";
    await prisma.loggingActivity.createMany({
      data: [
        { email, activity: "LOGIN", description: "inside the window", created_at: new Date(Date.now() - 364 * DAY) },
        { email, activity: "LOGIN", description: "outside the window", created_at: new Date(Date.now() - 366 * DAY) },
      ],
    });

    const result = await pruneActivityLogs({ days: 365 });

    expect(result.deleted).toBe(1);
    const left = await prisma.loggingActivity.findMany({ where: { email }, select: { description: true } });
    expect(left.map((row) => row.description)).toEqual(["inside the window"]);
  });

  test("AC2: 2 500 old rows are deleted in three batches of 1000 + 1000 + 500", async () => {
    await seedAged("svc-actlog-ac2@test.local", 2_500, 366);

    const result = await pruneActivityLogs({ days: 365 });

    expect(result).toEqual({ deleted: 2_500, batches: 3, interrupted: false });
    expect(await prisma.loggingActivity.count({ where: { created_at: { lt: new Date(Date.now() - 365 * DAY) } } })).toBe(0);
  });

  test("stops before its next batch when the lock is no longer ours", async () => {
    await seedAged("svc-actlog-gate@test.local", 1_500, 366);
    let calls = 0;

    const result = await pruneActivityLogs({
      days: 365,
      keepLock: () => {
        calls += 1;
        return calls <= 1;
      },
    });

    expect(result).toEqual({ deleted: 1_000, batches: 1, interrupted: true });
    // The second gate call refused, so the remaining 500 rows stay.
    expect(await prisma.loggingActivity.count({ where: { email: "svc-actlog-gate@test.local" } })).toBe(500);
  });

  test("a gate that throws stops the run instead of failing it", async () => {
    await seedAged("svc-actlog-throw@test.local", 10, 366);

    const result = await pruneActivityLogs({
      days: 365,
      keepLock: () => {
        throw new Error("renewal failed");
      },
    });

    expect(result).toEqual({ deleted: 0, batches: 0, interrupted: true });
    expect(await prisma.loggingActivity.count({ where: { email: "svc-actlog-throw@test.local" } })).toBe(10);
  });

  test("deletes nothing when no row is older than the window", async () => {
    const result = await pruneActivityLogs({ days: 365 });

    expect(result).toEqual({ deleted: 0, batches: 0, interrupted: false });
    expect(await prisma.loggingActivity.count()).toBe(3);
  });
});
