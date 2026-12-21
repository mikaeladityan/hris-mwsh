import { afterAll, afterEach, beforeAll, describe, expect, test } from "bun:test";
import app from "../../app.js";
import prisma from "../../config/prisma.js";
import { redisClient } from "../../config/redis.js";
import { getAllPermissions } from "../../lib/permissions.js";
import { encryptAccess } from "../../lib/paseto.js";
import { startActAsSession } from "../../lib/rbac/act-as-session.js";
import { forbidActAs, requireActAsCapability } from "../../middleware/act-as.js";
import { cleanupRbacFixtures } from "../fixtures/rbac.js";

// BR8; AC15-AC19; AB3, AB4, AB5 (docs/modules/act-as/README.md, plan N4).
const P = `afa-${Date.now()}`;
const ids: Record<string, string> = {};
const email = (key: string) => `${P}-${key}@test.local`;
const ALL_KEYS = getAllPermissions().map((p) => p.key);

// BR8: every self-service write of the target.
const BR8_ROUTES = [
    "PATCH /api/app/me",
    "POST /api/app/me/photo",
    "DELETE /api/app/me/photo",
    "PATCH /api/app/me/password",
    "POST /api/app/me/addresses",
    "PATCH /api/app/me/addresses/:id",
    "DELETE /api/app/me/addresses/:id",
    "PATCH /api/app/me/addresses/:id/default",
    "POST /api/app/me/notifications/:slug/read",
    "POST /api/app/me/signature",
    "DELETE /api/app/me/signature",
];
const GUARDED_ROUTES = [...BR8_ROUTES];

// Writes under /me that need no `forbidActAs`: ending a session is open to the act-as token (api.md).
const ME_WRITES_WITHOUT_FORBID = ["DELETE /api/app/me/act-as/session"];
// Start and resume carry `requireActAsCapability`, which refuses an act-as token itself (no nesting, AB8).
const ME_WRITES_WITH_CAPABILITY_GUARD = ["POST /api/app/me/act-as/session"];
// Resume has no capability guard (group B: a revoked actor must still end its session), only "own token only".
const ME_WRITES_OWN_TOKEN_ONLY = ["POST /api/app/me/act-as/session/resume"];

const registered = () => app.routes.filter((route) => route.method !== "ALL");
const key = (route: { method: string; path: string }) => `${route.method} ${route.path}`;

beforeAll(async () => {
    const division = async (k: string, parent?: string) => {
        ids[`div:${k}`] = (await prisma.division.create({
            data: { name: `${P} ${k}`, slug: `${P}-${k}`, parent_id: parent ? ids[`div:${parent}`]! : null }, select: { id: true },
        })).id;
    };
    const position = async (k: string, rank: number) => {
        ids[`pos:${k}`] = (await prisma.position.create({ data: { name: `${P} ${k}`, slug: `${P}-${k}`, rank }, select: { id: true } })).id;
    };
    const account = async (k: string, d: string, p: string, permissions: string[]) => {
        const role = await prisma.role.create({
            data: { slug: `${P}-${k}`, division_id: ids[`div:${d}`]!, position_id: ids[`pos:${p}`]!, permissions },
            select: { id: true },
        });
        ids[`acc:${k}`] = (await prisma.account.create({
            data: { email: email(k), password: "original-hash", status: "ACTIVE", role_id: role.id, user: { create: { first_name: k } } },
            select: { id: true },
        })).id;
    };
    await division("ops");
    await division("gudang", "ops");
    await position("manager", 1_000_002);
    await position("staff", 1_000_004);
    await position("staff2", 1_000_005);
    await account("budi", "ops", "manager", []);
    await account("sari", "gudang", "staff", ALL_KEYS); // holds every key, so a 403 can come only from the guard
    await account("tono", "gudang", "staff2", []); // holds no key
    await prisma.actAsGrantDivision.create({ data: { account_id: ids["acc:budi"]!, division_id: ids["div:ops"]!, granted_by: "dev@test.local" } });
});
afterEach(async () => {
    await redisClient.del(`act-as:session:${ids["acc:budi"]}`);
});
afterAll(async () => {
    await prisma.actAsGrantDivision.deleteMany({ where: { account: { email: { startsWith: P } } } });
    await cleanupRbacFixtures(P);
});

async function actAsToken(targetKey: string): Promise<string> {
    const { session } = await startActAsSession(ids["acc:budi"]!, ids[`acc:${targetKey}`]!);
    return encryptAccess(
        {
            sub: ids[`acc:${targetKey}`]!, role: "x", perms: [], is_system: false, email: email(targetKey),
            act: { sub: ids["acc:budi"]!, email: email("budi"), sid: session.sid },
        },
        { expiresAt: new Date(Date.now() + 10 * 60 * 1000) },
    );
}
const normalToken = () => encryptAccess({ sub: ids["acc:sari"]!, role: "x", perms: ALL_KEYS, is_system: false, email: email("sari") });

function concrete(route: string) {
    const [method, path] = route.split(" ") as [string, string];
    const url = path.replace(":slug", "po-1").replace(":followupSlug", "prf-1").replace(":item_id", "00000000-0000-4000-8000-000000000000").replace(":receipt", "00000000-0000-4000-8000-000000000000").replace(":id", "00000000-0000-4000-8000-000000000000");
    return { method, url };
}
const call = (route: string, token: string, body: string | undefined = "{}") => {
    const { method, url } = concrete(route);
    return app.request(url, {
        method,
        headers: { Authorization: `Bearer ${token}`, "content-type": "application/json" },
        ...(method === "DELETE" || method === "GET" ? {} : { body }),
    });
};

describe("the guarded route list (L181)", () => {
    test("forbidActAs is on exactly the routes of BR8, by method and path", () => {
        const guarded = registered().filter((route) => route.handler === forbidActAs).map(key);
        // Resume is "own token only": forbidActAs without a permission check (group B).
        expect([...new Set(guarded)].sort()).toEqual([...GUARDED_ROUTES, ...ME_WRITES_OWN_TOKEN_ONLY].sort());
    });

    test("every write under /me has forbidActAs, or is on the explicit list of open writes", () => {
        const guarded = new Set(registered().filter((route) => route.handler === forbidActAs).map(key));
        const meWrites = [...new Set(
            registered().filter((route) => route.method !== "GET" && route.path.startsWith("/api/app/me")).map(key),
        )];
        const unguarded = meWrites.filter((route) => !guarded.has(route) && !ME_WRITES_WITHOUT_FORBID.includes(route) && !ME_WRITES_WITH_CAPABILITY_GUARD.includes(route) && !ME_WRITES_OWN_TOKEN_ONLY.includes(route));
        expect(unguarded).toEqual([]);
    });

    test("the capability guard is on start and the target list, by method and path", () => {
        const withGuard = registered().filter((route) => route.handler === requireActAsCapability).map(key);
        expect([...new Set(withGuard)].sort()).toEqual([...ME_WRITES_WITH_CAPABILITY_GUARD, "GET /api/app/me/act-as/targets"].sort());
    });
});

describe("an act-as token (BR8)", () => {
    // The body is "{}": a handler that ran validate first would answer 400 or 422, so a 403 proves the guard
    // comes before validate (N4). The test below proves it comes after the permission check.
    test.each(GUARDED_ROUTES)("%s answers 403 ACT_AS_BLOCKED even for a target that holds every key", async (route) => {
        const res = await call(route, await actAsToken("sari"));

        expect(res.status).toBe(403);
        expect(((await res.json()) as { code: string }).code).toBe("ACT_AS_BLOCKED");
    });

    // T02: every guarded route answers 401 without a token, before any guard or validation runs.
    test.each(GUARDED_ROUTES)("%s answers 401 without a token", async (route) => {
        const { method, url } = concrete(route);

        const res = await app.request(url, {
            method,
            headers: { "content-type": "application/json" },
            ...(method === "DELETE" || method === "GET" ? {} : { body: "{}" }),
        });

        expect(res.status).toBe(401);
    });

    test.each(GUARDED_ROUTES)("%s: the same call with a normal token passes the guard", async (route) => {
        const res = await call(route, await normalToken());

        const body = (await res.json().catch(() => ({}))) as { code?: string };
        expect(body.code).not.toBe("ACT_AS_BLOCKED");
    });

    test("the password stays unchanged after a blocked change (AC18, AB5)", async () => {
        const res = await call("PATCH /api/app/me/password", await actAsToken("sari"), JSON.stringify({
            current_password: "Whatever1!", new_password: "NewPassword1!", confirm_password: "NewPassword1!",
        }));

        expect(res.status).toBe(403);
        expect((await prisma.account.findUniqueOrThrow({ where: { id: ids["acc:sari"]! } })).password).toBe("original-hash");
    });

    test("reads and a write that fills no signature slot stay open (AC17)", async () => {
        const token = await actAsToken("sari");

        expect((await app.request("/api/app/me", { headers: { Authorization: `Bearer ${token}` } })).status).toBe(200);
        expect((await app.request("/api/app/users", { headers: { Authorization: `Bearer ${token}` } })).status).toBe(200);
        const created = await app.request("/api/app/rbac/divisions", {
            method: "POST",
            headers: { Authorization: `Bearer ${token}`, "content-type": "application/json" },
            body: JSON.stringify({ name: `${P} extra` }),
        });
        expect(created.status).not.toBe(403);
        await prisma.division.deleteMany({ where: { name: `${P} extra` } });
    });
});
