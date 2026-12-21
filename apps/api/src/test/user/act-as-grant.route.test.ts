import { afterAll, beforeAll, beforeEach, describe, expect, test } from "bun:test";
import app from "../../app.js";
import prisma from "../../config/prisma.js";
import { encryptAccess } from "../../lib/paseto.js";
import { ResponseActAsGrantSchema } from "@hris/shared/user/act-as-grant.schema";
import { cleanupRbacFixtures, createAccountFixture, createRoleFixture } from "../fixtures/rbac.js";
import { TEST_STAFF_ID, TEST_SUPERADMIN_ID } from "../setup.js";

// BR1, BR2, BR14; AC1, AC2, AC4; AB2 (docs/modules/act-as/README.md).
const P = `aar-${Date.now()}`;
const ids: Record<string, string> = {};
const MISSING = "00000000-0000-4000-8000-000000000000";
const base = (accountId: string) => `/api/app/users/${accountId}/act-as-grant`;
const auth = (token: string) => ({ Authorization: `Bearer ${token}`, "content-type": "application/json" });

let devToken: string;
let updateToken: string; // user:read + user:update + system:role:manage, not a system account (AB2)
let readToken: string;
let noPermToken: string;

beforeAll(async () => {
    for (const key of ["d1", "d2"]) {
        ids[`div:${key}`] = (await prisma.division.create({ data: { name: `${P} ${key}`, slug: `${P}-${key}` }, select: { id: true } })).id;
    }
    const staff = await createRoleFixture(P, "staff", { divisionId: ids["div:d1"]! });
    const system = await createRoleFixture(P, "sys", { isSystem: true, divisionId: ids["div:d1"]! });
    ids["acc:budi"] = await createAccountFixture(P, "budi", staff.roleId);
    ids["acc:sys"] = await createAccountFixture(P, "sys", system.roleId);
    devToken = await encryptAccess({ sub: TEST_SUPERADMIN_ID, role: "superadmin", perms: [], is_system: true, email: `${P}-dev@test.local` });
    updateToken = await encryptAccess({ sub: TEST_STAFF_ID, role: "staff", perms: ["user:read", "user:update", "system:role:manage"], is_system: false, email: `${P}-andi@test.local` });
    readToken = await encryptAccess({ sub: TEST_STAFF_ID, role: "staff", perms: ["user:read"], is_system: false, email: `${P}-reader@test.local` });
    noPermToken = await encryptAccess({ sub: TEST_STAFF_ID, role: "staff", perms: [], is_system: false, email: `${P}-none@test.local` });
});
beforeEach(async () => {
    await prisma.actAsGrantDivision.deleteMany({ where: { account_id: ids["acc:budi"]! } });
    await prisma.loggingActivity.deleteMany({ where: { OR: [{ email: { startsWith: P } }] } });
});
afterAll(async () => {
    await prisma.actAsGrantDivision.deleteMany({ where: { account: { email: { startsWith: P } } } });
    await cleanupRbacFixtures(P);
    await prisma.division.deleteMany({ where: { slug: { startsWith: P } } });
});

const put = (token: string | null, accountId: string, body: unknown) =>
    app.request(base(accountId), { method: "PUT", headers: token ? auth(token) : { "content-type": "application/json" }, body: JSON.stringify(body) });
const get = (token: string | null, accountId: string) =>
    app.request(base(accountId), { headers: token ? auth(token) : {} });
const del = (token: string | null, accountId: string) =>
    app.request(base(accountId), { method: "DELETE", headers: token ? auth(token) : {} });
const grantRows = () => prisma.actAsGrantDivision.count({ where: { account_id: ids["acc:budi"]! } });

describe("401 without a token", () => {
    test("GET, PUT, DELETE", async () => {
        expect((await get(null, ids["acc:budi"]!)).status).toBe(401);
        expect((await put(null, ids["acc:budi"]!, { division_ids: [ids["div:d1"]] })).status).toBe(401);
        expect((await del(null, ids["acc:budi"]!)).status).toBe(401);
    });
});

describe("403 for an account that is not a system account (BR1, AC2, AB2)", () => {
    test("no permission key: 403 on all three", async () => {
        expect((await get(noPermToken, ids["acc:budi"]!)).status).toBe(403);
        expect((await put(noPermToken, ids["acc:budi"]!, { division_ids: [ids["div:d1"]] })).status).toBe(403);
        expect((await del(noPermToken, ids["acc:budi"]!)).status).toBe(403);
    });

    test("user:update and system:role:manage do not make a grant (AB2)", async () => {
        const res = await put(updateToken, ids["acc:budi"]!, { division_ids: [ids["div:d1"]] });

        expect(res.status).toBe(403);
        expect(await grantRows()).toBe(0);
    });

    test("user:read does not read a grant, user:update does not revoke it", async () => {
        await prisma.actAsGrantDivision.create({ data: { account_id: ids["acc:budi"]!, division_id: ids["div:d1"]!, granted_by: "x" } });

        expect((await get(readToken, ids["acc:budi"]!)).status).toBe(403);
        expect((await del(updateToken, ids["acc:budi"]!)).status).toBe(403);
        expect(await grantRows()).toBe(1);
    });
});

describe("a demoted system account keeps its token but loses the right (F3)", () => {
    test("PUT and DELETE answer 403 and change nothing", async () => {
        await prisma.actAsGrantDivision.create({ data: { account_id: ids["acc:budi"]!, division_id: ids["div:d1"]!, granted_by: "x" } });
        const demoted = await prisma.account.findUniqueOrThrow({ where: { id: TEST_SUPERADMIN_ID }, select: { role_id: true } });
        const plain = await createRoleFixture(P, "demoted", { divisionId: ids["div:d1"]! });
        await prisma.account.update({ where: { id: TEST_SUPERADMIN_ID }, data: { role_id: plain.roleId } });
        try {
            const put403 = await put(devToken, ids["acc:budi"]!, { division_ids: [ids["div:d2"]] });
            const del403 = await del(devToken, ids["acc:budi"]!);

            expect(put403.status).toBe(403);
            expect(await put403.json()).toMatchObject({ code: "FORBIDDEN" });
            expect(del403.status).toBe(403);
            expect(await grantRows()).toBe(1);
        } finally {
            await prisma.account.update({ where: { id: TEST_SUPERADMIN_ID }, data: { role_id: demoted.role_id } });
        }
    });
});

// CODE be r1 b4-F2 (S01, S05): GET re-reads the caller as PUT and DELETE do.
describe("a demoted system account cannot read a grant with its old token", () => {
    test("GET answers 403 and does not reveal the Divisions", async () => {
        await prisma.actAsGrantDivision.create({ data: { account_id: ids["acc:budi"]!, division_id: ids["div:d1"]!, granted_by: "x" } });
        const demoted = await prisma.account.findUniqueOrThrow({ where: { id: TEST_SUPERADMIN_ID }, select: { role_id: true } });
        const plain = await createRoleFixture(P, "demoted-get", { divisionId: ids["div:d1"]! });
        await prisma.account.update({ where: { id: TEST_SUPERADMIN_ID }, data: { role_id: plain.roleId } });
        try {
            const res = await get(devToken, ids["acc:budi"]!);

            expect(res.status).toBe(403);
            expect(await res.json()).toMatchObject({ code: "FORBIDDEN" });
        } finally {
            await prisma.account.update({ where: { id: TEST_SUPERADMIN_ID }, data: { role_id: demoted.role_id } });
        }
    });
});

describe("a system account (BR1, BR14)", () => {
    test("grants, reads, replaces, and revokes (AC1)", async () => {
        const created = await put(devToken, ids["acc:budi"]!, { division_ids: [ids["div:d1"], ids["div:d2"]] });
        expect(created.status).toBe(200);
        const body = (await created.json()) as { data: unknown };
        expect(ResponseActAsGrantSchema.safeParse(body.data).success).toBe(true);
        expect(await grantRows()).toBe(2);

        const read = await get(devToken, ids["acc:budi"]!);
        expect(read.status).toBe(200);
        expect(((await read.json()) as { data: { division_ids: string[] } }).data.division_ids).toHaveLength(2);

        expect((await put(devToken, ids["acc:budi"]!, { division_ids: [ids["div:d2"]] })).status).toBe(200);
        expect(await grantRows()).toBe(1);

        expect((await del(devToken, ids["acc:budi"]!)).status).toBe(200);
        expect(await grantRows()).toBe(0);
    });

    test("404: unknown account, and no grant on GET or DELETE", async () => {
        expect((await put(devToken, MISSING, { division_ids: [ids["div:d1"]] })).status).toBe(404);
        expect((await get(devToken, ids["acc:budi"]!)).status).toBe(404);
        expect((await del(devToken, ids["acc:budi"]!)).status).toBe(404);
    });

    test("409 for a system grantee (AC4)", async () => {
        const res = await put(devToken, ids["acc:sys"]!, { division_ids: [ids["div:d1"]] });

        expect(res.status).toBe(409);
        expect(((await res.json()) as { code: string }).code).toBe("ACT_AS_GRANTEE_SYSTEM");
    });

    test("422 for empty, duplicate, unknown, and too many Division ids", async () => {
        expect((await put(devToken, ids["acc:budi"]!, { division_ids: [] })).status).toBe(422);
        expect((await put(devToken, ids["acc:budi"]!, { division_ids: [ids["div:d1"], ids["div:d1"]] })).status).toBe(422);
        expect((await put(devToken, ids["acc:budi"]!, { division_ids: [ids["div:d1"], MISSING] })).status).toBe(422);
        const many = Array.from({ length: 101 }, (_, index) => `00000000-0000-4000-8000-${String(index).padStart(12, "0")}`);
        expect((await put(devToken, ids["acc:budi"]!, { division_ids: many })).status).toBe(422);
        expect((await put(devToken, "not-a-uuid", { division_ids: [ids["div:d1"]] })).status).toBe(422);
        expect(await grantRows()).toBe(0);
    });

    test("the activity log holds the Division set before and after, and the revoked set (S14)", async () => {
        await put(devToken, ids["acc:budi"]!, { division_ids: [ids["div:d1"]] });
        await put(devToken, ids["acc:budi"]!, { division_ids: [ids["div:d2"]] });
        await del(devToken, ids["acc:budi"]!);

        const entries = await prisma.loggingActivity.findMany({ where: { email: `${P}-dev@test.local` }, orderBy: { id: "asc" } });
        const text = entries.map((entry) => entry.description);
        expect(entries.every((entry) => entry.email === `${P}-dev@test.local`)).toBe(true);
        expect(text.some((line) => line.includes("sebelum") && line.includes(`${P}-budi@test.local`) && line.includes(`${P} d1`))).toBe(true);
        expect(text.some((line) => line.includes("sesudah") && line.includes(`${P} d2`))).toBe(true);
        expect(text.some((line) => line.includes("dicabut") && line.includes(`${P} d2`))).toBe(true);
    });
});
