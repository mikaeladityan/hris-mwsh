import { describe, test, expect, beforeAll, afterAll, afterEach, spyOn } from "bun:test";
import { Queue } from "bullmq";
import prisma from "../../config/prisma.js";
import { redisClient } from "../../config/redis.js";
import app from "../../app.js";
import { encryptAccess } from "../../lib/paseto.js";
import { getAllPermissions } from "../../lib/permissions.js";
import { ResponseActivityLogListSchema } from "@hris/shared/activity-log/activity-log.schema";
import { TEST_STAFF_ID, TEST_SUPERADMIN_ID } from "../setup.js";

// The real queue stays in place: only the two calls the controller makes are spied, so a later
// test file still gets the real module (no mock.module leak).
const addMock = spyOn(Queue.prototype, "add").mockImplementation(
  (async (_name: string, _data: unknown, opts: { jobId?: string }) => ({ id: opts.jobId })) as never,
);
const getJobMock = spyOn(Queue.prototype, "getJob").mockImplementation(
  (async (id: string) =>
    id === "known-job"
      ? { id, getState: async () => "completed", returnvalue: { deleted: 7 } }
      : undefined) as never,
);

const ALL_PERMS = getAllPermissions().map((permission) => permission.key);
let superToken: string;
let noPermToken: string;

beforeAll(async () => {
  superToken = await encryptAccess({ sub: TEST_SUPERADMIN_ID, role: "superadmin", perms: ALL_PERMS, is_system: true, email: "superadmin@test.local" });
  noPermToken = await encryptAccess({ sub: TEST_STAFF_ID, role: "staff", perms: [], is_system: false, email: "staff@test.local" });
});

afterEach(async () => {
  await redisClient.del("activity-log:clean:lock");
  addMock.mockClear();
});

afterAll(() => {
  addMock.mockRestore();
  getJobMock.mockRestore();
});

const auth = (t: string) => ({ Authorization: `Bearer ${t}` });

describe("GET /api/app/activity-logs", () => {
  test("401 without token", async () => {
    expect((await app.request("/api/app/activity-logs")).status).toBe(401);
  });
  test("403 without activity_log:read", async () => {
    expect((await app.request("/api/app/activity-logs", { headers: auth(noPermToken) })).status).toBe(403);
  });
  test("200 returns paginated shape with a boolean total_capped that parses as the shared response", async () => {
    const res = await app.request("/api/app/activity-logs", { headers: auth(superToken) });
    expect(res.status).toBe(200);
    const body = (await res.json()) as { data: { items: unknown[]; total: number; total_capped?: unknown; page: number; take: number } };
    expect(Array.isArray(body.data.items)).toBe(true);
    expect(typeof body.data.total).toBe("number");
    expect(typeof body.data.total_capped).toBe("boolean");
    const parsed = ResponseActivityLogListSchema.safeParse(body.data);
    expect(parsed.success).toBe(true);
    if (parsed.success) expect(typeof parsed.data.total_capped).toBe("boolean");
  });
  test("422 on take over 500", async () => {
    expect((await app.request("/api/app/activity-logs?take=999", { headers: auth(superToken) })).status).toBe(422);
  });
  test("422 VALIDATION_ERROR on a search longer than 100 characters (S22)", async () => {
    const search = encodeURIComponent("a".repeat(101));
    const res = await app.request(`/api/app/activity-logs?search=${search}`, { headers: auth(superToken) });
    expect(res.status).toBe(422);
    const body = (await res.json()) as { code?: string };
    expect(body.code).toBe("VALIDATION_ERROR");
  });
});

describe("POST /api/app/activity-logs/clean", () => {
  test("AC8: 202 enqueues a 365-day clean and returns jobId", async () => {
    const res = await app.request("/api/app/activity-logs/clean", {
      method: "POST",
      headers: { ...auth(superToken), "content-type": "application/json" },
      body: JSON.stringify({ mode: "olderThan", days: 365 }),
    });
    expect(res.status).toBe(202);
    const body = (await res.json()) as { data: { jobId: string } };
    expect(typeof body.data.jobId).toBe("string");
    expect(addMock).toHaveBeenCalledTimes(1);
    const [name, data] = addMock.mock.calls[0] as unknown as [string, Record<string, unknown>];
    expect(name).toBe("clean");
    expect(data).toMatchObject({ mode: "olderThan", days: 365, actorEmail: "superadmin@test.local" });
    const audit = await prisma.loggingActivity.findFirst({
      where: { email: "superadmin@test.local", activity: "CLEAN" },
      orderBy: { id: "desc" },
    });
    expect(audit?.description).toContain("Memulai pembersihan");
    expect(audit?.description).toContain("365");
  });

  test("AC9: 422 VALIDATION_ERROR on days below the 365 floor, and nothing is enqueued", async () => {
    const res = await app.request("/api/app/activity-logs/clean", {
      method: "POST",
      headers: { ...auth(superToken), "content-type": "application/json" },
      body: JSON.stringify({ mode: "olderThan", days: 364 }),
    });
    expect(res.status).toBe(422);
    const body = (await res.json()) as { code?: string };
    expect(body.code).toBe("VALIDATION_ERROR");
    expect(addMock).not.toHaveBeenCalled();
  });

  test("422 VALIDATION_ERROR on days above the 36500 ceiling, and nothing is enqueued", async () => {
    const res = await app.request("/api/app/activity-logs/clean", {
      method: "POST",
      headers: { ...auth(superToken), "content-type": "application/json" },
      body: JSON.stringify({ mode: "olderThan", days: 36501 }),
    });
    expect(res.status).toBe(422);
    const body = (await res.json()) as { code?: string };
    expect(body.code).toBe("VALIDATION_ERROR");
    expect(addMock).not.toHaveBeenCalled();
  });

  test("AC10: 422 VALIDATION_ERROR on the removed mode all, and nothing is enqueued", async () => {
    const res = await app.request("/api/app/activity-logs/clean", {
      method: "POST",
      headers: { ...auth(superToken), "content-type": "application/json" },
      body: JSON.stringify({ mode: "all" }),
    });
    expect(res.status).toBe(422);
    const body = (await res.json()) as { code?: string };
    expect(body.code).toBe("VALIDATION_ERROR");
    expect(addMock).not.toHaveBeenCalled();
  });

  test("409 when a clean is already running (lock held)", async () => {
    await redisClient.set("activity-log:clean:lock", "1", "EX", 600, "NX");
    const res = await app.request("/api/app/activity-logs/clean", {
      method: "POST",
      headers: { ...auth(superToken), "content-type": "application/json" },
      body: JSON.stringify({ mode: "olderThan", days: 365 }),
    });
    expect(res.status).toBe(409);
  });

  test("401 without a token", async () => {
    const res = await app.request("/api/app/activity-logs/clean", {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ mode: "olderThan", days: 365 }),
    });
    expect(res.status).toBe(401);
  });

  test("403 without activity_log:clean", async () => {
    const res = await app.request("/api/app/activity-logs/clean", {
      method: "POST",
      headers: { ...auth(noPermToken), "content-type": "application/json" },
      body: JSON.stringify({ mode: "olderThan", days: 365 }),
    });
    expect(res.status).toBe(403);
  });
});

describe("GET /api/app/activity-logs/clean/:jobId", () => {
  test("404 for unknown job", async () => {
    const res = await app.request("/api/app/activity-logs/clean/missing", { headers: auth(superToken) });
    expect(res.status).toBe(404);
  });
  test("200 returns status and deleted count for known job", async () => {
    const res = await app.request("/api/app/activity-logs/clean/known-job", { headers: auth(superToken) });
    expect(res.status).toBe(200);
    const body = (await res.json()) as { data: { jobId: string; status: string; deleted?: number } };
    expect(body.data.status).toBe("completed");
    expect(body.data.deleted).toBe(7);
  });
  test("401 without a token", async () => {
    const res = await app.request("/api/app/activity-logs/clean/known-job");
    expect(res.status).toBe(401);
  });
  test("403 without activity_log:clean", async () => {
    const res = await app.request("/api/app/activity-logs/clean/known-job", { headers: auth(noPermToken) });
    expect(res.status).toBe(403);
  });
});
