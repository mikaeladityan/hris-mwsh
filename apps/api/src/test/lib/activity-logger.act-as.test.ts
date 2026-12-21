import { afterAll, beforeEach, describe, expect, spyOn, test } from "bun:test";
import { Hono } from "hono";
import prisma from "../../config/prisma.js";
import {
    auditIdentityFromJob,
    auditIdentityOf,
    jobActorFields,
    logActivity,
    logActivityFor,
    logActivityForTransaction,
} from "../../lib/activity-logger.js";
import { validate } from "../../lib/validator.js";
import { activityLogProcessor } from "../../queues/activity-log.processor.js";
import { Queue } from "bullmq";
import { enqueueCleanHandler } from "../../modules/application/activity-log/activity-log.controller.js";
import { RequestActivityLogSchema } from "../../modules/application/activity-log/activity-log.schema.js";
import type { RequestUser } from "../../types/index.js";

// BR12 (AC24): in act-as the log holds the real actor's email and starts with "[act-as <target>]".
const P = `aal-${Date.now()}`;
const ACTOR = `${P}-budi@test.local`;
const TARGET = `${P}-sari@test.local`;
const PREFIX = `[act-as ${TARGET}] `;

const targetUser: RequestUser = {
    id: "22222222-2222-4222-8222-222222222222", role: "staff", perms: [], is_system: false, email: TARGET,
    act: { id: "11111111-1111-4111-8111-111111111111", email: ACTOR, sid: "sid" },
};
const plainUser: RequestUser = { id: "33333333-3333-4333-8333-333333333333", role: "staff", perms: [], is_system: false, email: TARGET };

const rows = (email: string) => prisma.loggingActivity.findMany({ where: { email }, orderBy: { id: "asc" } });
// Async hooks that await the query: Bun does not run a Prisma query that a hook only returns (L050).
const clean = async () => {
    await prisma.loggingActivity.deleteMany({ where: { email: { startsWith: P } } });
};
beforeEach(clean);
afterAll(clean);

describe("audit identity", () => {
    test("auditIdentityOf names the actor and the target in act-as, the user otherwise", () => {
        expect(auditIdentityOf(targetUser)).toEqual({ email: ACTOR, actAsTargetEmail: TARGET });
        expect(auditIdentityOf(plainUser)).toEqual({ email: TARGET });
    });

    test("job payload fields round-trip to the same identity", () => {
        expect(jobActorFields(targetUser)).toEqual({ actorEmail: TARGET, actAsActorEmail: ACTOR });
        expect(jobActorFields(plainUser)).toEqual({ actorEmail: TARGET });
        expect(auditIdentityFromJob(jobActorFields(targetUser))).toEqual(auditIdentityOf(targetUser));
        expect(auditIdentityFromJob(jobActorFields(plainUser))).toEqual(auditIdentityOf(plainUser));
    });
});

describe("logging paths", () => {
    test("logActivity writes the actor's email and the prefix in act-as (AC24)", async () => {
        const app = new Hono<{ Variables: { user: RequestUser } }>();
        app.get("/x", async (c) => {
            c.set("user", targetUser);
            await logActivity(c, "UPDATE", "Ubah supplier S1");
            return c.json({ ok: true });
        });

        expect((await app.request("/x")).status).toBe(200);

        const [entry] = await rows(ACTOR);
        expect(entry?.description).toBe(`${PREFIX}Ubah supplier S1`);
        expect(await rows(TARGET)).toHaveLength(0);
    });

    test("logActivity without act-as is unchanged", async () => {
        const app = new Hono<{ Variables: { user: RequestUser } }>();
        app.get("/x", async (c) => {
            c.set("user", plainUser);
            await logActivity(c, "UPDATE", "Ubah supplier S1");
            return c.json({ ok: true });
        });
        await app.request("/x");
        expect((await rows(TARGET))[0]?.description).toBe("Ubah supplier S1");
    });

    test("a bare email stays valid for paths with no act-as session", async () => {
        await logActivityFor(TARGET, "LOGIN", "User logged in");
        expect((await rows(TARGET))[0]?.description).toBe("User logged in");
    });

    test("logActivityFor with an identity applies BR12; the prefix survives the 255 limit", async () => {
        await logActivityFor({ email: ACTOR, actAsTargetEmail: TARGET }, "DELETE", "x".repeat(400));

        const [entry] = await rows(ACTOR);
        expect(entry?.description.startsWith(PREFIX)).toBe(true);
        expect(entry?.description).toHaveLength(255);
        expect(entry?.description.endsWith("...")).toBe(true);
    });

    test("logActivityForTransaction with an identity applies BR12", async () => {
        await prisma.$transaction((tx) =>
            logActivityForTransaction(tx, { email: ACTOR, actAsTargetEmail: TARGET }, "UPDATE", "Reversed receipt"));

        expect((await rows(ACTOR))[0]?.description).toBe(`${PREFIX}Reversed receipt`);
    });
});

describe("queued paths", () => {
    test("the clean job logs with the real actor", async () => {
        await activityLogProcessor({ id: `${P}-job`, name: "clean", data: { mode: "olderThan", days: 36500, actorEmail: TARGET, actAsActorEmail: ACTOR } });

        const [entry] = await rows(ACTOR);
        expect(entry?.activity).toBe("CLEAN");
        expect(entry?.description.startsWith(`${PREFIX}Bersihkan 0`)).toBe(true);
    });

    test("the clean job payload schema keeps working without actAsActorEmail", async () => {
        await activityLogProcessor({ id: `${P}-job2`, name: "clean", data: { mode: "olderThan", days: 36500, actorEmail: TARGET } });
        expect((await rows(TARGET))[0]?.description.startsWith("Bersihkan 0")).toBe(true);
    });
});

describe("enqueue paths put the real actor in the payload", () => {
    test("clean enqueue", async () => {
        // Spy on Queue.prototype like the activity-log route test, not on the queue instance, so the two spies match.
        const add = spyOn(Queue.prototype, "add").mockResolvedValue({} as never);
        const app = new Hono<{ Variables: { user: RequestUser } }>();
        app.post("/clean", async (c, next) => { c.set("user", targetUser); await next(); }, validate("json", RequestActivityLogSchema), enqueueCleanHandler);
        try {
            const res = await app.request("/clean", { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ mode: "olderThan", days: 365 }) });
            expect(res.status).toBe(202);
            expect(add.mock.calls[0]?.[1]).toMatchObject({ actorEmail: TARGET, actAsActorEmail: ACTOR });
        } finally {
            add.mockRestore();
        }
        expect((await rows(ACTOR))[0]?.description.startsWith(PREFIX)).toBe(true);
    });
});
