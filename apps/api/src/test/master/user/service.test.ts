import { describe, test, expect, beforeAll, afterAll } from "bun:test";
import prisma from "../../../config/prisma.js";
import { listMasterUsers } from "../../../modules/application/master/user/user.service.js";
import { cleanupRbacFixtures, createRoleFixture } from "../../fixtures/rbac.js";

const PREFIX = `mu-svc-${Date.now()}`;

beforeAll(async () => {
  const normal = await createRoleFixture(PREFIX, "staff");
  const sys = await createRoleFixture(PREFIX, "sys", { isSystem: true });
  // The test reset seeds the `developer` Role (src/test/setup.ts → seedRbac).
  const developer = await prisma.role.findUniqueOrThrow({ where: { slug: "developer" } });

  const mk = async (email: string, status: "ACTIVE" | "SUSPENDED", roleId: string, first: string, last: string | null) => {
    await prisma.account.create({
      data: { email, password: "x", status, role_id: roleId, user: { create: { first_name: first, last_name: last } } },
    });
  };

  await mk(`${PREFIX}-anna@t.local`, "ACTIVE", normal.roleId, "Anna", "Smith");   // appears
  await mk(`${PREFIX}-bob@t.local`, "SUSPENDED", normal.roleId, "Bob", "Jones");  // excluded: suspended
  await mk(`${PREFIX}-sys@t.local`, "ACTIVE", sys.roleId, "Sysuser", null);       // excluded: system Position
  await mk(`${PREFIX}-dev@t.local`, "ACTIVE", developer.id, "Devon", null);       // excluded: developer slug
});

afterAll(() => cleanupRbacFixtures(PREFIX));

describe("listMasterUsers", () => {
  test("returns only ACTIVE, non-system, non-developer users with a profile", async () => {
    const res = await listMasterUsers({ take: 100, page: 1 });
    const emails = res.items.map((i) => i.email);
    expect(emails).toContain(`${PREFIX}-anna@t.local`);
    expect(emails).not.toContain(`${PREFIX}-bob@t.local`);
    expect(emails).not.toContain(`${PREFIX}-sys@t.local`);
    expect(emails).not.toContain(`${PREFIX}-dev@t.local`);
  });

  test("returns exactly the thin shape", async () => {
    const res = await listMasterUsers({ search: `${PREFIX}-anna` });
    const u = res.items.find((i) => i.email === `${PREFIX}-anna@t.local`);
    expect(u).toBeDefined();
    expect(Object.keys(u!).sort()).toEqual(["email", "first_name", "id", "last_name"]);
    expect(u!.first_name).toBe("Anna");
    expect(u!.last_name).toBe("Smith");
  });

  test("search matches first_name", async () => {
    const res = await listMasterUsers({ search: "Anna" });
    expect(res.items.some((i) => i.email === `${PREFIX}-anna@t.local`)).toBe(true);
  });

  test("paginates with total/page/take", async () => {
    const res = await listMasterUsers({ page: 1, take: 1 });
    expect(res.take).toBe(1);
    expect(res.page).toBe(1);
    expect(typeof res.total).toBe("number");
    expect(res.items.length).toBeLessThanOrEqual(1);
  });
});
