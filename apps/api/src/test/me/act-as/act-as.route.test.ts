import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, test } from "bun:test";
import app from "../../../app.js";
import prisma from "../../../config/prisma.js";
import { redisClient } from "../../../config/redis.js";
import { decryptAccess, encryptAccess } from "../../../lib/paseto.js";
import { startActAsSession } from "../../../lib/rbac/act-as-session.js";
import {
    ResponseActAsSessionEndSchema,
    ResponseActAsSessionSchema,
    ResponseActAsStatusSchema,
    ResponseActAsTargetSchema,
} from "@hris/shared/me/act-as/act-as.schema";
import { createActAsFixture, type ActAsFixture } from "./act-as.fixtures.js";

// BR4, BR5, BR9, BR11, BR13 (API); AC5, AC7-AC12, AC23, AC25, AC29; AB1, AB8, AB9, AB10 (README).
const P = `aasr-${Date.now()}`;
const BASE = "/api/app/me/act-as";
let fx: ActAsFixture;
const tokens: Record<string, string> = {};
const headers = (token: string) => ({ Authorization: `Bearer ${token}`, "content-type": "application/json" });

const call = (method: string, path: string, token: string | null, body?: unknown) =>
    app.request(`${BASE}${path}`, {
        method,
        headers: token ? headers(token) : { "content-type": "application/json" },
        ...(body === undefined ? {} : { body: JSON.stringify(body) }),
    });
const startAs = (token: string, targetKey: string) => call("POST", "/session", token, { target_account_id: fx.acc(targetKey) });
const dataOf = async <T>(res: Response) => ((await res.json()) as { data: T }).data;
const codeOf = async (res: Response) => ((await res.json()) as { code: string }).code;
const entries = () => prisma.loggingActivity.findMany({ where: { email: { startsWith: P } }, orderBy: { id: "asc" } });
const sessionKey = (key: string) => `act-as:session:${fx.acc(key)}`;

beforeAll(async () => {
    fx = await createActAsFixture(P);
    for (const [key, isSystem] of [["budi", false], ["andi", false], ["dev", true]] as const) {
        tokens[key] = await encryptAccess({ sub: fx.acc(key), role: key, perms: [], is_system: isSystem, email: fx.email(key) });
    }
});
beforeEach(async () => {
    await prisma.loggingActivity.deleteMany({ where: { email: { startsWith: P } } });
});
afterEach(async () => {
    for (const key of ["budi", "dev", "andi"]) await redisClient.del(sessionKey(key));
});
afterAll(async () => {
    await prisma.loggingActivity.deleteMany({ where: { email: { startsWith: P } } });
    await fx.cleanup();
});

describe("401 without a token", () => {
    test("every endpoint", async () => {
        for (const [method, path] of [["GET", ""], ["GET", "/targets"], ["POST", "/session"], ["POST", "/session/resume"], ["DELETE", "/session"]] as const) {
            expect((await call(method, path, null, method === "POST" && path === "/session" ? { target_account_id: fx.acc("sari") } : undefined)).status).toBe(401);
        }
    });
});

describe("403 ACT_AS_NOT_ELIGIBLE for an account that cannot start (AC10, S01)", () => {
    test("targets and start", async () => {
        for (const [method, path, body] of [
            ["GET", "/targets", undefined],
            ["POST", "/session", { target_account_id: fx.acc("sari") }],
        ] as const) {
            const res = await call(method, path, tokens.andi!, body);
            expect(res.status).toBe(403);
            expect(await codeOf(res)).toBe("ACT_AS_NOT_ELIGIBLE");
        }
        expect(await redisClient.exists(sessionKey("andi"))).toBe(0);
    });

    test("resume has no capability guard: with no session it answers 404 (group B)", async () => {
        expect((await call("POST", "/session/resume", tokens.andi!)).status).toBe(404);
    });

    test("status stays open: can_start false, no session", async () => {
        const res = await call("GET", "", tokens.andi!);

        expect(res.status).toBe(200);
        const data = await dataOf<unknown>(res);
        expect(ResponseActAsStatusSchema.safeParse(data).success).toBe(true);
        expect(data).toEqual({ can_start: false, session: null });
    });
});

describe("POST /session issue time (r4-f1-F3)", () => {
    test("the act-as token carries the iat of the authenticating token", async () => {
        const res = await startAs(tokens.budi!, "sari");
        expect(res.status).toBe(201);

        const { tokens: issued } = await dataOf<{ tokens: { accessToken: string } }>(res);

        expect((await decryptAccess(issued.accessToken)).iat).toBe((await decryptAccess(tokens.budi!)).iat);
    });
});

describe("POST /session (BR4, BR5)", () => {
    test("a grantee starts on Sari: 201 with a token that works as Sari (AC5, AC13)", async () => {
        const res = await startAs(tokens.budi!, "sari");

        expect(res.status).toBe(201);
        const data = await dataOf<{ tokens: { accessToken: string } }>(res);
        expect(ResponseActAsSessionSchema.safeParse(data).success).toBe(true);
        const actAsToken = data.tokens.accessToken;
        const me = await app.request("/api/app/me", { headers: headers(actAsToken) });
        expect(me.status).toBe(200);
        expect((await dataOf<{ account: { email: string } }>(me)).account.email).toBe(fx.email("sari"));
        expect((await app.request("/api/app/users", { headers: headers(actAsToken) })).status).toBe(200);
        expect((await app.request("/api/app/activity-logs", { headers: headers(actAsToken) })).status).toBe(403);
    });

    test("refuses Rina, Tono, a suspended target, and a system target; no session is left (AC7, AC8, AC9, AB1, AB9)", async () => {
        for (const target of ["rina", "tono", "off", "dev"]) {
            const res = await startAs(tokens.budi!, target);
            expect(res.status).toBe(403);
            expect(await codeOf(res)).toBe("ACT_AS_NOT_ELIGIBLE");
        }
        expect(await redisClient.exists(sessionKey("budi"))).toBe(0);
    });

    test("a system account starts on Tono without a grant (AC11) and is refused on a system account (AC12)", async () => {
        expect((await startAs(tokens.dev!, "tono")).status).toBe(201);
        const res = await startAs(tokens.dev!, "dev2");
        expect(res.status).toBe(403);
        expect(await codeOf(res)).toBe("ACT_AS_NOT_ELIGIBLE");
    });

    test("404 for an unknown account, 422 for a bad body", async () => {
        expect((await call("POST", "/session", tokens.budi!, { target_account_id: "00000000-0000-4000-8000-000000000000" })).status).toBe(404);
        expect((await call("POST", "/session", tokens.budi!, { target_account_id: "nope" })).status).toBe(422);
        expect((await call("POST", "/session", tokens.budi!, { target_account_id: fx.acc("sari"), extra: 1 })).status).toBe(422);
        expect((await call("POST", "/session", tokens.budi!, {})).status).toBe(422);
    });

    test("an act-as token cannot start, resume, or list: no nesting (AB8)", async () => {
        const started = await startAs(tokens.budi!, "andi");
        const actAsToken = (await dataOf<{ tokens: { accessToken: string } }>(started)).tokens.accessToken;

        for (const [method, path, body] of [
            ["POST", "/session", { target_account_id: fx.acc("sari") }],
            ["POST", "/session/resume", undefined],
            ["GET", "/targets", undefined],
        ] as const) {
            const res = await call(method, path, actAsToken, body);
            expect(res.status).toBe(403);
            expect(await codeOf(res)).toBe("ACT_AS_BLOCKED");
        }
    });
});

describe("activity log (BR11)", () => {
    test("start and end write two entries with the actor's email, naming the target (AC23)", async () => {
        await startAs(tokens.budi!, "sari");
        const ended = await call("DELETE", "/session", tokens.budi!);

        expect(ended.status).toBe(200);
        expect(ResponseActAsSessionEndSchema.safeParse(await dataOf<unknown>(ended)).success).toBe(true);
        const rows = await entries();
        expect(rows.map((row) => [row.email, row.activity])).toEqual([[fx.email("budi"), "LOGIN"], [fx.email("budi"), "LOGOUT"]]);
        expect(rows[0]!.description).toMatch(new RegExp(`^Mulai act-as sebagai ${fx.email("sari")} sampai \\d{2}:\\d{2}$`));
        expect(rows[1]!.description).toBe(`Selesai act-as sebagai ${fx.email("sari")}`);
    });

    test("a new start while a session is active ends the old one as (diganti) (AC29)", async () => {
        await startAs(tokens.budi!, "sari");
        await startAs(tokens.budi!, "andi");

        const rows = (await entries()).map((row) => row.description);
        expect(rows).toHaveLength(3); // start Sari, end Sari (diganti), start Andi
        expect(rows[1]).toBe(`Selesai act-as sebagai ${fx.email("sari")} (diganti)`);
        expect(rows[2]).toMatch(new RegExp(`^Mulai act-as sebagai ${fx.email("andi")}`));
    });

    test("the act-as token can end its own session; it is then refused (AB6)", async () => {
        const started = await startAs(tokens.budi!, "sari");
        const actAsToken = (await dataOf<{ tokens: { accessToken: string } }>(started)).tokens.accessToken;

        const res = await call("DELETE", "/session", actAsToken);

        expect(res.status).toBe(200);
        expect(await dataOf<{ ended: boolean }>(res)).toEqual({ ended: true });
        const after = await app.request("/api/app/me", { headers: headers(actAsToken) });
        expect(after.status).toBe(401);
        expect(await codeOf(after)).toBe("ACT_AS_ENDED");
        const rows = await entries();
        expect(rows.filter((row) => row.activity === "LOGOUT")).toHaveLength(1);
        expect(rows.find((row) => row.activity === "LOGOUT")!.email).toBe(fx.email("budi"));
    });

    test("two parallel ends write one end entry", async () => {
        await startAs(tokens.budi!, "sari");
        await prisma.loggingActivity.deleteMany({ where: { email: { startsWith: P } } });

        const results = await Promise.all([call("DELETE", "/session", tokens.budi!), call("DELETE", "/session", tokens.budi!)]);

        expect(results.map((res) => res.status)).toEqual([200, 200]);
        const flags = await Promise.all(results.map((res) => dataOf<{ ended: boolean }>(res)));
        expect(flags.filter((flag) => flag.ended)).toHaveLength(1);
        expect(await entries()).toHaveLength(1);
    });

    test("an end after expires_at but before the key TTL writes one entry (waktu habis)", async () => {
        await startActAsSession(fx.acc("budi"), fx.acc("sari"), new Date(Date.now() - 2 * 60 * 60 * 1000));

        const results = await Promise.all([call("DELETE", "/session", tokens.budi!), call("DELETE", "/session", tokens.budi!)]);

        expect(results.map((res) => res.status)).toEqual([200, 200]);
        const rows = await entries();
        expect(rows).toHaveLength(1);
        expect(rows[0]!.description).toBe(`Selesai act-as sebagai ${fx.email("sari")} (waktu habis)`);
    });

    test("an end after the key TTL (key gone) answers 200 ended false, writes no entry, also when repeated (Q21)", async () => {
        for (let attempt = 0; attempt < 2; attempt += 1) {
            const res = await call("DELETE", "/session", tokens.budi!);
            expect(res.status).toBe(200);
            expect(await dataOf<{ ended: boolean }>(res)).toEqual({ ended: false });
        }
        expect(await entries()).toHaveLength(0);
    });
});

describe("POST /session/resume (Q19)", () => {
    test("returns a token that works as the target, for the same session", async () => {
        await startAs(tokens.budi!, "sari");

        const res = await call("POST", "/session/resume", tokens.budi!);

        expect(res.status).toBe(200);
        const data = await dataOf<{ tokens: { accessToken: string } }>(res);
        expect(ResponseActAsSessionSchema.safeParse(data).success).toBe(true);
        const me = await app.request("/api/app/me", { headers: headers(data.tokens.accessToken) });
        expect((await dataOf<{ account: { email: string } }>(me)).account.email).toBe(fx.email("sari"));
    });

    test("404 without an active session", async () => {
        expect((await call("POST", "/session/resume", tokens.budi!)).status).toBe(404);
    });

    test("GET / shows the session after a start", async () => {
        await startAs(tokens.budi!, "sari");

        const data = await dataOf<{ can_start: boolean; session: { target: { email: string } } }>(await call("GET", "", tokens.budi!));

        expect(data.can_start).toBe(true);
        expect(data.session.target.email).toBe(fx.email("sari"));
    });
});

// CODE branch r1, group B: resume after a revoke ends the session, writes one entry, and answers 403.
describe("POST /session/resume after the grant is revoked", () => {
    test("403 ACT_AS_NOT_ELIGIBLE, the key is gone, one end entry (tidak berhak lagi)", async () => {
        await startAs(tokens.budi!, "sari");
        await prisma.loggingActivity.deleteMany({ where: { email: { startsWith: P } } });
        const rows = await prisma.actAsGrantDivision.findMany({ where: { account_id: fx.acc("budi") } });
        await prisma.actAsGrantDivision.deleteMany({ where: { account_id: fx.acc("budi") } });
        try {
            const res = await call("POST", "/session/resume", tokens.budi!);

            expect(res.status).toBe(403);
            expect(await codeOf(res)).toBe("ACT_AS_NOT_ELIGIBLE");
            expect(await redisClient.exists(sessionKey("budi"))).toBe(0);
            const rowsAfter = await entries();
            expect(rowsAfter).toHaveLength(1);
            expect(rowsAfter[0]!.description).toBe(`Selesai act-as sebagai ${fx.email("sari")} (tidak berhak lagi)`);
        } finally {
            await prisma.actAsGrantDivision.createMany({ data: rows });
        }
    });

    test("a repeat answers 404: no session is left and no second entry is written", async () => {
        await startAs(tokens.budi!, "sari");
        const rows = await prisma.actAsGrantDivision.findMany({ where: { account_id: fx.acc("budi") } });
        await prisma.actAsGrantDivision.deleteMany({ where: { account_id: fx.acc("budi") } });
        try {
            await call("POST", "/session/resume", tokens.budi!);
            const second = await call("POST", "/session/resume", tokens.budi!);

            expect(second.status).toBe(404); // the session is gone
            expect((await entries()).filter((row) => row.activity === "LOGOUT")).toHaveLength(1);
        } finally {
            await prisma.actAsGrantDivision.createMany({ data: rows });
        }
    });
});

describe("GET /targets (BR13, AC25, AB10)", () => {
    test("a grantee without user:read lists Andi and Sari only", async () => {
        const res = await call("GET", `/targets?search=${P}`, tokens.budi!);

        expect(res.status).toBe(200);
        const data = await dataOf<{ items: unknown[]; total: number }>(res);
        for (const item of data.items) expect(ResponseActAsTargetSchema.safeParse(item).success).toBe(true);
        expect((data.items as Array<{ email: string }>).map((item) => item.email).sort()).toEqual([fx.email("andi"), fx.email("sari")].sort());
        expect(data.total).toBe(2);
    });

    test("a search for an account outside the scope finds nothing (AB10)", async () => {
        const data = await dataOf<{ items: unknown[] }>(await call("GET", "/targets?search=Tono", tokens.budi!));
        expect(data.items).toEqual([]);
    });

    test("422 for a bad page size", async () => {
        expect((await call("GET", "/targets?take=0", tokens.budi!)).status).toBe(422);
        expect((await call("GET", "/targets?take=501", tokens.budi!)).status).toBe(422);
    });

    test("take: 500 is accepted, 501 is 422 VALIDATION_ERROR, and no take answers 25 (ADR 0026)", async () => {
        const max = await call("GET", "/targets?take=500", tokens.budi!);
        expect(max.status).toBe(200);
        expect((await dataOf<{ take: number }>(max)).take).toBe(500);
        const over = await call("GET", "/targets?take=501", tokens.budi!);
        expect(over.status).toBe(422);
        expect(await codeOf(over)).toBe("VALIDATION_ERROR");
        expect((await dataOf<{ take: number }>(await call("GET", "/targets", tokens.budi!))).take).toBe(25);
    });
});
