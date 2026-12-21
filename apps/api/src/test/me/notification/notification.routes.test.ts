import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, test } from "bun:test";
import { randomUUID } from "node:crypto";
import app from "../../../app.js";
import prisma from "../../../config/prisma.js";
import { redisClient } from "../../../config/redis.js";
import { createNotification, notifyAccounts } from "../../../lib/notification.js";
import { encryptAccess } from "../../../lib/paseto.js";
import { startActAsSession } from "../../../lib/rbac/act-as-session.js";
import { ResponseNotificationListSchema, ResponseNotificationSchema, ResponseNotificationUnreadCountSchema } from "@hris/shared/me/notification/notification.schema";
import { cleanupRbacFixtures, createAccountFixture, createRoleFixture } from "../../fixtures/rbac.js";

// BR31, BR32: the bell routes. Self-service under `me/` (S01 exception): own-row scope instead of 403.
const P = `ntf-rt-${Date.now()}`;
const BASE = "/api/app/me/notifications";

type Account = { id: string; email: string };
let reader: Account;
let other: Account;
let actor: Account;
const slugs = {} as Record<"ra" | "rb" | "rc" | "rl" | "oa", string>;

const tokenFor = (account: Account, perms: string[] = [], isSystem = false) =>
    encryptAccess({ sub: account.id, role: "staff", perms, is_system: isSystem, email: account.email });
const getJson = (path: string, token?: string) =>
    app.request(path, { headers: token ? { Authorization: `Bearer ${token}` } : {} });
const postJson = (path: string, body: object, token?: string) =>
    app.request(path, {
        method: "POST",
        headers: { "content-type": "application/json", ...(token ? { Authorization: `Bearer ${token}` } : {}) },
        body: JSON.stringify(body),
    });
const dataOf = async (res: Response): Promise<unknown> => ((await res.json()) as { data: unknown }).data;

async function addNotification(account: Account, title: string, createdAt: Date): Promise<string> {
    const row = await prisma.notification.create({
        data: { slug: `${P}-${randomUUID()}`, account_id: account.id, title, message: `${title} message`, link: "/me", created_at: createdAt },
        select: { slug: true },
    });
    return row.slug;
}

beforeAll(async () => {
    // The actor Role is created first, so its Position has the higher rank (lower number) in the same Division.
    const actorRole = await createRoleFixture(P, "boss", { permissions: ["user:read"] });
    const role = await createRoleFixture(P, "role", { divisionId: actorRole.divisionId, permissions: ["user:read"] });
    const account = async (key: string, roleId: string): Promise<Account> => ({ id: await createAccountFixture(P, key, roleId), email: `${P}-${key}@test.local` });
    reader = await account("reader", role.roleId);
    other = await account("other", role.roleId);
    actor = await account("actor", actorRole.roleId);
    await prisma.actAsGrantDivision.create({ data: { account_id: actor.id, division_id: actorRole.divisionId, granted_by: "dev@test.local" } });
    const t = (minute: number) => new Date(`2026-06-01T10:0${minute}:00.000Z`);
    slugs.ra = await addNotification(reader, "A", t(0));
    // rb and rc share one created_at: the id breaks the tie (order created_at DESC, id DESC).
    slugs.rb = await addNotification(reader, "B", t(1));
    slugs.rc = await addNotification(reader, "C", t(1));
    slugs.rl = await addNotification(reader, "L", t(2));
    slugs.oa = await addNotification(other, "O", t(0));
});
beforeEach(async () => {
    await prisma.notification.updateMany({ where: { slug: { startsWith: P } }, data: { read_at: null } });
    await prisma.loggingActivity.deleteMany({ where: { email: { startsWith: P } } });
});
afterAll(async () => {
    await prisma.notification.deleteMany({ where: { account: { email: { startsWith: P } } } });
    await prisma.actAsGrantDivision.deleteMany({ where: { account: { email: { startsWith: P } } } });
    await cleanupRbacFixtures(P);
});

const readAtOf = async (slug: string): Promise<Date | null> => (await prisma.notification.findUniqueOrThrow({ where: { slug }, select: { read_at: true } })).read_at;
const idOf = async (slug: string): Promise<string> => (await prisma.notification.findUniqueOrThrow({ where: { slug }, select: { id: true } })).id;

describe("401: every route needs a token", () => {
    test("GET /", async () => { expect((await getJson(BASE)).status).toBe(401); });
    test("GET /unread-count", async () => { expect((await getJson(`${BASE}/unread-count`)).status).toBe(401); });
    test("POST /:slug/read", async () => { expect((await postJson(`${BASE}/${slugs.ra}/read`, {})).status).toBe(401); });
});

describe("GET /api/app/me/notifications", () => {
    test("lists own rows newest first: created_at DESC, then id DESC; take defaults to 50", async () => {
        const res = await getJson(BASE, await tokenFor(reader));
        const body = ResponseNotificationListSchema.parse(await dataOf(res));

        expect(res.status).toBe(200);
        const [idB, idC] = [await idOf(slugs.rb), await idOf(slugs.rc)];
        const tied = idB > idC ? [slugs.rb, slugs.rc] : [slugs.rc, slugs.rb];
        expect(body.items.map((item) => item.slug)).toEqual([slugs.rl, ...tied, slugs.ra]);
        expect(body).toMatchObject({ total: 4, page: 1, take: 50 });
    });

    test("the row carries the title, the message, and the link", async () => {
        const body = ResponseNotificationListSchema.parse(await dataOf(await getJson(BASE, await tokenFor(reader))));

        const row = body.items.find((item) => item.slug === slugs.rl);
        expect(row).toMatchObject({ type: "GENERAL", title: "L", message: "L message", link: "/me", read_at: null });
    });

    test("page and take page through the rows in the same order", async () => {
        const token = await tokenFor(reader);

        const page1 = ResponseNotificationListSchema.parse(await dataOf(await getJson(`${BASE}?page=1&take=2`, token)));
        const page2 = ResponseNotificationListSchema.parse(await dataOf(await getJson(`${BASE}?page=2&take=2`, token)));

        expect(page1.items).toHaveLength(2);
        expect(page2.items).toHaveLength(2);
        expect(page1.items[0]!.slug).toBe(slugs.rl);
        expect(page2.items[1]!.slug).toBe(slugs.ra);
        expect(new Set([...page1.items, ...page2.items].map((item) => item.slug)).size).toBe(4);
    });

    test("S01 exception: a token with no permission gets 200 and its own rows, not 403", async () => {
        const res = await getJson(BASE, await tokenFor(reader, []));

        expect(res.status).toBe(200);
        expect(await dataOf(res)).toMatchObject({ total: 4 });
    });

    test("S05: another account's rows are not listed", async () => {
        const body = ResponseNotificationListSchema.parse(await dataOf(await getJson(BASE, await tokenFor(other))));

        expect(body.items.map((item) => item.slug)).toEqual([slugs.oa]);
    });

    test("422 for a bad take and for an unknown query field", async () => {
        const token = await tokenFor(reader);

        expect((await getJson(`${BASE}?take=0`, token)).status).toBe(422);
        expect((await getJson(`${BASE}?account_id=${other.id}`, token)).status).toBe(422);
    });
});

describe("GET /api/app/me/notifications/unread-count", () => {
    test("counts own unread rows", async () => {
        const res = await getJson(`${BASE}/unread-count`, await tokenFor(reader));

        expect(res.status).toBe(200);
        expect(ResponseNotificationUnreadCountSchema.parse(await dataOf(res))).toEqual({ unread_count: 4 });
    });

    test("a read row leaves the count", async () => {
        await prisma.notification.update({ where: { slug: slugs.ra }, data: { read_at: new Date() } });

        const body = ResponseNotificationUnreadCountSchema.parse(await dataOf(await getJson(`${BASE}/unread-count`, await tokenFor(reader))));

        expect(body.unread_count).toBe(3);
    });
});

describe("POST /api/app/me/notifications/:slug/read", () => {
    const activityCount = () => prisma.loggingActivity.count({ where: { email: reader.email, description: { contains: "Notifikasi dibaca" } } });

    test("marks the row read, answers the row, and logs one activity", async () => {
        const res = await postJson(`${BASE}/${slugs.ra}/read`, {}, await tokenFor(reader));
        const row = ResponseNotificationSchema.parse(await dataOf(res));

        expect(res.status).toBe(200);
        expect(row.slug).toBe(slugs.ra);
        expect(row.read_at).not.toBeNull();
        expect(await readAtOf(slugs.ra)).not.toBeNull();
        expect(await activityCount()).toBe(1);
    });

    test("is idempotent: a repeat keeps the first read_at and logs no second activity", async () => {
        const token = await tokenFor(reader);
        await postJson(`${BASE}/${slugs.ra}/read`, {}, token);
        const first = await readAtOf(slugs.ra);

        const res = await postJson(`${BASE}/${slugs.ra}/read`, {}, token);

        expect(res.status).toBe(200);
        expect(ResponseNotificationSchema.parse(await dataOf(res)).read_at?.getTime()).toBe(first!.getTime());
        expect((await readAtOf(slugs.ra))!.getTime()).toBe(first!.getTime());
        expect(await activityCount()).toBe(1);
    });

    test("two parallel mark reads both answer 200 with one read_at and write one activity row", async () => {
        const token = await tokenFor(reader);

        const [first, second] = await Promise.all([
            postJson(`${BASE}/${slugs.rb}/read`, {}, token),
            postJson(`${BASE}/${slugs.rb}/read`, {}, token),
        ]);

        expect([first.status, second.status]).toEqual([200, 200]);
        const stored = await readAtOf(slugs.rb);
        expect(stored).not.toBeNull();
        expect(ResponseNotificationSchema.parse(await dataOf(first)).read_at?.getTime()).toBe(stored!.getTime());
        expect(ResponseNotificationSchema.parse(await dataOf(second)).read_at?.getTime()).toBe(stored!.getTime());
        expect(await activityCount()).toBe(1);
    });

    test("AB6: another account's slug is 404 and its read_at does not change", async () => {
        const res = await postJson(`${BASE}/${slugs.oa}/read`, {}, await tokenFor(reader));

        expect(res.status).toBe(404);
        expect(await readAtOf(slugs.oa)).toBeNull();
        expect(await activityCount()).toBe(0);
    });

    test("an unknown slug is 404", async () => {
        expect((await postJson(`${BASE}/${P}-missing/read`, {}, await tokenFor(reader))).status).toBe(404);
    });
});

describe("AC45: act-as reads the target's bell and never changes its read state", () => {
    afterEach(async () => {
        await redisClient.del(`act-as:session:${actor.id}`);
    });

    async function actAsToken(): Promise<string> {
        const { session } = await startActAsSession(actor.id, reader.id);
        return encryptAccess(
            { sub: reader.id, role: "x", perms: [], is_system: false, email: reader.email, act: { sub: actor.id, email: actor.email, sid: session.sid } },
            { expiresAt: new Date(Date.now() + 10 * 60 * 1000) },
        );
    }

    test("GET / answers 200 with the target's rows, and POST /:slug/read answers 403 ACT_AS_BLOCKED", async () => {
        const token = await actAsToken();

        const list = await getJson(BASE, token);
        expect(list.status).toBe(200);
        expect(ResponseNotificationListSchema.parse(await dataOf(list)).total).toBe(4);

        const res = await postJson(`${BASE}/${slugs.ra}/read`, {}, token);
        expect(res.status).toBe(403);
        expect(((await res.json()) as { code: string }).code).toBe("ACT_AS_BLOCKED");
        expect(await readAtOf(slugs.ra)).toBeNull();
    });
});

describe("lib/notification", () => {
    test("createNotification writes one GENERAL row with the link", async () => {
        const slug = await prisma.$transaction((tx) => createNotification(tx, { account_id: other.id, title: "T", message: "M", link: "/x" }));

        const row = await prisma.notification.findUniqueOrThrow({ where: { slug } });
        expect(row).toMatchObject({ account_id: other.id, type: "GENERAL", title: "T", message: "M", link: "/x", read_at: null });
        await prisma.notification.delete({ where: { slug } });
    });

    test("notifyAccounts writes one row per distinct account", async () => {
        const written = await prisma.$transaction((tx) => notifyAccounts(tx, [other.id, other.id, actor.id], { title: "Bulk", message: "M" }));

        expect(written).toBe(2);
        expect(await prisma.notification.count({ where: { title: "Bulk", account_id: { in: [other.id, actor.id] } } })).toBe(2);
        await prisma.notification.deleteMany({ where: { title: "Bulk" } });
    });
});
