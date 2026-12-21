import { afterAll, beforeAll, describe, expect, test } from "bun:test";
import app from "../../app.js";
import prisma from "../../config/prisma.js";
import { encryptAccess } from "../../lib/paseto.js";
import { DIVISION_TREE, RBAC_GRANT, takeLock } from "../../lib/rbac/locks.js";
import { ResponseRbacAccountListSchema, ResponseRbacAccountSchema } from "../../modules/application/rbac/account/account.schema.js";
import { cleanupRbacFixtures, createAccountFixture, createRoleFixture, type RoleFixture } from "../fixtures/rbac.js";
import { TEST_STAFF_ID, TEST_SUPERADMIN_ID } from "../setup.js";

const BASE = "/api/app/rbac/accounts";
const PREFIX = `art-${Date.now()}`;
const MISSING = "11111111-1111-4111-8111-111111111111";
const json = { "Content-Type": "application/json" };

let assignToken: string;
let selfToken: string;
let superToken: string;
let noPermToken: string;
let roleManagerToken: string;
let actorRole: RoleFixture;
let actorId: string;
let startRole: RoleFixture;
let plainRole: RoleFixture;
let richRole: RoleFixture;
let systemRole: RoleFixture;
let hiddenRole: RoleFixture;
let counter = 0;

beforeAll(async () => {
    actorRole = await createRoleFixture(PREFIX, "actor", { permissions: ["system:account:assign", "activity_log:read"] });
    actorId = await createAccountFixture(PREFIX, "actor", actorRole.roleId);
    startRole = await createRoleFixture(PREFIX, "start");
    plainRole = await createRoleFixture(PREFIX, "plain", { permissions: ["activity_log:read"] });
    richRole = await createRoleFixture(PREFIX, "rich", { permissions: ["activity_log:read", "master:user:read"] });
    systemRole = await createRoleFixture(PREFIX, "system", { isSystem: true });
    hiddenRole = await createRoleFixture(PREFIX, "hidden", { hiddenDivision: true });

    assignToken = await encryptAccess({ sub: actorId, role: `${PREFIX}-actor`, perms: ["system:account:assign"], is_system: false, email: `${PREFIX}-actor@test.local` });
    selfToken = assignToken;
    superToken = await encryptAccess({ sub: TEST_SUPERADMIN_ID, role: "superadmin", perms: [], is_system: true, email: "superadmin@test.local" });
    noPermToken = await encryptAccess({ sub: TEST_STAFF_ID, role: "staff", perms: [], is_system: false, email: "staff@test.local" });
    roleManagerToken = await encryptAccess({ sub: TEST_STAFF_ID, role: "staff", perms: ["system:role:manage"], is_system: false, email: "staff@test.local" });
});

afterAll(() => cleanupRbacFixtures(PREFIX));

const target = (roleId: string) => {
    counter += 1;
    return createAccountFixture(PREFIX, `target-${counter}`, roleId);
};
const roleOf = async (accountId: string) => (await prisma.account.findUniqueOrThrow({ where: { id: accountId } })).role_id;
const assign = (token: string | undefined, accountId: string, body: object) =>
    app.request(`${BASE}/${accountId}/role`, {
        method: "PATCH",
        headers: { ...(token ? { Authorization: `Bearer ${token}` } : {}), ...json },
        body: JSON.stringify(body),
    });
const list = (token: string | undefined, query = "") =>
    app.request(`${BASE}${query}`, { headers: token ? { Authorization: `Bearer ${token}` } : {} });

describe("GET /api/app/rbac/accounts", () => {
    test("401 without a token; 403 for role:manage without account:assign", async () => {
        expect((await list(undefined)).status).toBe(401);
        expect((await list(roleManagerToken)).status).toBe(403);
    });

    test("filters by role_id and returns only non-sensitive fields", async () => {
        const id = await target(plainRole.roleId);
        const res = await list(assignToken, `?role_id=${plainRole.roleId}`);
        expect(res.status).toBe(200);
        const body = (await res.json()) as { data: unknown };
        const parsed = ResponseRbacAccountListSchema.parse(body.data);
        expect(parsed.items.map((a) => a.id)).toContain(id);
        expect(parsed.items.every((a) => a.role.id === plainRole.roleId)).toBe(true);
        const raw = (body.data as { items: Array<Record<string, unknown>> }).items[0] ?? {};
        expect(Object.keys(raw).sort()).toEqual(["email", "first_name", "id", "last_name", "role"]);
        expect(Object.keys(raw.role as object).sort()).toEqual(["id", "is_system", "name", "slug"]);
    });

    test("search matches the e-mail", async () => {
        const res = await list(assignToken, `?search=${PREFIX}-actor`);
        const body = (await res.json()) as { data: { items: Array<{ id: string }> } };
        expect(body.data.items.map((a) => a.id)).toEqual([actorId]);
    });
});

describe("PATCH /api/app/rbac/accounts/:id/role", () => {
    test("401, 403, 422 (id and body), 404 (Role and Account)", async () => {
        const id = await target(startRole.roleId);
        expect((await assign(undefined, id, { role_id: plainRole.roleId })).status).toBe(401);
        expect((await assign(noPermToken, id, { role_id: plainRole.roleId })).status).toBe(403);
        expect((await assign(assignToken, "not-a-guid", { role_id: plainRole.roleId })).status).toBe(422);
        expect((await assign(assignToken, id, { role_id: "not-a-guid" })).status).toBe(422);
        expect((await assign(assignToken, id, { role_id: MISSING })).status).toBe(404);
        expect((await assign(assignToken, MISSING, { role_id: plainRole.roleId })).status).toBe(404);
    });

    test("200 assigns the Role, returns the contract and revokes refresh tokens", async () => {
        const id = await target(startRole.roleId);
        await prisma.refreshToken.create({
            data: { jti: `${PREFIX}-jti`, family_id: `${PREFIX}-fid`.slice(0, 32), account_id: id, expires_at: new Date(Date.now() + 3_600_000) },
        });
        const res = await assign(assignToken, id, { role_id: plainRole.roleId });
        expect(res.status).toBe(200);
        const body = (await res.json()) as { data: unknown };
        expect(ResponseRbacAccountSchema.parse(body.data).role.id).toBe(plainRole.roleId);
        expect(await roleOf(id)).toBe(plainRole.roleId);
        expect(await prisma.refreshToken.count({ where: { account_id: id, revoked_at: null } })).toBe(0);
    });

    test("409 ROLE_DIVISION_HIDDEN for a Role in a hidden Division", async () => {
        const id = await target(startRole.roleId);
        const res = await assign(assignToken, id, { role_id: hiddenRole.roleId });
        expect(res.status).toBe(409);
        expect(((await res.json()) as { code: string }).code).toBe("ROLE_DIVISION_HIDDEN");
    });

    test("protection (#108): system Role, protected target, own account", async () => {
        const id = await target(startRole.roleId);
        expect((await assign(assignToken, id, { role_id: systemRole.roleId })).status).toBe(403);
        expect(await roleOf(id)).toBe(startRole.roleId);
        const protectedId = await target(systemRole.roleId);
        expect((await assign(assignToken, protectedId, { role_id: plainRole.roleId })).status).toBe(403);
        expect((await assign(selfToken, actorId, { role_id: plainRole.roleId })).status).toBe(403);
        expect((await assign(superToken, id, { role_id: systemRole.roleId })).status).toBe(200);
    });

    test("delegation: 403 when the Role holds a key the actor lacks", async () => {
        const id = await target(startRole.roleId);
        const res = await assign(assignToken, id, { role_id: richRole.roleId });
        expect(res.status).toBe(403);
        expect(((await res.json()) as { message: string }).message).toContain("master:user:read");
        expect((await assign(superToken, id, { role_id: richRole.roleId })).status).toBe(200);
    });

    test("stale token: a key revoked from the actor's Role in the DB blocks the assign", async () => {
        const id = await target(startRole.roleId);
        await prisma.role.update({ where: { id: actorRole.roleId }, data: { permissions: ["system:account:assign"] } });
        try {
            expect((await assign(assignToken, id, { role_id: plainRole.roleId })).status).toBe(403);
        } finally {
            await prisma.role.update({ where: { id: actorRole.roleId }, data: { permissions: ["system:account:assign", "activity_log:read"] } });
        }
    });

    test("row lock: a system Role committed while the request waits gives 403", async () => {
        const id = await target(plainRole.roleId);
        let pending: Promise<Response> | undefined;
        await prisma.$transaction(async (tx) => {
            await tx.account.update({ where: { id }, data: { role_id: systemRole.roleId } });
            pending = Promise.resolve(assign(assignToken, id, { role_id: plainRole.roleId }));
            await Bun.sleep(300);
        });
        if (!pending) throw new Error("request not started");
        expect((await pending).status).toBe(403);
        expect(await roleOf(id)).toBe(systemRole.roleId);
    });

    test("RBAC_GRANT: an assign that waits behind a permission change sees the new key and gets 403", async () => {
        const grantRole = await createRoleFixture(PREFIX, "grant", { permissions: ["activity_log:read"] });
        const id = await target(startRole.roleId);
        let pending: Promise<Response> | undefined;
        await prisma.$transaction(async (tx) => {
            await takeLock(tx, RBAC_GRANT);
            await tx.role.update({ where: { id: grantRole.roleId }, data: { permissions: ["activity_log:read", "master:user:read"] } });
            pending = Promise.resolve(assign(assignToken, id, { role_id: grantRole.roleId }));
            await Bun.sleep(300);
        });
        if (!pending) throw new Error("request not started");
        expect((await pending).status).toBe(403);
        expect(await roleOf(id)).toBe(startRole.roleId);
    });

    test("hide ‖ assign: an assign that waits behind a Division hide gets 409 ROLE_DIVISION_HIDDEN", async () => {
        const hideRole = await createRoleFixture(PREFIX, "hide-race");
        const id = await target(startRole.roleId);
        let pending: Promise<Response> | undefined;
        await prisma.$transaction(async (tx) => {
            await takeLock(tx, DIVISION_TREE);
            await takeLock(tx, RBAC_GRANT);
            await tx.division.update({ where: { id: hideRole.divisionId }, data: { deleted_at: new Date() } });
            pending = Promise.resolve(assign(assignToken, id, { role_id: hideRole.roleId }));
            await Bun.sleep(300);
        });
        if (!pending) throw new Error("request not started");
        const res = await pending;
        expect(res.status).toBe(409);
        expect(((await res.json()) as { code: string }).code).toBe("ROLE_DIVISION_HIDDEN");
        expect(await prisma.account.count({ where: { role: { division_id: hideRole.divisionId } } })).toBe(0);
    });

    test("the old path /accounts/:id/position is gone", async () => {
        const id = await target(startRole.roleId);
        const res = await app.request(`${BASE}/${id}/position`, {
            method: "PATCH",
            headers: { Authorization: `Bearer ${assignToken}`, ...json },
            body: JSON.stringify({ position_id: plainRole.roleId }),
        });
        expect(res.status).toBe(404);
    });
});
