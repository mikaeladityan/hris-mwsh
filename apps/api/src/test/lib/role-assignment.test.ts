import { afterAll, beforeAll, describe, expect, test } from "bun:test";
import prisma from "../../config/prisma.js";
import { ConflictError, ForbiddenError, NotFoundError } from "../../lib/errors.js";
import { RBAC_GRANT, takeLock } from "../../lib/rbac/locks.js";
import {
    assertPermissionsDelegable,
    assertRoleAssignable,
    type RoleAssignmentVia,
} from "../../lib/rbac/role-assignment.js";
import { cleanupRbacFixtures, createAccountFixture, createRoleFixture, type RoleFixture } from "../fixtures/rbac.js";
import { TEST_SUPERADMIN_ID } from "../setup.js";

const PREFIX = `rasg-${Date.now()}`;
const MISSING = "11111111-1111-4111-8111-111111111111";

let actorRole: RoleFixture;
let plainRole: RoleFixture;
let richRole: RoleFixture;
let systemRole: RoleFixture;
let hiddenRole: RoleFixture;
let actorId: string;
let targetId: string;
let protectedTargetId: string;

beforeAll(async () => {
    actorRole = await createRoleFixture(PREFIX, "actor", { permissions: ["system:account:assign", "activity_log:read"] });
    plainRole = await createRoleFixture(PREFIX, "plain", { permissions: ["activity_log:read"] });
    richRole = await createRoleFixture(PREFIX, "rich", { permissions: ["activity_log:read", "master:user:read"] });
    systemRole = await createRoleFixture(PREFIX, "system", { isSystem: true });
    hiddenRole = await createRoleFixture(PREFIX, "hidden", { hiddenDivision: true });
    actorId = await createAccountFixture(PREFIX, "actor", actorRole.roleId);
    targetId = await createAccountFixture(PREFIX, "target", plainRole.roleId);
    protectedTargetId = await createAccountFixture(PREFIX, "protected", systemRole.roleId);
});

afterAll(() => cleanupRbacFixtures(PREFIX));

const assign = (input: { actorId: string; targetAccountId: string | null; roleId: string; via: RoleAssignmentVia }) =>
    prisma.$transaction(async (tx) => {
        await takeLock(tx, RBAC_GRANT);
        return assertRoleAssignable(tx, input);
    });

const delegate = (actor: string, keys: string[]) =>
    prisma.$transaction(async (tx) => {
        await takeLock(tx, RBAC_GRANT);
        await assertPermissionsDelegable(tx, actor, keys);
    });

describe("assertRoleAssignable", () => {
    test("returns the Role when the actor holds every key of it", async () => {
        const role = await assign({ actorId, targetAccountId: targetId, roleId: plainRole.roleId, via: "rbac" });
        expect(role).toMatchObject({ id: plainRole.roleId, slug: `${PREFIX}-plain`, permissions: ["activity_log:read"] });
        expect(role.position.is_system).toBe(false);
    });

    test("allows the create path (no target account)", async () => {
        await expect(assign({ actorId, targetAccountId: null, roleId: plainRole.roleId, via: "user" })).resolves.toMatchObject({
            id: plainRole.roleId,
        });
    });

    test("403 when the actor changes the own account", async () => {
        await expect(assign({ actorId, targetAccountId: actorId, roleId: plainRole.roleId, via: "rbac" })).rejects.toThrow(ForbiddenError);
    });

    test("404 for a missing Role and for a missing target account", async () => {
        await expect(assign({ actorId, targetAccountId: targetId, roleId: MISSING, via: "rbac" })).rejects.toThrow(NotFoundError);
        await expect(assign({ actorId, targetAccountId: MISSING, roleId: plainRole.roleId, via: "rbac" })).rejects.toThrow(NotFoundError);
    });

    test("409 ROLE_DIVISION_HIDDEN for a Role in a hidden Division", async () => {
        const error = await assign({ actorId, targetAccountId: targetId, roleId: hiddenRole.roleId, via: "rbac" }).catch((e: unknown) => e);
        expect(error).toBeInstanceOf(ConflictError);
        expect(error).toMatchObject({ statusCode: 409, code: "ROLE_DIVISION_HIDDEN" });
    });

    test("403 when a non-system actor assigns a system Role", async () => {
        await expect(assign({ actorId, targetAccountId: targetId, roleId: systemRole.roleId, via: "rbac" })).rejects.toThrow(ForbiddenError);
    });

    test("403 when a non-system actor changes an account that holds a system Role", async () => {
        await expect(
            assign({ actorId, targetAccountId: protectedTargetId, roleId: plainRole.roleId, via: "rbac" }),
        ).rejects.toThrow(ForbiddenError);
    });

    test("a system actor (from the DB) may assign a system Role through RBAC", async () => {
        await expect(
            assign({ actorId: TEST_SUPERADMIN_ID, targetAccountId: targetId, roleId: systemRole.roleId, via: "rbac" }),
        ).resolves.toMatchObject({ id: systemRole.roleId });
    });

    test("the user path rejects system Roles and protected targets for every actor", async () => {
        await expect(
            assign({ actorId: TEST_SUPERADMIN_ID, targetAccountId: targetId, roleId: systemRole.roleId, via: "user" }),
        ).rejects.toThrow(ForbiddenError);
        await expect(
            assign({ actorId: TEST_SUPERADMIN_ID, targetAccountId: protectedTargetId, roleId: plainRole.roleId, via: "user" }),
        ).rejects.toThrow(ForbiddenError);
        await expect(
            assign({ actorId: TEST_SUPERADMIN_ID, targetAccountId: null, roleId: systemRole.roleId, via: "user" }),
        ).rejects.toThrow(ForbiddenError);
    });

    test("403 with the missing key when the Role holds a key the actor lacks", async () => {
        await expect(assign({ actorId, targetAccountId: targetId, roleId: richRole.roleId, via: "rbac" })).rejects.toThrow(
            /master:user:read/,
        );
        await expect(assign({ actorId, targetAccountId: null, roleId: richRole.roleId, via: "user" })).rejects.toThrow(ForbiddenError);
    });

    test("reads the actor's keys from the DB, not from a token", async () => {
        await prisma.role.update({ where: { id: actorRole.roleId }, data: { permissions: ["system:account:assign"] } });
        try {
            await expect(assign({ actorId, targetAccountId: targetId, roleId: plainRole.roleId, via: "rbac" })).rejects.toThrow(
                /activity_log:read/,
            );
        } finally {
            await prisma.role.update({ where: { id: actorRole.roleId }, data: { permissions: ["system:account:assign", "activity_log:read"] } });
        }
    });

    test("waits for the target row lock and checks the committed Role", async () => {
        const raceId = await createAccountFixture(PREFIX, "race", plainRole.roleId);
        let pending: Promise<unknown> | undefined;
        await prisma.$transaction(async (tx) => {
            await tx.account.update({ where: { id: raceId }, data: { role_id: systemRole.roleId } });
            pending = assign({ actorId, targetAccountId: raceId, roleId: plainRole.roleId, via: "rbac" }).then(
                () => "resolved",
                (error: unknown) => error,
            );
            await Bun.sleep(300);
        });
        expect(await pending).toBeInstanceOf(ForbiddenError);
    });
});

describe("assertPermissionsDelegable", () => {
    test("allows keys the actor holds and an empty list", async () => {
        await expect(delegate(actorId, ["activity_log:read"])).resolves.toBeUndefined();
        await expect(delegate(actorId, [])).resolves.toBeUndefined();
    });

    test("403 with the key list when the actor lacks a key", async () => {
        await expect(delegate(actorId, ["activity_log:read", "master:user:read"])).rejects.toThrow(/master:user:read/);
    });

    test("a system actor (from the DB) may add any key", async () => {
        await expect(delegate(TEST_SUPERADMIN_ID, ["master:user:read", "user:create"])).resolves.toBeUndefined();
    });
});
