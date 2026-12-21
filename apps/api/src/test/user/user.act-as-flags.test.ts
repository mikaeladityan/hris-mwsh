import { afterAll, beforeAll, describe, expect, spyOn, test } from "bun:test";
import pg from "pg";
import app from "../../app.js";
import prisma from "../../config/prisma.js";
import { encryptAccess } from "../../lib/paseto.js";
import { ResponseUserListItemSchema } from "@hris/shared/user/act-as-grant.schema";
import { list } from "../../modules/application/user/user.service.js";
import { cleanupRbacFixtures } from "../fixtures/rbac.js";

// BR13 (flags), BR14 (badge); AC26, AC28 data (docs/modules/act-as/README.md).
const P = `uaf-${Date.now()}`;
const ids: Record<string, string> = {};
const email = (key: string) => `${P}-${key}@test.local`;
const acc = (key: string) => ids[`acc:${key}`]!;

async function division(key: string, parent?: string) {
    ids[`div:${key}`] = (await prisma.division.create({
        data: { name: `${P} ${key}`, slug: `${P}-${key}`, parent_id: parent ? ids[`div:${parent}`]! : null }, select: { id: true },
    })).id;
}
async function position(key: string, rank: number | null, isSystem = false) {
    ids[`pos:${key}`] = (await prisma.position.create({
        data: { name: `${P} ${key}`, slug: `${P}-${key}`, rank, is_system: isSystem }, select: { id: true },
    })).id;
}
async function account(key: string, divisionKey: string, positionKey: string, status: "ACTIVE" | "SUSPENDED" = "ACTIVE") {
    const division_id = ids[`div:${divisionKey}`]!;
    const position_id = ids[`pos:${positionKey}`]!;
    const role = await prisma.role.upsert({
        where: { division_id_position_id: { division_id, position_id } },
        create: { slug: `${P}-${divisionKey}-${positionKey}`, division_id, position_id, permissions: ["user:read"] },
        update: {},
        select: { id: true },
    });
    ids[`acc:${key}`] = (await prisma.account.create({
        data: { email: email(key), password: "x", status, role_id: role.id, user: { create: { first_name: key } } },
        select: { id: true },
    })).id;
}

beforeAll(async () => {
    await division("ops");
    await division("gudang", "ops");
    await division("purch");
    await position("manager", 1_000_002);
    await position("head", 1_000_003);
    await position("staff", 1_000_004);
    await position("sys", null, true);
    await account("budi", "ops", "manager");
    await account("andi", "ops", "head");
    await account("sari", "gudang", "staff");
    await account("rina", "gudang", "manager");
    await account("tono", "purch", "staff");
    await account("off", "gudang", "staff", "SUSPENDED");
    await account("dev", "ops", "sys");
    await account("viewer", "purch", "head"); // an admin with user:read and no grant
    await prisma.actAsGrantDivision.create({ data: { account_id: acc("budi"), division_id: ids["div:ops"]!, granted_by: "dev@test.local" } });
});
afterAll(async () => {
    await prisma.actAsGrantDivision.deleteMany({ where: { account: { email: { startsWith: P } } } });
    await cleanupRbacFixtures(P);
});

const rowsOf = async (callerKey: string) => {
    const result = await list({ search: P, take: 50 }, acc(callerKey));
    return new Map(result.items.map((item) => [item.email, item]));
};
const flag = (rows: Awaited<ReturnType<typeof rowsOf>>, key: string) => rows.get(email(key));

describe("can_act_as per row", () => {
    test("a grantee: true on its eligible targets only (AC26)", async () => {
        const rows = await rowsOf("budi");

        expect(flag(rows, "andi")?.can_act_as).toBe(true);
        expect(flag(rows, "sari")?.can_act_as).toBe(true);
        expect(flag(rows, "rina")?.can_act_as).toBe(false);
        expect(flag(rows, "tono")?.can_act_as).toBe(false);
        expect(flag(rows, "off")?.can_act_as).toBe(false);
        expect(flag(rows, "dev")?.can_act_as).toBe(false);
    });

    test("a system caller: true on active non-system accounts, false on a system or suspended one (BR5)", async () => {
        const rows = await rowsOf("dev");

        expect(flag(rows, "tono")?.can_act_as).toBe(true);
        expect(flag(rows, "budi")?.can_act_as).toBe(true);
        expect(flag(rows, "off")?.can_act_as).toBe(false);
    });

    test("an admin without a grant: false on every row", async () => {
        const rows = await rowsOf("viewer");

        expect([...rows.values()].every((row) => row.can_act_as === false)).toBe(true);
    });
});

describe("has_act_as_grant per row", () => {
    test("is null for a caller that is not a system account", async () => {
        for (const caller of ["budi", "viewer"]) {
            const rows = await rowsOf(caller);
            expect([...rows.values()].every((row) => row.has_act_as_grant === null)).toBe(true);
        }
    });

    test("a system caller sees which accounts hold a grant (BR14, AC28)", async () => {
        const rows = await rowsOf("dev");

        expect(flag(rows, "budi")?.has_act_as_grant).toBe(true);
        expect(flag(rows, "andi")?.has_act_as_grant).toBe(false);
        expect(flag(rows, "sari")?.has_act_as_grant).toBe(false);
    });
});

describe("D09: one batch per page", () => {
    test("the number of statements does not grow with the page size", async () => {
        const spy = spyOn(pg.Client.prototype, "query");
        try {
            await list({ search: P, take: 1 }, acc("budi"));
            const one = spy.mock.calls.length;
            spy.mockClear();
            await list({ search: P, take: 50 }, acc("budi"));
            expect(spy.mock.calls.length).toBe(one);
        } finally {
            spy.mockRestore();
        }
    });
});

describe("GET /api/app/users", () => {
    test("each item is a ResponseUserListItem with both flags", async () => {
        const token = await encryptAccess({ sub: acc("dev"), role: "dev", perms: [], is_system: true, email: email("dev") });

        const res = await app.request(`/api/app/users?search=${P}&take=50`, { headers: { Authorization: `Bearer ${token}` } });

        expect(res.status).toBe(200);
        const body = (await res.json()) as { data: { items: unknown[] } };
        expect(body.data.items.length).toBeGreaterThan(0);
        for (const item of body.data.items) expect(ResponseUserListItemSchema.safeParse(item).success).toBe(true);
    });

    test("401 without a token, 403 without user:read (AC27)", async () => {
        expect((await app.request("/api/app/users")).status).toBe(401);
        const token = await encryptAccess({ sub: acc("tono"), role: "staff", perms: [], is_system: false, email: email("tono") });
        expect((await app.request("/api/app/users", { headers: { Authorization: `Bearer ${token}` } })).status).toBe(403);
    });
});
