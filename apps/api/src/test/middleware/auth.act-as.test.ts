import { afterAll, afterEach, beforeAll, describe, expect, spyOn, test } from "bun:test";
import pg from "pg";
import { Hono } from "hono";
import realApp from "../../app.js";
import prisma from "../../config/prisma.js";
import { redisClient } from "../../config/redis.js";
import { encryptAccess } from "../../lib/paseto.js";
import { startActAsSession, readActAsSession, type ActAsSession } from "../../lib/rbac/act-as-session.js";
import { authenticate } from "../../middleware/auth.js";
import { errorHandler } from "../../middleware/error.handler.js";
import { requirePerm } from "../../middleware/permission.js";
import type { RequestUser } from "../../types/index.js";
import { cleanupRbacFixtures } from "../fixtures/rbac.js";

// BR6, BR9, BR10; AC13, AC14, AC20, AC21, AC22; AB6, AB7, AB11 (docs/modules/act-as/README.md).
const P = `aau-${Date.now()}`;
const ids: Record<string, string> = {};
const email = (key: string) => `${P}-${key}@test.local`;
const acc = (key: string) => ids[`acc:${key}`]!;

const app = new Hono<{ Variables: { user: RequestUser } }>();
app.onError(errorHandler);
app.use(authenticate);
app.get("/who", (c) => c.json(c.get("user")));
app.get("/guarded", requirePerm("activity_log:read"), (c) => c.json({ ok: true }));
app.get("/incoming", requirePerm("user:read"), (c) => c.json({ ok: true }));

async function division(key: string, parentKey?: string) {
    ids[`div:${key}`] = (await prisma.division.create({
        data: { name: `${P} ${key}`, slug: `${P}-${key}`, parent_id: parentKey ? ids[`div:${parentKey}`]! : null },
        select: { id: true },
    })).id;
}
async function position(key: string, rank: number | null, isSystem = false) {
    ids[`pos:${key}`] = (await prisma.position.create({
        data: { name: `${P} ${key}`, slug: `${P}-${key}`, rank, is_system: isSystem },
        select: { id: true },
    })).id;
}
async function account(key: string, divisionKey: string, positionKey: string, permissions: string[] = []) {
    const division_id = ids[`div:${divisionKey}`]!;
    const position_id = ids[`pos:${positionKey}`]!;
    const role = await prisma.role.upsert({
        where: { division_id_position_id: { division_id, position_id } },
        create: { slug: `${P}-${divisionKey}-${positionKey}`, division_id, position_id, permissions },
        update: {},
        select: { id: true },
    });
    ids[`acc:${key}`] = (await prisma.account.create({
        data: { email: email(key), password: "x", status: "ACTIVE", role_id: role.id, user: { create: { first_name: key } } },
        select: { id: true },
    })).id;
}

type Started = { session: ActAsSession; token: string };
/** Start a session in Redis and mint its token (the start endpoint does the same in T13). */
async function startAs(actorKey: string, targetKey: string, claimOverrides: Record<string, unknown> = {}, now = new Date()): Promise<Started> {
    const { session } = await startActAsSession(acc(actorKey), acc(targetKey), now);
    const token = await encryptAccess(
        {
            sub: acc(targetKey), role: "forged", perms: ["activity_log:read"], is_system: true, email: email(targetKey),
            act: { sub: acc(actorKey), email: email(actorKey), sid: session.sid },
            ...claimOverrides,
        },
        { expiresAt: new Date(Date.now() + 30 * 60 * 1000) },
    );
    return { session, token };
}
const get = (path: string, token: string) => app.request(path, { headers: { Authorization: `Bearer ${token}` } });
const code = async (res: Response) => ((await res.json()) as { code: string }).code;
const endEntries = () => prisma.loggingActivity.findMany({ where: { email: { startsWith: P }, activity: "LOGOUT" } });

beforeAll(async () => {
    await division("ops");
    await division("gudang", "ops");
    await division("purch");
    await position("manager", 1_000_002);
    await position("staff", 1_000_004);
    await position("sys", null, true);
    await account("budi", "ops", "manager");
    await account("sari", "gudang", "staff", ["user:read"]);
    await account("tono", "purch", "staff", []);
    await account("dev", "ops", "sys");
});
afterEach(async () => {
    for (const key of ["budi", "dev"]) await redisClient.del(`act-as:session:${acc(key)}`);
    await prisma.actAsGrantDivision.deleteMany({ where: { account: { email: { startsWith: P } } } });
    await prisma.loggingActivity.deleteMany({ where: { email: { startsWith: P } } });
});
afterAll(() => cleanupRbacFixtures(P));
const grantBudi = () => prisma.actAsGrantDivision.create({ data: { account_id: acc("budi"), division_id: ids["div:ops"]!, granted_by: "dev@test.local" } });

describe("a valid act-as token (BR6)", () => {
    test("resolves to the target, with permission keys from the database, not from the token", async () => {
        await grantBudi();
        const { session, token } = await startAs("budi", "sari");

        const res = await get("/who", token);

        expect(res.status).toBe(200);
        const user = (await res.json()) as RequestUser;
        expect(user.id).toBe(acc("sari"));
        expect(user.email).toBe(email("sari"));
        expect(user.is_system).toBe(false);
        expect(user.role).toBe(`${P}-gudang-staff`);
        expect(user.perms).toEqual(["user:read"]);
        expect(user.act).toEqual({ id: acc("budi"), email: email("budi"), sid: session.sid });
    });

    test("uses the target's keys: 200 on a key the target holds, 403 on one it lacks (AC13)", async () => {
        await grantBudi();
        const { token } = await startAs("budi", "sari");

        expect((await get("/incoming", token)).status).toBe(200);
        expect((await get("/guarded", token)).status).toBe(403);
    });

    test("a system actor gets no system bypass (AC14)", async () => {
        const { token } = await startAs("dev", "tono");

        const res = await get("/guarded", token);

        expect(res.status).toBe(403);
    });
});

describe("a session that ended (BR9, BR10)", () => {
    test("no Redis key: 401 ACT_AS_ENDED", async () => {
        await grantBudi();
        const { token } = await startAs("budi", "sari");
        await redisClient.del(`act-as:session:${acc("budi")}`);

        const res = await get("/who", token);

        expect(res.status).toBe(401);
        expect(await code(res)).toBe("ACT_AS_ENDED");
    });

    test("a replaced session: the old token has an old sid (401)", async () => {
        await grantBudi();
        const first = await startAs("budi", "sari");
        await startActAsSession(acc("budi"), acc("sari"));

        const res = await get("/who", first.token);

        expect(res.status).toBe(401);
        expect(await code(res)).toBe("ACT_AS_ENDED");
    });

    test("a token whose target differs from the session target (401)", async () => {
        await grantBudi();
        const { session } = await startAs("budi", "sari");
        const token = await encryptAccess(
            { sub: acc("tono"), role: "x", perms: [], is_system: false, email: email("tono"), act: { sub: acc("budi"), email: email("budi"), sid: session.sid } },
            { expiresAt: new Date(Date.now() + 60_000) },
        );

        expect((await get("/who", token)).status).toBe(401);
    });

    test("past expires_at but the key still exists: 401, and the key stays for the web app to end (AC20, AB7)", async () => {
        await grantBudi();
        const { token } = await startAs("budi", "sari", {}, new Date(Date.now() - 2 * 60 * 60 * 1000));

        const res = await get("/who", token);

        expect(res.status).toBe(401);
        expect(await code(res)).toBe("ACT_AS_ENDED");
        expect(await readActAsSession(acc("budi"))).not.toBeNull();
    });

    test("an expired token is refused (AB7)", async () => {
        await grantBudi();
        const { session } = await startAs("budi", "sari");
        const token = await encryptAccess(
            { sub: acc("sari"), role: "x", perms: [], is_system: false, email: email("sari"), act: { sub: acc("budi"), email: email("budi"), sid: session.sid } },
            { expiresAt: new Date(Date.now() - 1000) },
        );

        expect((await get("/who", token)).status).toBe(401);
    });

    test("a tampered token fails to decrypt (AB11)", async () => {
        await grantBudi();
        const { token } = await startAs("budi", "sari");

        const res = await get("/who", `${token.slice(0, -4)}AAAA`);

        expect(res.status).toBe(401);
    });

    test("Redis down: the check fails closed (401)", async () => {
        await grantBudi();
        const { token } = await startAs("budi", "sari");
        const spy = spyOn(redisClient, "get").mockRejectedValue(new Error("redis down"));
        try {
            const res = await get("/who", token);
            expect(res.status).toBe(401);
            expect(await code(res)).toBe("ACT_AS_ENDED");
        } finally {
            spy.mockRestore();
        }
    });
});

describe("BR10: the database is checked on every request", () => {
    test("grant revoked: the next request is refused, the key is gone, one end entry (AC21, AB6)", async () => {
        await grantBudi();
        const { token } = await startAs("budi", "sari");
        expect((await get("/who", token)).status).toBe(200);
        await prisma.actAsGrantDivision.deleteMany({ where: { account_id: acc("budi") } });

        const responses = await Promise.all([get("/who", token), get("/who", token)]);

        expect(responses.map((res) => res.status)).toEqual([401, 401]);
        expect(await code(responses[0]!)).toBe("ACT_AS_ENDED");
        expect(await readActAsSession(acc("budi"))).toBeNull();
        const entries = await endEntries();
        expect(entries).toHaveLength(1);
        expect(entries[0]!.email).toBe(email("budi"));
        expect(entries[0]!.description).toContain(email("sari"));
        expect(entries[0]!.description).toContain("(tidak berhak lagi)");
    });

    test("target moved to a Division outside the grant (AC22)", async () => {
        await grantBudi();
        const { token } = await startAs("budi", "sari");
        const purchRole = await prisma.role.findFirstOrThrow({ where: { slug: `${P}-purch-staff` }, select: { id: true } });
        const original = await prisma.account.findUniqueOrThrow({ where: { id: acc("sari") }, select: { role_id: true } });
        await prisma.account.update({ where: { id: acc("sari") }, data: { role_id: purchRole.id } });
        try {
            const res = await get("/who", token);
            expect(res.status).toBe(401);
            expect(await code(res)).toBe("ACT_AS_ENDED");
        } finally {
            await prisma.account.update({ where: { id: acc("sari") }, data: { role_id: original.role_id } });
        }
    });

    test("target suspended, or actor suspended", async () => {
        await grantBudi();
        const first = await startAs("budi", "sari");
        await prisma.account.update({ where: { id: acc("sari") }, data: { status: "SUSPENDED" } });
        try {
            expect((await get("/who", first.token)).status).toBe(401);
        } finally {
            await prisma.account.update({ where: { id: acc("sari") }, data: { status: "ACTIVE" } });
        }

        const second = await startAs("budi", "sari");
        await prisma.account.update({ where: { id: acc("budi") }, data: { status: "SUSPENDED" } });
        try {
            expect((await get("/who", second.token)).status).toBe(401);
        } finally {
            await prisma.account.update({ where: { id: acc("budi") }, data: { status: "ACTIVE" } });
        }
    });

    test("a system actor needs no grant (BR5), but never reaches a system target", async () => {
        const ok = await startAs("dev", "tono");
        expect((await get("/who", ok.token)).status).toBe(200);

        const bad = await startAs("dev", "budi");
        await prisma.account.update({ where: { id: acc("budi") }, data: { role_id: (await prisma.account.findUniqueOrThrow({ where: { id: acc("dev") }, select: { role_id: true } })).role_id } });
        try {
            expect((await get("/who", bad.token)).status).toBe(401);
        } finally {
            const staffRole = await prisma.role.findFirstOrThrow({ where: { slug: `${P}-ops-manager` }, select: { id: true } });
            await prisma.account.update({ where: { id: acc("budi") }, data: { role_id: staffRole.id } });
        }
    });
});

describe("a normal token (no regression)", () => {
    test("runs one account statement and no Redis read (BR4, BR5)", async () => {
        const token = await encryptAccess({ sub: acc("sari"), role: "r", perms: ["activity_log:read"], is_system: false, email: email("sari") });
        const redisGet = spyOn(redisClient, "get");
        const redisMget = spyOn(redisClient, "mget");
        const queries = spyOn(pg.Client.prototype, "query");
        try {
            const res = await get("/guarded", token);
            expect(res.status).toBe(200);
            expect(redisGet).not.toHaveBeenCalled();
            expect(redisMget).not.toHaveBeenCalled();
            // The revocation check is the one statement of `authenticate` (N1).
            expect(queries.mock.calls.length).toBe(1);
        } finally {
            redisGet.mockRestore();
            redisMget.mockRestore();
            queries.mockRestore();
        }
        expect(((await (await get("/who", token)).json()) as RequestUser).act).toBeUndefined();
    });
});

describe("D09: the act-as check", () => {
    test("reads Redis once and runs a fixed set of queries per request", async () => {
        await grantBudi();
        const { token } = await startAs("budi", "sari");
        const redisGet = spyOn(redisClient, "get");
        const queries = spyOn(pg.Client.prototype, "query");
        try {
            await get("/who", token);
            const queriesForOne = queries.mock.calls.length;
            await get("/who", token);
            expect(redisGet).toHaveBeenCalledTimes(2);
            expect(queries.mock.calls.length).toBe(queriesForOne * 2);
            expect(queriesForOne).toBeLessThanOrEqual(13);
        } finally {
            redisGet.mockRestore();
            queries.mockRestore();
        }
    });
});

// V3 (fe security evidence): the web app reads the session user from GET /api/auth/me (BR6).
describe("GET /api/auth/me with an act-as token", () => {
    const me = (token: string) => realApp.request("/api/auth/me", { headers: { Authorization: `Bearer ${token}` } });
    type MeBody = { data: { account: { id: string; email: string; permissions: string[]; is_system: boolean } } };

    test("answers as Sari with the keys read from the database, not from the token (BR6)", async () => {
        await grantBudi();
        const { token } = await startAs("budi", "sari"); // the token claims perms ["activity_log:read"] and is_system true
        const role = await prisma.role.findFirstOrThrow({ where: { slug: `${P}-gudang-staff` }, select: { id: true, permissions: true } });
        await prisma.role.update({ where: { id: role.id }, data: { permissions: ["user:read", "master:user:read"] } });
        try {
            const res = await me(token);

            expect(res.status).toBe(200);
            const { account } = ((await res.json()) as MeBody).data;
            expect(account.id).toBe(acc("sari"));
            expect(account.email).toBe(email("sari"));
            expect([...account.permissions].sort()).toEqual(["master:user:read", "user:read"]);
            expect(account.is_system).toBe(false);
        } finally {
            await prisma.role.update({ where: { id: role.id }, data: { permissions: role.permissions } });
        }
    });

    test("answers 401 ACT_AS_ENDED after the grant is revoked", async () => {
        await grantBudi();
        const { token } = await startAs("budi", "sari");
        expect((await me(token)).status).toBe(200);
        await prisma.actAsGrantDivision.deleteMany({ where: { account_id: acc("budi") } });

        const res = await me(token);

        expect(res.status).toBe(401);
        expect(await code(res)).toBe("ACT_AS_ENDED");
    });
});

// CODE branch r1, group A: a token past its `exp` still ends its session (cleanup on the expiry path).
describe("an expired act-as token ends its session", () => {
    const expiredToken = async (sid: string) => encryptAccess(
        { sub: acc("sari"), role: "x", perms: [], is_system: false, email: email("sari"), act: { sub: acc("budi"), email: email("budi"), sid } },
        { expiresAt: new Date(Date.now() - 1000) },
    );

    test("401 ACT_AS_ENDED, the key is gone, one end entry (waktu habis) with the actor's email", async () => {
        await grantBudi();
        const { session } = await startAs("budi", "sari");

        const res = await get("/who", await expiredToken(session.sid));

        expect(res.status).toBe(401);
        expect(await code(res)).toBe("ACT_AS_ENDED");
        expect(await readActAsSession(acc("budi"))).toBeNull();
        const entries = await endEntries();
        expect(entries).toHaveLength(1);
        expect(entries[0]!.email).toBe(email("budi"));
        expect(entries[0]!.description).toBe(`Selesai act-as sebagai ${email("sari")} (waktu habis)`);
    });

    test("two parallel expired requests write one entry", async () => {
        await grantBudi();
        const { session } = await startAs("budi", "sari");
        const token = await expiredToken(session.sid);

        const responses = await Promise.all([get("/who", token), get("/who", token)]);

        expect(responses.map((res) => res.status)).toEqual([401, 401]);
        expect(await endEntries()).toHaveLength(1);
    });

    test("an old sid does not end the newer session", async () => {
        await grantBudi();
        const first = await startAs("budi", "sari");
        const second = await startAs("budi", "sari");

        const res = await get("/who", await expiredToken(first.session.sid));

        expect(res.status).toBe(401);
        expect((await readActAsSession(acc("budi")))?.sid).toBe(second.session.sid);
        expect(await endEntries()).toHaveLength(0);
    });

    test("an expired normal token stays 401 UNAUTHORIZED", async () => {
        const token = await encryptAccess({ sub: acc("sari"), role: "r", perms: [], is_system: false, email: email("sari") }, { expiresAt: new Date(Date.now() - 1000) });

        const res = await get("/who", token);

        expect(res.status).toBe(401);
        expect(await code(res)).toBe("UNAUTHORIZED");
    });

    test("a tampered token stays 401 UNAUTHORIZED and ends nothing", async () => {
        await grantBudi();
        const { token } = await startAs("budi", "sari");

        const res = await get("/who", `${token.slice(0, -4)}AAAA`);

        expect(res.status).toBe(401);
        expect(await code(res)).toBe("UNAUTHORIZED");
        expect(await readActAsSession(acc("budi"))).not.toBeNull();
    });
});
