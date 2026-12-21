import { describe, test, expect, beforeAll, afterAll } from "bun:test";
import app from "../../app.js";
import prisma from "../../config/prisma.js";
import { encryptAccess } from "../../lib/paseto.js";
import { ResponseRoleOptionSchema } from "@hris/shared/rbac/role/role-options.schema";
import { ResponseUserSchema } from "../../modules/application/user/user.schema.js";
import { cleanupRbacFixtures, createAccountFixture, createRoleFixture, type RoleFixture } from "../fixtures/rbac.js";
import { TEST_SUPERADMIN_ID, TEST_STAFF_ID } from "../setup.js";

const BASE = "/api/app/users";
const PREFIX = `us-rt-${Date.now()}`;
const json = { "Content-Type": "application/json" };
const auth = (t: string) => ({ Authorization: `Bearer ${t}` });

let superToken: string;
let noPermToken: string;
let actorToken: string;
let actorId: string;
let regular: RoleFixture;
let rich: RoleFixture;
let hidden: RoleFixture;
let system: RoleFixture;
let counter = 0;

beforeAll(async () => {
  superToken = await encryptAccess({
    sub: TEST_SUPERADMIN_ID, role: "superadmin", perms: ["user:read", "user:create", "user:update", "user:delete"], is_system: true, email: "superadmin@test.local",
  });
  noPermToken = await encryptAccess({ sub: TEST_STAFF_ID, role: "staff", perms: [], is_system: false, email: "staff@test.local" });

  regular = await createRoleFixture(PREFIX, "finance", { permissions: ["activity_log:read"] });
  rich = await createRoleFixture(PREFIX, "rich", { permissions: ["activity_log:read", "master:user:read"] });
  hidden = await createRoleFixture(PREFIX, "hidden", { hiddenDivision: true });
  system = await createRoleFixture(PREFIX, "system", { isSystem: true });
  const actorRole = await createRoleFixture(PREFIX, "actor", { permissions: ["user:read", "user:create", "user:update", "activity_log:read"] });
  actorId = await createAccountFixture(PREFIX, "actor", actorRole.roleId);
  actorToken = await encryptAccess({
    sub: actorId, role: `${PREFIX}-actor`, perms: ["user:read", "user:create", "user:update"], is_system: false, email: `${PREFIX}-actor@test.local`,
  });
});

afterAll(async () => {
  await prisma.account.deleteMany({ where: { email: { contains: PREFIX } } });
  await cleanupRbacFixtures(PREFIX);
});

async function createTestAccount(roleId = regular.roleId) {
  counter += 1;
  return prisma.account.create({
    data: {
      email: `${PREFIX}-${counter}@t.com`, password: "dummy", status: "ACTIVE", role_id: roleId,
      user: { create: { first_name: "Test", last_name: "User" } },
    },
  });
}

const newUser = (roleId: string) => {
  counter += 1;
  return { email: `${PREFIX}-new-${counter}@t.com`, password: "Password123!", role_id: roleId, first_name: "New" };
};
const post = (token: string, body: object) =>
  app.request(BASE, { method: "POST", headers: { ...auth(token), ...json }, body: JSON.stringify(body) });
const patchRole = (token: string, id: string, roleId: string) =>
  app.request(`${BASE}/${id}/role`, { method: "PATCH", headers: { ...auth(token), ...json }, body: JSON.stringify({ role_id: roleId }) });

describe("GET /api/app/users", () => {
  test("401 without token", async () => {
    expect((await app.request(BASE)).status).toBe(401);
  });

  test("403 without user:read", async () => {
    expect((await app.request(BASE, { headers: auth(noPermToken) })).status).toBe(403);
  });

  test("200 returns paginated list with role", async () => {
    await createTestAccount();
    const res = await app.request(`${BASE}?role_id=${regular.roleId}`, { headers: auth(superToken) });
    expect(res.status).toBe(200);
    const body = (await res.json()) as { data: { items: unknown[]; total: number } };
    expect(body.data.total).toBeGreaterThan(0);
    expect(ResponseUserSchema.array().safeParse(body.data.items).success).toBe(true);
  });
});

describe("GET /api/app/users/role-options", () => {
  test("401, 403, then 200 without hidden-Division Roles", async () => {
    expect((await app.request(`${BASE}/role-options`)).status).toBe(401);
    expect((await app.request(`${BASE}/role-options`, { headers: auth(noPermToken) })).status).toBe(403);
    const res = await app.request(`${BASE}/role-options`, { headers: auth(superToken) });
    expect(res.status).toBe(200);
    const body = (await res.json()) as { data: unknown };
    const options = ResponseRoleOptionSchema.array().parse(body.data);
    expect(options.some((o) => o.id === regular.roleId)).toBe(true);
    expect(options.some((o) => o.id === hidden.roleId)).toBe(false);
  });
});

describe("POST /api/app/users", () => {
  test("401 and 403 without user:create", async () => {
    expect((await app.request(BASE, { method: "POST", headers: json, body: JSON.stringify(newUser(regular.roleId)) })).status).toBe(401);
    expect((await post(noPermToken, newUser(regular.roleId))).status).toBe(403);
  });

  test("201 for a Role inside the actor's access; 422 for the old position_id field", async () => {
    expect((await post(actorToken, newUser(regular.roleId))).status).toBe(201);
    const { role_id, ...rest } = newUser(regular.roleId);
    expect((await post(actorToken, { ...rest, position_id: role_id })).status).toBe(422);
  });

  test("403 delegation, 403 system Role (also for a system actor), 409 hidden Division", async () => {
    const denied = await post(actorToken, newUser(rich.roleId));
    expect(denied.status).toBe(403);
    expect(((await denied.json()) as { message: string }).message).toContain("master:user:read");
    expect((await post(superToken, newUser(system.roleId))).status).toBe(403);
    const hiddenRes = await post(superToken, newUser(hidden.roleId));
    expect(hiddenRes.status).toBe(409);
    expect(((await hiddenRes.json()) as { code: string }).code).toBe("ROLE_DIVISION_HIDDEN");
  });
});

describe("PATCH /api/app/users/:id/role", () => {
  test("401 and 403 without user:update", async () => {
    const acc = await createTestAccount();
    expect((await app.request(`${BASE}/${acc.id}/role`, { method: "PATCH", headers: json, body: JSON.stringify({ role_id: rich.roleId }) })).status).toBe(401);
    expect((await patchRole(noPermToken, acc.id, rich.roleId)).status).toBe(403);
  });

  test("200 changes the Role", async () => {
    const acc = await createTestAccount(rich.roleId);
    const res = await patchRole(actorToken, acc.id, regular.roleId);
    expect(res.status).toBe(200);
    const body = (await res.json()) as { data: unknown };
    expect(ResponseUserSchema.parse(body.data).role.id).toBe(regular.roleId);
  });

  test("403 delegation, 403 system Role, 403 own account, 409 hidden Division", async () => {
    const acc = await createTestAccount();
    expect((await patchRole(actorToken, acc.id, rich.roleId)).status).toBe(403);
    expect((await patchRole(superToken, acc.id, system.roleId)).status).toBe(403);
    expect((await patchRole(actorToken, actorId, regular.roleId)).status).toBe(403);
    const res = await patchRole(superToken, acc.id, hidden.roleId);
    expect(res.status).toBe(409);
    expect(((await res.json()) as { code: string }).code).toBe("ROLE_DIVISION_HIDDEN");
    expect((await prisma.account.findUniqueOrThrow({ where: { id: acc.id } })).role_id).toBe(regular.roleId);
  });

  test("the old path /:id/position is gone", async () => {
    const acc = await createTestAccount();
    const res = await app.request(`${BASE}/${acc.id}/position`, {
      method: "PATCH", headers: { ...auth(superToken), ...json }, body: JSON.stringify({ position_id: regular.roleId }),
    });
    expect(res.status).toBe(404);
  });
});

describe("PATCH /api/app/users/:id/status", () => {
  test("200 suspends an active user", async () => {
    const acc = await createTestAccount();
    const res = await app.request(`${BASE}/${acc.id}/status`, {
      method: "PATCH", headers: { ...auth(superToken), ...json }, body: JSON.stringify({ status: "SUSPENDED" }),
    });
    expect(res.status).toBe(200);
    expect(((await res.json()) as { data: { status: string } }).data.status).toBe("SUSPENDED");
  });

  test("403 without user:update and 401 without token", async () => {
    const path = `${BASE}/00000000-0000-0000-0000-000000000000/status`;
    const body = JSON.stringify({ status: "SUSPENDED" });
    expect((await app.request(path, { method: "PATCH", headers: { ...auth(noPermToken), ...json }, body })).status).toBe(403);
    expect((await app.request(path, { method: "PATCH", headers: json, body })).status).toBe(401);
  });

  // Regression: Zod 4 .uuid() is strict RFC 9562; Postgres accepts any 8-4-4-4-12 hex. Param validation uses guid.
  test("404 (not 422) for a well-formed non-RFC-version guid; 422 for a malformed id", async () => {
    const body = JSON.stringify({ status: "SUSPENDED" });
    const headers = { ...auth(superToken), ...json };
    expect((await app.request(`${BASE}/bbbbbbbb-0000-0000-0000-000000000099/status`, { method: "PATCH", headers, body })).status).toBe(404);
    expect((await app.request(`${BASE}/not-a-uuid/status`, { method: "PATCH", headers, body })).status).toBe(422);
  });

  test("200 unsuspends a suspended user and is idempotent for an active user", async () => {
    const acc = await createTestAccount();
    await prisma.account.update({ where: { id: acc.id }, data: { status: "SUSPENDED" } });
    const headers = { ...auth(superToken), ...json };
    const body = JSON.stringify({ status: "ACTIVE" });
    expect((await app.request(`${BASE}/${acc.id}/status`, { method: "PATCH", headers, body })).status).toBe(200);
    expect((await app.request(`${BASE}/${acc.id}/status`, { method: "PATCH", headers, body })).status).toBe(200);
  });
});

describe("DELETE /api/app/users/:id/hard", () => {
  test("200 deletes a suspended user; 409 for a live user; 403 without user:delete", async () => {
    const acc = await createTestAccount();
    await prisma.account.update({ where: { id: acc.id }, data: { status: "SUSPENDED" } });
    const ok = await app.request(`${BASE}/${acc.id}/hard`, { method: "DELETE", headers: auth(superToken) });
    expect(ok.status).toBe(200);
    expect(((await ok.json()) as { data: { message: string } }).data.message).toBe("User permanently deleted");
    const live = await createTestAccount();
    expect((await app.request(`${BASE}/${live.id}/hard`, { method: "DELETE", headers: auth(superToken) })).status).toBe(409);
    expect((await app.request(`${BASE}/00000000-0000-0000-0000-000000000000/hard`, { method: "DELETE", headers: auth(noPermToken) })).status).toBe(403);
  });
});

describe("User routes — 401 and 403 on detail, profile, reset-password and hard delete", () => {
  const ID = "00000000-0000-0000-0000-000000000000";
  const ROUTES: Array<[string, string, object?]> = [
    ["GET", `/${ID}`],
    ["PATCH", `/${ID}/profile`, { first_name: "X" }],
    ["POST", `/${ID}/reset-password`, { password: "Password123!" }],
    ["DELETE", `/${ID}/hard`],
  ];
  const send = (method: string, path: string, headers: Record<string, string>, body?: object) =>
    app.request(`${BASE}${path}`, { method, headers: body ? { ...headers, ...json } : headers, ...(body ? { body: JSON.stringify(body) } : {}) });

  test("401 without a token for every route", async () => {
    for (const [method, path, body] of ROUTES) {
      expect((await send(method, path, {}, body)).status).toBe(401);
    }
  });

  test("403 without the user key for detail, profile and reset-password", async () => {
    for (const [method, path, body] of ROUTES.slice(0, 3)) {
      expect((await send(method, path, auth(noPermToken), body)).status).toBe(403);
    }
  });
});
