import { afterAll, afterEach, beforeAll, describe, expect, spyOn, test } from "bun:test";
import pg from "pg";
import prisma from "../../../config/prisma.js";
import { redisClient } from "../../../config/redis.js";
import app from "../../../app.js";
import { decryptAccess, encryptAccess } from "../../../lib/paseto.js";
import { readActAsSession, startActAsSession } from "../../../lib/rbac/act-as-session.js";
import {
    endSession,
    getStatus,
    listTargets,
    resumeSession,
    startSession,
} from "../../../modules/application/me/act-as/act-as.service.js";
import { createActAsFixture, type ActAsFixture } from "./act-as.fixtures.js";

// BR4, BR5, BR9, BR11, BR13 (service); AC5-AC12, AC29; resume (Q19); replace (Q20); Q21.
const P = `aass-${Date.now()}`;
let fx: ActAsFixture;
const actor = (key: string) => ({ id: fx.acc(key), email: fx.email(key) });
const key = (actorKey: string) => `act-as:session:${fx.acc(actorKey)}`;
// The account revocation time of the durable model (BR3): the database is the only authority (BR5).
const revokeNow = (accountId: string) =>
    prisma.$executeRaw`UPDATE accounts SET sessions_revoked_at = clock_timestamp() WHERE id = ${accountId}`;

beforeAll(async () => { fx = await createActAsFixture(P); });
afterEach(async () => {
    for (const k of ["budi", "dev", "andi"]) await redisClient.del(key(k));
});
afterAll(async () => { await fx.cleanup(); });

// Audit r4-f1-F3: the act-as token takes the issue time of the token that authenticated the request.
describe("act-as token issue time (r4-f1-F3, L168)", () => {
    async function authenticatingToken(accountKey: string) {
        const token = await encryptAccess({ sub: fx.acc(accountKey), role: accountKey, perms: [], is_system: false, email: fx.email(accountKey) });
        const issuedAt = new Date((await decryptAccess(token)).iat!);
        await Bun.sleep(5);
        return issuedAt;
    }
    const callAsActAs = (token: string) => app.request("/api/app/me", { headers: { Authorization: `Bearer ${token}` } });

    test("a start with a token issued before an account revocation gets a token that ends with the revocation", async () => {
        const issuedAt = await authenticatingToken("budi");
        await revokeNow(fx.acc("budi"));
        await Bun.sleep(5);

        const { response } = await startSession(actor("budi"), fx.acc("sari"), issuedAt);

        expect((await decryptAccess(response.tokens.accessToken)).iat).toBe(issuedAt.toISOString());
        expect((await callAsActAs(response.tokens.accessToken)).status).toBe(401);
    });

    test("a resume with a token issued before an account revocation gets a token that ends with the revocation", async () => {
        await startSession(actor("budi"), fx.acc("sari"));
        const issuedAt = await authenticatingToken("budi");
        await revokeNow(fx.acc("budi"));
        await Bun.sleep(5);

        const { response } = await resumeSession(actor("budi"), issuedAt);

        expect((await callAsActAs(response.tokens.accessToken)).status).toBe(401);
    });

    test("the act-as token keeps the session expiry when it takes an earlier issue time", async () => {
        const issuedAt = await authenticatingToken("budi");

        const { response } = await startSession(actor("budi"), fx.acc("sari"), issuedAt);

        const claims = await decryptAccess(response.tokens.accessToken);
        expect(Date.parse((claims as { exp?: string }).exp!)).toBe(response.expires_at.getTime());
    });

    test("a start without a prior revocation works as before", async () => {
        const issuedAt = await authenticatingToken("budi");

        const { response } = await startSession(actor("budi"), fx.acc("sari"), issuedAt);

        expect((await callAsActAs(response.tokens.accessToken)).status).toBe(200);
    });
});

describe("startSession (BR4, BR5)", () => {
    test("a grantee starts on a lower rank in a granted sub-Division (AC5) and in the same Division (AC6)", async () => {
        const sari = await startSession(actor("budi"), fx.acc("sari"));
        const andi = await startSession(actor("budi"), fx.acc("andi"));

        expect(sari.response.target).toMatchObject({ id: fx.acc("sari"), email: fx.email("sari"), name: "Sari Test" });
        expect(andi.response.target.id).toBe(fx.acc("andi"));
    });

    test("returns an act-as token that ends with the session (BR9)", async () => {
        const { response } = await startSession(actor("budi"), fx.acc("sari"));

        const claims = await decryptAccess(response.tokens.accessToken);
        expect(claims.sub).toBe(fx.acc("sari"));
        expect(claims.email).toBe(fx.email("sari"));
        expect(claims.is_system).toBe(false);
        expect(claims.act).toMatchObject({ sub: fx.acc("budi"), email: fx.email("budi") });
        const session = (await readActAsSession(fx.acc("budi")))!;
        expect(claims.act?.sid).toBe(session.sid);
        expect(response.expires_at.getTime() - response.started_at.getTime()).toBe(60 * 60 * 1000);
        expect(response.tokens.accessTokenExpiresIn).toBeGreaterThan(3590);
        expect(response.tokens.accessTokenExpiresIn).toBeLessThanOrEqual(3600);
    });

    test("refuses the same rank, an ungranted Division, a suspended target, and a non-grantee (AC7-AC10, AB1)", async () => {
        for (const target of ["rina", "tono", "off"]) {
            await expect(startSession(actor("budi"), fx.acc(target))).rejects.toMatchObject({ statusCode: 403, code: "ACT_AS_NOT_ELIGIBLE" });
        }
        await expect(startSession(actor("andi"), fx.acc("sari"))).rejects.toMatchObject({ statusCode: 403, code: "ACT_AS_NOT_ELIGIBLE" });
        expect(await readActAsSession(fx.acc("budi"))).toBeNull();
    });

    test("a system account starts on any active non-system account (AC11), never on a system account or itself (AC12, AB9)", async () => {
        expect((await startSession(actor("dev"), fx.acc("tono"))).response.target.id).toBe(fx.acc("tono"));
        await expect(startSession(actor("dev"), fx.acc("dev2"))).rejects.toMatchObject({ statusCode: 403, code: "ACT_AS_NOT_ELIGIBLE" });
        await expect(startSession(actor("dev"), fx.acc("dev"))).rejects.toMatchObject({ statusCode: 403 });
        await expect(startSession(actor("budi"), fx.acc("dev"))).rejects.toMatchObject({ statusCode: 403 });
    });

    test("an unknown target is 404", async () => {
        await expect(startSession(actor("budi"), "00000000-0000-4000-8000-000000000000")).rejects.toMatchObject({ statusCode: 404 });
    });

    test("a new start replaces the old session and reports it once (Q20, AC29)", async () => {
        const first = await startSession(actor("budi"), fx.acc("sari"));
        const second = await startSession(actor("budi"), fx.acc("andi"));

        expect(first.replacedTargetEmail).toBeNull();
        expect(second.replacedTargetEmail).toBe(fx.email("sari"));
        expect((await readActAsSession(fx.acc("budi")))?.target_account_id).toBe(fx.acc("andi"));
    });

    test("parallel starts by one actor end with one session", async () => {
        const results = await Promise.all([
            startSession(actor("budi"), fx.acc("sari")),
            startSession(actor("budi"), fx.acc("andi")),
        ]);

        expect(await redisClient.keys(`act-as:session:${fx.acc("budi")}`)).toHaveLength(1);
        expect(results.filter((result) => result.replacedTargetEmail !== null)).toHaveLength(1);
    });
});

describe("resumeSession (Q19)", () => {
    test("issues a new token for the same session", async () => {
        const started = await startSession(actor("budi"), fx.acc("sari"));

        const { response: resumed } = await resumeSession(actor("budi"));

        const claims = await decryptAccess(resumed.tokens.accessToken);
        expect(claims.act?.sid).toBe((await readActAsSession(fx.acc("budi")))!.sid);
        expect(resumed.target.id).toBe(fx.acc("sari"));
        expect(resumed.expires_at).toEqual(started.response.expires_at);
        expect(resumed.started_at).toEqual(started.response.started_at);
    });

    test("404 without a session, and after expires_at", async () => {
        await expect(resumeSession(actor("budi"))).rejects.toMatchObject({ statusCode: 404 });
        await startActAsSession(fx.acc("budi"), fx.acc("sari"), new Date(Date.now() - 2 * 60 * 60 * 1000));
        await expect(resumeSession(actor("budi"))).rejects.toMatchObject({ statusCode: 404 });
    });

    test("a revoked grant refuses the resume with 403 and ends the session (BR10)", async () => {
        await startSession(actor("budi"), fx.acc("sari"));
        const rows = await prisma.actAsGrantDivision.findMany({ where: { account_id: fx.acc("budi") } });
        await prisma.actAsGrantDivision.deleteMany({ where: { account_id: fx.acc("budi") } });
        try {
            await expect(resumeSession(actor("budi"))).rejects.toMatchObject({ statusCode: 403, code: "ACT_AS_NOT_ELIGIBLE" });
            expect(await readActAsSession(fx.acc("budi"))).toBeNull();
        } finally {
            await prisma.actAsGrantDivision.createMany({ data: rows });
        }
    });

    // CODE be r1 b3-F1 (BR11, S02): the delete that wins writes the one end entry.
    const endEntries = () => prisma.loggingActivity.findMany({ where: { email: fx.email("budi"), activity: "LOGOUT" } });

    test("a resume that fails BR10 writes one LOGOUT entry (tidak berhak lagi)", async () => {
        await prisma.loggingActivity.deleteMany({ where: { email: { startsWith: P } } });
        await startSession(actor("budi"), fx.acc("sari"));
        const rows = await prisma.actAsGrantDivision.findMany({ where: { account_id: fx.acc("budi") } });
        await prisma.actAsGrantDivision.deleteMany({ where: { account_id: fx.acc("budi") } });
        try {
            await expect(resumeSession(actor("budi"))).rejects.toMatchObject({ statusCode: 403 });

            const entries = await endEntries();
            expect(entries).toHaveLength(1);
            expect(entries[0]!.description).toBe(`Selesai act-as sebagai ${fx.email("sari")} (tidak berhak lagi)`);
        } finally {
            await prisma.actAsGrantDivision.createMany({ data: rows });
        }
    });

    test("two parallel failing resumes write one entry: the delete that loses writes none", async () => {
        await prisma.loggingActivity.deleteMany({ where: { email: { startsWith: P } } });
        await startSession(actor("budi"), fx.acc("sari"));
        const rows = await prisma.actAsGrantDivision.findMany({ where: { account_id: fx.acc("budi") } });
        await prisma.actAsGrantDivision.deleteMany({ where: { account_id: fx.acc("budi") } });
        try {
            const results = await Promise.allSettled([resumeSession(actor("budi")), resumeSession(actor("budi"))]);

            expect(results.every((result) => result.status === "rejected")).toBe(true);
            expect(await endEntries()).toHaveLength(1);
        } finally {
            await prisma.actAsGrantDivision.createMany({ data: rows });
        }
    });
});

describe("endSession (BR11, Q21)", () => {
    test("ends once and names the target; a repeat answers ended false", async () => {
        await startSession(actor("budi"), fx.acc("sari"));

        const first = await endSession(actor("budi").id);
        const second = await endSession(actor("budi").id);

        expect(first).toMatchObject({ ended: true, targetEmail: fx.email("sari"), reason: null });
        expect(second).toMatchObject({ ended: false });
        expect(await readActAsSession(fx.acc("budi"))).toBeNull();
    });

    // CODE branch r1, group C: an act-as token ends only the session of its own sid.
    test("an end with the sid of an older session leaves the newer session alone", async () => {
        await startSession(actor("budi"), fx.acc("sari"));
        const older = (await readActAsSession(fx.acc("budi")))!;
        await startSession(actor("budi"), fx.acc("andi"));
        const newer = (await readActAsSession(fx.acc("budi")))!;

        const stale = await endSession(fx.acc("budi"), older.sid);

        expect(stale).toEqual({ ended: false });
        expect(await readActAsSession(fx.acc("budi"))).toEqual(newer);
    });

    test("an end with the sid of the current session ends it", async () => {
        await startSession(actor("budi"), fx.acc("sari"));
        const current = (await readActAsSession(fx.acc("budi")))!;

        expect(await endSession(fx.acc("budi"), current.sid)).toMatchObject({ ended: true });
    });

    test("two parallel ends: exactly one ends the session", async () => {
        await startSession(actor("budi"), fx.acc("sari"));

        const results = await Promise.all([endSession(fx.acc("budi")), endSession(fx.acc("budi"))]);

        expect(results.filter((result) => result.ended)).toHaveLength(1);
    });

    test("an end after expires_at but before the key TTL still ends it, as (waktu habis) (PLAN r3 F1)", async () => {
        await startActAsSession(fx.acc("budi"), fx.acc("sari"), new Date(Date.now() - 2 * 60 * 60 * 1000));
        expect(await redisClient.exists(key("budi"))).toBe(1);

        const results = await Promise.all([endSession(fx.acc("budi")), endSession(fx.acc("budi"))]);

        expect(results.filter((result) => result.ended)).toHaveLength(1);
        expect(results.find((result) => result.ended)).toMatchObject({ reason: "waktu habis", targetEmail: fx.email("sari") });
    });

    test("an end after the key TTL (key gone) answers ended false, also when repeated (Q21)", async () => {
        expect(await endSession(fx.acc("budi"))).toMatchObject({ ended: false });
        expect(await endSession(fx.acc("budi"))).toMatchObject({ ended: false });
    });
});

describe("getStatus", () => {
    test("can_start for a grantee and a system account, not for others", async () => {
        expect((await getStatus({ id: fx.acc("budi") })).can_start).toBe(true);
        expect((await getStatus({ id: fx.acc("dev") })).can_start).toBe(true);
        expect((await getStatus({ id: fx.acc("andi") })).can_start).toBe(false);
    });

    test("holds the active session with its target, null otherwise; an act-as token reads the actor's session", async () => {
        expect((await getStatus({ id: fx.acc("budi") })).session).toBeNull();
        await startSession(actor("budi"), fx.acc("sari"));

        const own = await getStatus({ id: fx.acc("budi") });
        const viaToken = await getStatus({ id: fx.acc("sari"), act: { id: fx.acc("budi"), email: fx.email("budi"), sid: "x" } });

        expect(own.session?.target.id).toBe(fx.acc("sari"));
        expect(viaToken.session?.target.id).toBe(fx.acc("sari"));
    });

    test("an expired session is not active", async () => {
        await startActAsSession(fx.acc("budi"), fx.acc("sari"), new Date(Date.now() - 2 * 60 * 60 * 1000));
        expect((await getStatus({ id: fx.acc("budi") })).session).toBeNull();
    });
});

describe("listTargets (BR4, BR5, BR13)", () => {
    test("a grantee sees its eligible targets only (AC25)", async () => {
        const result = await listTargets(fx.acc("budi"), { search: P, page: 1, take: 20 });

        expect(result.items.map((item) => item.email).sort()).toEqual([fx.email("andi"), fx.email("sari")].sort());
        const sari = result.items.find((item) => item.email === fx.email("sari"))!;
        expect(sari).toMatchObject({ name: "Sari Test", division_name: `${P} gudang`, role_name: `${P} gudang · ${P} staff` });
        expect(result.total).toBe(2);
    });

    test("pages, and searches by name and email", async () => {
        const first = await listTargets(fx.acc("budi"), { search: P, page: 1, take: 1 });
        const second = await listTargets(fx.acc("budi"), { search: P, page: 2, take: 1 });
        expect(first.items).toHaveLength(1);
        expect(second.items).toHaveLength(1);
        expect(first.items[0]!.id).not.toBe(second.items[0]!.id);
        expect((await listTargets(fx.acc("budi"), { search: "Sari", page: 1, take: 20 })).items.map((item) => item.email)).toEqual([fx.email("sari")]);
    });

    test("a system account sees every active non-system account", async () => {
        const result = await listTargets(fx.acc("dev"), { search: P, page: 1, take: 50 });
        expect(result.items.map((item) => item.email).sort()).toEqual(["andi", "budi", "rina", "sari", "tono"].map(fx.email).sort());
    });

    test("an account that cannot start sees nothing", async () => {
        expect((await listTargets(fx.acc("andi"), { search: P, page: 1, take: 20 })).items).toEqual([]);
    });

    test("D09: the number of statements does not grow with the page size", async () => {
        const spy = spyOn(pg.Client.prototype, "query");
        try {
            await listTargets(fx.acc("dev"), { search: P, page: 1, take: 1 });
            const one = spy.mock.calls.length;
            spy.mockClear();
            await listTargets(fx.acc("dev"), { search: P, page: 1, take: 50 });
            expect(spy.mock.calls.length).toBe(one);
        } finally {
            spy.mockRestore();
        }
    });
});
