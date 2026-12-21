import { describe, test, expect, beforeAll, afterAll } from "bun:test";
import app from "../../../app.js";
import { encryptAccess } from "../../../lib/paseto.js";
import { getAllPermissions } from "../../../lib/permissions.js";
import { ResponseMasterUserSchema } from "../../../modules/application/master/user/user.schema.js";
import { cleanupRbacFixtures, createAccountFixture, createRoleFixture } from "../../fixtures/rbac.js";
import prisma from "../../../config/prisma.js";
import { TEST_SUPERADMIN_ID, TEST_STAFF_ID } from "../../setup.js";

const ALL_PERMS = getAllPermissions().map((p) => p.key);
const PREFIX = `mu-rt-${Date.now()}`;
let superToken: string;
let noPermToken: string;

beforeAll(async () => {
  superToken = await encryptAccess({ sub: TEST_SUPERADMIN_ID, role: "superadmin", perms: ALL_PERMS, is_system: true, email: "superadmin@test.local" });
  noPermToken = await encryptAccess({ sub: TEST_STAFF_ID, role: "staff", perms: [], is_system: false, email: "staff@test.local" });

  const role = await createRoleFixture(PREFIX, "staff");
  const accountId = await createAccountFixture(PREFIX, "carol", role.roleId);
  await prisma.user.update({ where: { account_id: accountId }, data: { first_name: "Carol", last_name: "White" } });
});

afterAll(() => cleanupRbacFixtures(PREFIX));

const auth = (t: string) => ({ Authorization: `Bearer ${t}` });

describe("GET /api/app/master/users", () => {
  test("401 without token", async () => {
    const res = await app.request("/api/app/master/users");
    expect(res.status).toBe(401);
  });

  test("403 without master:user:read", async () => {
    const res = await app.request("/api/app/master/users", { headers: auth(noPermToken) });
    expect(res.status).toBe(403);
  });

  test("200 returns thin list matching ResponseMasterUserSchema", async () => {
    const res = await app.request(`/api/app/master/users?search=${PREFIX}-carol`, { headers: auth(superToken) });
    expect(res.status).toBe(200);
    const body = (await res.json()) as { data: { items: unknown[]; total: number; page: number; take: number } };
    expect(Array.isArray(body.data.items)).toBe(true);
    expect(body.data.items.length).toBeGreaterThan(0);
    expect(ResponseMasterUserSchema.safeParse(body.data.items[0]).success).toBe(true);
    const carol = body.data.items
      .map((i) => ResponseMasterUserSchema.parse(i))
      .find((u) => u.email === `${PREFIX}-carol@test.local`);
    expect(carol?.first_name).toBe("Carol");
  });

  test("422 on invalid take", async () => {
    const res = await app.request("/api/app/master/users?take=999", { headers: auth(superToken) });
    expect(res.status).toBe(422);
  });
});
