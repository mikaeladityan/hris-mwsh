import { afterAll, beforeEach, describe, expect, mock, test } from "bun:test";
import { Hono } from "hono";
import prisma from "../../config/prisma.js";
import { logActivities, logActivitiesFor } from "../../lib/activity-logger.js";
import type { RequestUser } from "../../types/index.js";

// D09, S22: one batch helper writes many activity rows in one statement. Same identity rule (BR12) and same limit as logActivity.
const P = `alb-${Date.now()}`;
const ACTOR = `${P}-budi@test.local`;
const TARGET = `${P}-sari@test.local`;
const PREFIX = `[act-as ${TARGET}] `;

const plainUser: RequestUser = { id: "33333333-3333-4333-8333-333333333333", role: "staff", perms: [], is_system: false, email: ACTOR };
const targetUser: RequestUser = {
    id: "22222222-2222-4222-8222-222222222222", role: "staff", perms: [], is_system: false, email: TARGET,
    act: { id: "11111111-1111-4111-8111-111111111111", email: ACTOR, sid: "sid" },
};

const rows = (email: string) => prisma.loggingActivity.findMany({ where: { email }, orderBy: { id: "asc" } });
// Async hooks that await the query: Bun does not run a Prisma query that a hook only returns (L050).
const clean = async () => {
    await prisma.loggingActivity.deleteMany({ where: { email: { startsWith: P } } });
};
beforeEach(clean);
afterAll(clean);

type CreateMany = typeof prisma.loggingActivity.createMany;
// spyOn does not intercept the PrismaClient 7 proxy, so the delegate property is replaced for one call and restored.
// The wrapper keeps the real delegate, so only `createMany` changes.
async function withCreateMany(replacement: (args: Parameters<CreateMany>[0]) => unknown, run: () => Promise<void>): Promise<void> {
    const original = prisma.loggingActivity;
    Reflect.set(prisma, "loggingActivity", new Proxy(original, {
        get: (target, key, receiver) => (key === "createMany" ? replacement : Reflect.get(target, key, receiver)),
    }));
    try {
        await run();
    } finally {
        Reflect.set(prisma, "loggingActivity", original);
    }
}

describe("logActivitiesFor", () => {
    test("writes one row per entry in the order of the list, with its own activity", async () => {
        await logActivitiesFor(ACTOR, [
            { activity: "CREATE", description: "first" },
            { activity: "UPDATE", description: "second" },
            { activity: "CREATE", description: "third" },
        ]);

        expect((await rows(ACTOR)).map((row) => [row.activity, row.description])).toEqual([
            ["CREATE", "first"],
            ["UPDATE", "second"],
            ["CREATE", "third"],
        ]);
    });

    test("writes all rows in one createMany call", async () => {
        const createMany = mock((args: Parameters<CreateMany>[0]) => Promise.resolve({ count: Array.isArray(args?.data) ? args.data.length : 1 }));

        await withCreateMany(createMany, () =>
            logActivitiesFor(ACTOR, [
                { activity: "CREATE", description: "a" },
                { activity: "CREATE", description: "b" },
            ]));

        expect(createMany).toHaveBeenCalledTimes(1);
        expect(createMany.mock.calls[0]?.[0]?.data).toHaveLength(2);
    });

    test("applies BR12 and the 255 limit to each row", async () => {
        await logActivitiesFor({ email: ACTOR, actAsTargetEmail: TARGET }, [
            { activity: "DELETE", description: "x".repeat(400) },
            { activity: "DELETE", description: "short" },
        ]);

        const [long, short] = await rows(ACTOR);
        expect(long?.description.startsWith(PREFIX)).toBe(true);
        expect(long?.description).toHaveLength(255);
        expect(long?.description.endsWith("...")).toBe(true);
        expect(short?.description).toBe(`${PREFIX}short`);
    });

    test("an empty list writes nothing and does not call the database", async () => {
        const createMany = mock(() => Promise.resolve({ count: 0 }));

        await withCreateMany(createMany, () => logActivitiesFor(ACTOR, []));

        expect(createMany).not.toHaveBeenCalled();
        expect(await rows(ACTOR)).toEqual([]);
    });

    test("is fail-safe: a failed write does not throw", async () => {
        const createMany = mock(() => Promise.reject(new Error("db down")));

        await withCreateMany(createMany, async () => {
            await expect(logActivitiesFor(ACTOR, [{ activity: "CREATE", description: "lost" }])).resolves.toBeUndefined();
        });

        expect(createMany).toHaveBeenCalledTimes(1);
        expect(await rows(ACTOR)).toEqual([]);
    });
});

describe("logActivities", () => {
    test("uses the identity of the request user, with the act-as prefix", async () => {
        const app = new Hono<{ Variables: { user: RequestUser } }>();
        app.get("/x", async (c) => {
            c.set("user", targetUser);
            await logActivities(c, [
                { activity: "CREATE", description: "one" },
                { activity: "UPDATE", description: "two" },
            ]);
            return c.json({ ok: true });
        });

        await app.request("/x");

        expect((await rows(ACTOR)).map((row) => row.description)).toEqual([`${PREFIX}one`, `${PREFIX}two`]);
    });

    test("without act-as the descriptions stay unchanged", async () => {
        const app = new Hono<{ Variables: { user: RequestUser } }>();
        app.get("/x", async (c) => {
            c.set("user", plainUser);
            await logActivities(c, [{ activity: "CREATE", description: "one" }]);
            return c.json({ ok: true });
        });

        await app.request("/x");

        expect((await rows(ACTOR)).map((row) => row.description)).toEqual(["one"]);
    });
});
