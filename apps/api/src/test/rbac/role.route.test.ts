import { afterAll, beforeAll, describe, expect, test } from "bun:test";
import app from "../../app.js";
import prisma from "../../config/prisma.js";
import { encryptAccess } from "../../lib/paseto.js";
import { ResponseRoleListSchema, ResponseRoleSchema } from "../../modules/application/rbac/role/role.schema.js";
import { cleanupRbacFixtures, createAccountFixture, createRoleFixture, type RoleFixture } from "../fixtures/rbac.js";
import { TEST_STAFF_ID, TEST_SUPERADMIN_ID } from "../setup.js";

const BASE = "/api/app/rbac/roles";
const PREFIX = `rrt-${Date.now()}`;
const ID = "11111111-1111-4111-8111-111111111111";
const json = { "Content-Type": "application/json" };

let superToken: string;
let noPermToken: string;
let assignOnlyToken: string;
let managerToken: string;
let managerRole: RoleFixture;

beforeAll(async () => {
    superToken = await encryptAccess({ sub: TEST_SUPERADMIN_ID, role: "superadmin", perms: [], is_system: true, email: "superadmin@test.local" });
    noPermToken = await encryptAccess({ sub: TEST_STAFF_ID, role: "staff", perms: [], is_system: false, email: "staff@test.local" });
    assignOnlyToken = await encryptAccess({ sub: TEST_STAFF_ID, role: "staff", perms: ["system:account:assign"], is_system: false, email: "staff@test.local" });
    managerRole = await createRoleFixture(PREFIX, "manager", { permissions: ["system:role:manage", "activity_log:read"] });
    const managerId = await createAccountFixture(PREFIX, "manager", managerRole.roleId);
    managerToken = await encryptAccess({
        sub: managerId,
        role: `${PREFIX}-manager`,
        perms: ["system:role:manage", "activity_log:read"],
        is_system: false,
        email: `${PREFIX}-manager@test.local`,
    });
});

afterAll(() => cleanupRbacFixtures(PREFIX));

const send = (method: string, path: string, token?: string, body?: object) =>
    app.request(`${BASE}${path}`, {
        method,
        headers: { ...(token ? { Authorization: `Bearer ${token}` } : {}), ...(body ? json : {}) },
        ...(body ? { body: JSON.stringify(body) } : {}),
    });

const ENDPOINTS: Array<[string, string, object?]> = [
    ["GET", ""],
    ["GET", `/${ID}`],
    ["POST", "", { division_id: ID, position_id: ID }],
    ["PUT", `/${ID}/permissions`, { permissions: [] }],
    ["DELETE", `/${ID}`],
];

describe("Role routes — auth", () => {
    test("401 without a token and 403 without an RBAC key", async () => {
        for (const [method, path, body] of ENDPOINTS) {
            expect((await send(method, path, undefined, body)).status).toBe(401);
            expect((await send(method, path, noPermToken, body)).status).toBe(403);
        }
    });

    test("account:assign reads Roles without Account data and cannot mutate", async () => {
        const fixture = await createRoleFixture(PREFIX, "read", { permissions: ["activity_log:read"] });
        await createAccountFixture(PREFIX, "read", fixture.roleId);
        const list = await send("GET", `?division_id=${fixture.divisionId}`, assignOnlyToken);
        expect(list.status).toBe(200);
        const listBody = (await list.json()) as { data: unknown };
        expect(ResponseRoleListSchema.safeParse(listBody.data).success).toBe(true);
        const detail = await send("GET", `/${fixture.roleId}`, assignOnlyToken);
        expect(detail.status).toBe(200);
        const text = await detail.text();
        expect(text).not.toContain("@test.local");
        expect(text).not.toContain("\"email\"");
        for (const [method, path, body] of ENDPOINTS.filter(([m]) => m !== "GET")) {
            expect((await send(method, path, assignOnlyToken, body)).status).toBe(403);
        }
    });
});

describe("Role routes — behaviour", () => {
    test("POST 201 then 409 for the same pair; 403 for a system Position", async () => {
        const division = await prisma.division.create({ data: { name: `${PREFIX} Post Div`, slug: `${PREFIX}-post-div` } });
        const position = await prisma.position.create({ data: { name: `${PREFIX} Post Pos`, slug: `${PREFIX}-post-pos`, rank: 20_100 } });
        const created = await send("POST", "", managerToken, { division_id: division.id, position_id: position.id });
        expect(created.status).toBe(201);
        expect(ResponseRoleSchema.safeParse(((await created.json()) as { data: unknown }).data).success).toBe(true);
        expect((await send("POST", "", managerToken, { division_id: division.id, position_id: position.id })).status).toBe(409);
        const system = await prisma.position.findUniqueOrThrow({ where: { slug: "superadmin" } });
        expect((await send("POST", "", managerToken, { division_id: division.id, position_id: system.id })).status).toBe(403);
    });

    test("AC17: PUT permissions with the removed key outlet:stock:read answers 422 and nothing is saved", async () => {
        const target = await createRoleFixture(PREFIX, "removed-key", { permissions: ["activity_log:read"] });
        const res = await send("PUT", `/${target.roleId}/permissions`, superToken, { permissions: ["outlet:stock:read"] });
        expect(res.status).toBe(422);
        expect(((await res.json()) as { message: string }).message).toContain("Permission key tidak valid: outlet:stock:read");
        const stored = await prisma.role.findUniqueOrThrow({ where: { id: target.roleId }, select: { permissions: true } });
        expect(stored.permissions).toEqual(["activity_log:read"]);
    });

    test("PUT permissions: 422 unknown key, 422 system Role, 403 key not held, 200 held key and removal", async () => {
        const target = await createRoleFixture(PREFIX, "put", { permissions: ["master:user:read"] });
        expect((await send("PUT", `/${target.roleId}/permissions`, managerToken, { permissions: ["x:y:z"] })).status).toBe(422);
        const system = await prisma.role.findUniqueOrThrow({ where: { slug: "superadmin" } });
        expect((await send("PUT", `/${system.id}/permissions`, superToken, { permissions: [] })).status).toBe(422);

        const denied = await send("PUT", `/${target.roleId}/permissions`, managerToken, { permissions: ["master:user:read", "user:create"] });
        expect(denied.status).toBe(403);
        expect(((await denied.json()) as { message: string }).message).toContain("user:create");

        const removed = await send("PUT", `/${target.roleId}/permissions`, managerToken, { permissions: ["activity_log:read"] });
        expect(removed.status).toBe(200);
        expect(((await removed.json()) as { data: { permissions: string[] } }).data.permissions).toEqual(["activity_log:read"]);
    });

    test("stale token: a key revoked in the DB cannot be delegated although the token still holds it", async () => {
        const target = await createRoleFixture(PREFIX, "stale");
        await prisma.role.update({ where: { id: managerRole.roleId }, data: { permissions: ["system:role:manage"] } });
        try {
            const res = await send("PUT", `/${target.roleId}/permissions`, managerToken, { permissions: ["activity_log:read"] });
            expect(res.status).toBe(403);
            expect((await prisma.role.findUniqueOrThrow({ where: { id: target.roleId } })).permissions).toEqual([]);
        } finally {
            await prisma.role.update({ where: { id: managerRole.roleId }, data: { permissions: ["system:role:manage", "activity_log:read"] } });
        }
    });

    test("PUT permissions: 413 for a body over 64 KiB", async () => {
        const target = await createRoleFixture(PREFIX, "put-big");
        const res = await send("PUT", `/${target.roleId}/permissions`, managerToken, { permissions: Array(5_000).fill("activity_log:read") });
        expect(res.status).toBe(413);
        expect((await prisma.role.findUniqueOrThrow({ where: { id: target.roleId } })).permissions).toEqual([]);
    });

    test("DELETE: 409 with an Account, 403 for a system Role, 200 otherwise", async () => {
        const used = await createRoleFixture(PREFIX, "del-used");
        await createAccountFixture(PREFIX, "del-used", used.roleId);
        expect((await send("DELETE", `/${used.roleId}`, managerToken)).status).toBe(409);
        const system = await prisma.role.findUniqueOrThrow({ where: { slug: "developer" } });
        expect((await send("DELETE", `/${system.id}`, superToken)).status).toBe(403);
        const free = await createRoleFixture(PREFIX, "del-free");
        expect((await send("DELETE", `/${free.roleId}`, managerToken)).status).toBe(200);
    });
});
