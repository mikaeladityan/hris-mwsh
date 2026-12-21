import { describe, test, expect, beforeAll, afterAll, spyOn } from "bun:test";
import prisma from "../../config/prisma.js";
import { NotFoundError, ConflictError, ForbiddenError } from "../../lib/errors.js";
import { verifyPassword } from "../../lib/password.js";
import { RBAC_GRANT, takeLock } from "../../lib/rbac/locks.js";
import * as UserService from "../../modules/application/user/user.service.js";
import * as s3Lib from "../../lib/s3.js";
import { cleanupRbacFixtures, createAccountFixture, createRoleFixture, type RoleFixture } from "../fixtures/rbac.js";
import { TEST_SUPERADMIN_ID } from "../setup.js";

const PREFIX = `test-user-${Date.now()}`;
const MISSING = "00000000-0000-0000-0000-000000000099";
let regular: RoleFixture;
let other: RoleFixture;
let rich: RoleFixture;
let hidden: RoleFixture;
let protectedRole: RoleFixture; // system Position
let devRoleId: string;          // slug "developer", seeded by src/test/setup.ts
let actorId: string;            // non-system actor (DB keys: activity_log:read)

async function createAccount(email: string, roleId: string, firstName = "Test") {
  const acc = await prisma.account.create({
    data: { email, password: "dummy-hash", status: "ACTIVE", role_id: roleId },
  });
  await prisma.user.create({
    data: { account_id: acc.id, first_name: firstName, last_name: "User" },
  });
  return acc;
}

beforeAll(async () => {
  regular = await createRoleFixture(PREFIX, "finance", { permissions: ["activity_log:read"] });
  other = await createRoleFixture(PREFIX, "other", { permissions: ["activity_log:read"] });
  rich = await createRoleFixture(PREFIX, "rich", { permissions: ["activity_log:read", "master:user:read"] });
  hidden = await createRoleFixture(PREFIX, "hidden", { hiddenDivision: true });
  protectedRole = await createRoleFixture(PREFIX, "protected", { isSystem: true });
  devRoleId = (await prisma.role.findUniqueOrThrow({ where: { slug: "developer" } })).id;
  actorId = await createAccountFixture(PREFIX, "actor", regular.roleId);
});

afterAll(() => cleanupRbacFixtures(PREFIX));

describe("list", () => {
  test("returns paginated list", async () => {
    const acc = await createAccount(`${PREFIX}-list1@t.com`, regular.roleId);
    const result = await UserService.list({ page: 1, take: 50 }, actorId);
    expect(result.items.map((i) => i.id)).toContain(acc.id);
  });

  test("marks protected accounts as is_restricted and names the Role", async () => {
    const prot = await createAccount(`${PREFIX}-list-prot@t.com`, protectedRole.roleId);
    const reg = await createAccount(`${PREFIX}-list-reg@t.com`, regular.roleId);
    const result = await UserService.list({ page: 1, take: 100 }, actorId);
    expect(result.items.find((i) => i.id === prot.id)?.is_restricted).toBe(true);
    const regItem = result.items.find((i) => i.id === reg.id);
    expect(regItem?.is_restricted).toBe(false);
    expect(regItem?.role).toEqual({
      id: regular.roleId,
      slug: `${PREFIX}-finance`,
      name: `${PREFIX} finance Divisi · ${PREFIX} finance Posisi`,
      is_system: false,
    });
  });

  test("filters by status", async () => {
    const suspended = await createAccount(`${PREFIX}-list-sus@t.com`, regular.roleId);
    await prisma.account.update({ where: { id: suspended.id }, data: { status: "SUSPENDED" } });
    const result = await UserService.list({ status: "SUSPENDED", page: 1, take: 50 }, actorId);
    expect(result.items.every((i) => i.status === "SUSPENDED")).toBe(true);
    expect(result.items.some((i) => i.id === suspended.id)).toBe(true);
  });

  test("filters by role_id", async () => {
    await createAccount(`${PREFIX}-list-role@t.com`, regular.roleId);
    const result = await UserService.list({ role_id: regular.roleId, page: 1, take: 50 }, actorId);
    expect(result.items.length).toBeGreaterThan(0);
    expect(result.items.every((i) => i.role.id === regular.roleId)).toBe(true);
  });

  test("searches by first_name", async () => {
    await createAccount(`${PREFIX}-srch@t.com`, regular.roleId, "Budi");
    const result = await UserService.list({ search: "Budi", page: 1, take: 50 }, actorId);
    expect(result.items.length).toBeGreaterThan(0);
  });

  test("returns correct pagination shape", async () => {
    const result = await UserService.list({ page: 1, take: 5 }, actorId);
    expect(result).toHaveProperty("items");
    expect(result).toHaveProperty("total");
    expect(result.page).toBe(1);
    expect(result.take).toBe(5);
  });

  test("excludes the actor's own account", async () => {
    const result = await UserService.list({ page: 1, take: 100 }, actorId);
    expect(result.items.some((i) => i.id === actorId)).toBe(false);
  });

  test("excludes accounts with the developer Role slug", async () => {
    const dev = await createAccount(`${PREFIX}-list-dev@t.com`, devRoleId, "Dev");
    const result = await UserService.list({ page: 1, take: 100 }, actorId);
    expect(result.items.some((i) => i.id === dev.id)).toBe(false);
  });
});

describe("listRoleOptions", () => {
  test("lists Roles with a display name and leaves out hidden Divisions", async () => {
    const options = await UserService.listRoleOptions();
    expect(options.find((o) => o.id === regular.roleId)).toEqual({
      id: regular.roleId,
      slug: `${PREFIX}-finance`,
      name: `${PREFIX} finance Divisi · ${PREFIX} finance Posisi`,
      is_system: false,
    });
    expect(options.some((o) => o.id === hidden.roleId)).toBe(false);
  });
});

describe("getById", () => {
  test("returns user detail", async () => {
    const acc = await createAccount(`${PREFIX}-get1@t.com`, regular.roleId, "Alice");
    const detail = await UserService.getById(acc.id);
    expect(detail.id).toBe(acc.id);
    expect(detail.email).toBe(`${PREFIX}-get1@t.com`);
    expect(detail.profile.first_name).toBe("Alice");
    expect(detail.role.id).toBe(regular.roleId);
  });

  test("throws NotFoundError for unknown id", async () => {
    await expect(UserService.getById(MISSING)).rejects.toThrow(NotFoundError);
  });

  test("still returns suspended account", async () => {
    const acc = await createAccount(`${PREFIX}-get-sus@t.com`, regular.roleId);
    await prisma.account.update({ where: { id: acc.id }, data: { status: "SUSPENDED" } });
    expect((await UserService.getById(acc.id)).status).toBe("SUSPENDED");
  });
});

describe("create", () => {
  test("creates account + user in one transaction", async () => {
    const result = await UserService.create({
      email: `${PREFIX}-create1@t.com`, password: "Password123!", role_id: regular.roleId, first_name: "John", last_name: "Doe",
    }, TEST_SUPERADMIN_ID);
    expect(result.email).toBe(`${PREFIX}-create1@t.com`);
    expect(result.status).toBe("ACTIVE");
    expect(result.profile).toMatchObject({ first_name: "John", last_name: "Doe" });
    expect(result.is_restricted).toBe(false);
    expect(result.role.id).toBe(regular.roleId);
  });

  test("rejects a system Role even for a system actor", async () => {
    await expect(UserService.create({
      email: `${PREFIX}-create-sys@t.com`, password: "Password123!", role_id: protectedRole.roleId, first_name: "System",
    }, TEST_SUPERADMIN_ID)).rejects.toThrow(ForbiddenError);
  });

  test("409 ROLE_DIVISION_HIDDEN for a Role in a hidden Division", async () => {
    await expect(UserService.create({
      email: `${PREFIX}-create-hidden@t.com`, password: "Password123!", role_id: hidden.roleId, first_name: "Hidden",
    }, TEST_SUPERADMIN_ID)).rejects.toMatchObject({ statusCode: 409, code: "ROLE_DIVISION_HIDDEN" });
  });

  test("delegation: a non-system actor cannot create with a Role holding a key it lacks", async () => {
    await expect(UserService.create({
      email: `${PREFIX}-create-rich@t.com`, password: "Password123!", role_id: rich.roleId, first_name: "Rich",
    }, actorId)).rejects.toThrow(ForbiddenError);
    await expect(UserService.create({
      email: `${PREFIX}-create-ok@t.com`, password: "Password123!", role_id: other.roleId, first_name: "Ok",
    }, actorId)).resolves.toMatchObject({ role: { id: other.roleId } });
  });

  test("throws ConflictError on duplicate email", async () => {
    await UserService.create({ email: `${PREFIX}-dup@t.com`, password: "Pass1234!", role_id: regular.roleId, first_name: "Dup" }, TEST_SUPERADMIN_ID);
    await expect(
      UserService.create({ email: `${PREFIX}-dup@t.com`, password: "Pass1234!", role_id: regular.roleId, first_name: "Dup2" }, TEST_SUPERADMIN_ID),
    ).rejects.toThrow(ConflictError);
  });

  test("throws NotFoundError for unknown role_id", async () => {
    await expect(
      UserService.create({ email: `${PREFIX}-no-role@t.com`, password: "Pass1234!", role_id: MISSING, first_name: "X" }, TEST_SUPERADMIN_ID),
    ).rejects.toThrow(NotFoundError);
  });
});

describe("update", () => {
  test("updates first_name and last_name", async () => {
    const acc = await createAccount(`${PREFIX}-upd-prof@t.com`, regular.roleId, "Before");
    const result = await UserService.update(acc.id, { first_name: "After", last_name: "Smith" });
    expect(result.profile.first_name).toBe("After");
    expect(result.profile.last_name).toBe("Smith");
  });

  test("throws ForbiddenError for protected target", async () => {
    const acc = await createAccount(`${PREFIX}-upd-prot@t.com`, protectedRole.roleId);
    await expect(UserService.update(acc.id, { first_name: "X" })).rejects.toThrow(ForbiddenError);
  });

  test("throws NotFoundError for unknown id", async () => {
    await expect(UserService.update(MISSING, { first_name: "X" })).rejects.toThrow(NotFoundError);
  });
});

describe("changeRole", () => {
  test("updates the Role and revokes refresh tokens", async () => {
    const acc = await createAccount(`${PREFIX}-chrole@t.com`, regular.roleId);
    await prisma.refreshToken.create({
      data: { jti: `jti-${Date.now()}-chrole`, family_id: "fid-chrole", account_id: acc.id, expires_at: new Date(Date.now() + 86_400_000) },
    });
    const result = await UserService.changeRole(acc.id, { role_id: other.roleId }, TEST_SUPERADMIN_ID);
    expect(result.role.id).toBe(other.roleId);
    expect(await prisma.refreshToken.count({ where: { account_id: acc.id, revoked_at: null } })).toBe(0);
  });

  test("403 for a protected target, the own account and a system Role", async () => {
    const prot = await createAccount(`${PREFIX}-chrole-prot@t.com`, protectedRole.roleId);
    await expect(UserService.changeRole(prot.id, { role_id: regular.roleId }, TEST_SUPERADMIN_ID)).rejects.toThrow(ForbiddenError);
    await expect(UserService.changeRole(actorId, { role_id: other.roleId }, actorId)).rejects.toThrow(ForbiddenError);
    const acc = await createAccount(`${PREFIX}-chrole-sys@t.com`, regular.roleId);
    await expect(UserService.changeRole(acc.id, { role_id: protectedRole.roleId }, TEST_SUPERADMIN_ID)).rejects.toThrow(ForbiddenError);
  });

  test("409 ROLE_DIVISION_HIDDEN and 403 delegation leave the Role unchanged", async () => {
    const acc = await createAccount(`${PREFIX}-chrole-deny@t.com`, regular.roleId);
    await expect(UserService.changeRole(acc.id, { role_id: hidden.roleId }, TEST_SUPERADMIN_ID)).rejects.toMatchObject({
      code: "ROLE_DIVISION_HIDDEN",
    });
    await expect(UserService.changeRole(acc.id, { role_id: rich.roleId }, actorId)).rejects.toThrow(/master:user:read/);
    expect((await prisma.account.findUniqueOrThrow({ where: { id: acc.id } })).role_id).toBe(regular.roleId);
  });

  test("throws NotFoundError for unknown new role_id", async () => {
    const acc = await createAccount(`${PREFIX}-chrole-norole@t.com`, regular.roleId);
    await expect(UserService.changeRole(acc.id, { role_id: MISSING }, TEST_SUPERADMIN_ID)).rejects.toThrow(NotFoundError);
  });
});

describe("changeStatus", () => {
  test("changes status to SUSPENDED and revokes tokens", async () => {
    const acc = await createAccount(`${PREFIX}-chst-sus@t.com`, regular.roleId);
    await prisma.refreshToken.create({
      data: { jti: `jti-${Date.now()}-sus`, family_id: "fid-sus", account_id: acc.id, expires_at: new Date(Date.now() + 86_400_000) },
    });
    const result = await UserService.changeStatus(acc.id, { status: "SUSPENDED" });
    expect(result.status).toBe("SUSPENDED");
    expect(await prisma.refreshToken.count({ where: { account_id: acc.id, revoked_at: null } })).toBe(0);
  });

  test("changes status to ACTIVE without revoking tokens", async () => {
    const acc = await createAccount(`${PREFIX}-chst-act@t.com`, regular.roleId);
    await prisma.account.update({ where: { id: acc.id }, data: { status: "SUSPENDED" } });
    await prisma.refreshToken.create({
      data: { jti: `jti-${Date.now()}-act`, family_id: "fid-act", account_id: acc.id, expires_at: new Date(Date.now() + 86_400_000) },
    });
    const result = await UserService.changeStatus(acc.id, { status: "ACTIVE" });
    expect(result.status).toBe("ACTIVE");
    expect(await prisma.refreshToken.count({ where: { account_id: acc.id, revoked_at: null } })).toBe(1);
  });

  test("throws ForbiddenError for protected target", async () => {
    const acc = await createAccount(`${PREFIX}-chst-prot@t.com`, protectedRole.roleId);
    await expect(UserService.changeStatus(acc.id, { status: "SUSPENDED" })).rejects.toThrow(ForbiddenError);
  });

  test("throws NotFoundError for unknown id", async () => {
    await expect(UserService.changeStatus(MISSING, { status: "ACTIVE" })).rejects.toThrow(NotFoundError);
  });
});

describe("resetPassword", () => {
  test("returns success ack (no password echoed back) and revokes tokens", async () => {
    const acc = await createAccount(`${PREFIX}-reset@t.com`, regular.roleId);
    await prisma.refreshToken.create({
      data: { jti: `jti-${Date.now()}-reset`, family_id: "fid-reset", account_id: acc.id, expires_at: new Date(Date.now() + 86_400_000) },
    });
    const result = await UserService.resetPassword(acc.id, "Adm1n$etPass!");
    expect(result).toEqual({ success: true });
    expect(await prisma.refreshToken.count({ where: { account_id: acc.id, revoked_at: null } })).toBe(0);
  });

  test("stores the admin-supplied password (hashed), not a generated one", async () => {
    const acc = await createAccount(`${PREFIX}-reset-pw@t.com`, regular.roleId);
    const before = await prisma.account.findUniqueOrThrow({ where: { id: acc.id } });
    await UserService.resetPassword(acc.id, "Adm1n$etPass!");
    const after = await prisma.account.findUniqueOrThrow({ where: { id: acc.id } });
    expect(after.password).not.toBe(before.password);
    expect(await verifyPassword(after.password, "Adm1n$etPass!")).toBe(true);
  });

  test("throws ForbiddenError for protected target", async () => {
    const acc = await createAccount(`${PREFIX}-reset-prot@t.com`, protectedRole.roleId);
    await expect(UserService.resetPassword(acc.id, "Adm1n$etPass!")).rejects.toThrow(ForbiddenError);
  });
});

describe("hardDelete", () => {
  test("cascades user_signatures and leaves S3 objects untouched", async () => {
    const deleteSpy = spyOn(s3Lib, "deleteObject").mockImplementation(async () => {});
    try {
      const acc = await createAccount(`${PREFIX}-hard-sig@t.com`, regular.roleId);
      const user = await prisma.user.findUniqueOrThrow({ where: { account_id: acc.id } });
      await prisma.userSignature.create({ data: { user_id: user.id, file_key: `signatures/${acc.id}/old.webp`, deactivated_at: new Date() } });
      await prisma.userSignature.create({ data: { user_id: user.id, file_key: `signatures/${acc.id}/active.webp` } });
      await prisma.account.update({ where: { id: acc.id }, data: { status: "SUSPENDED" } });
      await UserService.hardDelete(acc.id);
      expect(await prisma.userSignature.count({ where: { user_id: user.id } })).toBe(0);
      expect(deleteSpy).not.toHaveBeenCalled();
    } finally {
      deleteSpy.mockRestore();
    }
  });

  test("permanently deletes a suspended account and cascades", async () => {
    const acc = await createAccount(`${PREFIX}-hard@t.com`, regular.roleId);
    await prisma.account.update({ where: { id: acc.id }, data: { status: "SUSPENDED" } });
    expect((await UserService.hardDelete(acc.id)).message).toBe("User permanently deleted");
    expect(await prisma.account.findUnique({ where: { id: acc.id } })).toBeNull();
    expect(await prisma.user.findUnique({ where: { account_id: acc.id } })).toBeNull();
  });

  test("throws ConflictError for a non-suspended account", async () => {
    const acc = await createAccount(`${PREFIX}-hard-live@t.com`, regular.roleId);
    await expect(UserService.hardDelete(acc.id)).rejects.toThrow(ConflictError);
  });

  test("throws ForbiddenError for a suspended protected target", async () => {
    const acc = await createAccount(`${PREFIX}-hard-prot@t.com`, protectedRole.roleId);
    await prisma.account.update({ where: { id: acc.id }, data: { status: "SUSPENDED" } });
    await expect(UserService.hardDelete(acc.id)).rejects.toThrow(ForbiddenError);
  });

  test("throws NotFoundError for unknown id", async () => {
    await expect(UserService.hardDelete(MISSING)).rejects.toThrow(NotFoundError);
  });
});

// #133: the protected-Role check must hold under RBAC_GRANT. A holder transaction takes the lock and moves
// the target to a protected Role (the lock and write of changeRole). The operation's pre-check reads the
// committed, unprotected Role and passes; the operation must then wait on the lock, re-read, and refuse.
describe("protected Role re-check under RBAC_GRANT (#133)", () => {
  const WAIT_MS = 300;

  async function raceRoleChange<T>(accountId: string, call: () => Promise<T>): Promise<{ pendingWhileHeld: boolean; outcome: PromiseSettledResult<T> }> {
    let settled = false;
    let started: Promise<T> | undefined;
    let pendingWhileHeld = false;
    await prisma.$transaction(async (tx) => {
      await takeLock(tx, RBAC_GRANT);
      await tx.account.update({ where: { id: accountId }, data: { role_id: protectedRole.roleId } });
      started = call().finally(() => {
        settled = true;
      });
      started.catch(() => undefined);
      await Bun.sleep(WAIT_MS);
      pendingWhileHeld = !settled;
    });
    if (!started) throw new Error("service call not started");
    const [outcome] = await Promise.allSettled([started]);
    return { pendingWhileHeld, outcome: outcome! };
  }

  test("changeStatus refuses a target that became protected while it waited", async () => {
    const acc = await createAccount(`${PREFIX}-race-status@t.com`, regular.roleId);
    const { pendingWhileHeld, outcome } = await raceRoleChange(acc.id, () => UserService.changeStatus(acc.id, { status: "SUSPENDED" }));
    expect(pendingWhileHeld).toBe(true);
    expect(outcome.status).toBe("rejected");
    expect((outcome as PromiseRejectedResult).reason).toBeInstanceOf(ForbiddenError);
    expect((await prisma.account.findUniqueOrThrow({ where: { id: acc.id } })).status).toBe("ACTIVE");
  });

  test("resetPassword refuses a target that became protected while it waited", async () => {
    const acc = await createAccount(`${PREFIX}-race-reset@t.com`, regular.roleId);
    const { pendingWhileHeld, outcome } = await raceRoleChange(acc.id, () => UserService.resetPassword(acc.id, "Adm1n$etPass!"));
    expect(pendingWhileHeld).toBe(true);
    expect(outcome.status).toBe("rejected");
    expect((outcome as PromiseRejectedResult).reason).toBeInstanceOf(ForbiddenError);
    expect((await prisma.account.findUniqueOrThrow({ where: { id: acc.id } })).password).toBe("dummy-hash");
  });

  test("hardDelete refuses a target that became protected while it waited", async () => {
    const acc = await createAccount(`${PREFIX}-race-hard@t.com`, regular.roleId);
    await prisma.account.update({ where: { id: acc.id }, data: { status: "SUSPENDED" } });
    const { pendingWhileHeld, outcome } = await raceRoleChange(acc.id, () => UserService.hardDelete(acc.id));
    expect(pendingWhileHeld).toBe(true);
    expect(outcome.status).toBe("rejected");
    expect((outcome as PromiseRejectedResult).reason).toBeInstanceOf(ForbiddenError);
    expect(await prisma.account.findUnique({ where: { id: acc.id } })).not.toBeNull();
  });
});
