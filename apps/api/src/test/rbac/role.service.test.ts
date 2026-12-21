import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, test } from "bun:test";
import prisma from "../../config/prisma.js";
import { ConflictError, ForbiddenError, NotFoundError, ValidationError } from "../../lib/errors.js";
import {
    createRole,
    deleteRole,
    getRole,
    listRoles,
    updateRolePermissions,
} from "../../modules/application/rbac/role/role.service.js";
import { cleanupRbacFixtures, createAccountFixture, createRoleFixture, type RoleFixture } from "../fixtures/rbac.js";
import { TEST_SUPERADMIN_ID } from "../setup.js";

const PREFIX = `rsvc-${Date.now()}`;
const MISSING = "11111111-1111-4111-8111-111111111111";

let actorRole: RoleFixture;
let actorId: string;
let divisionId: string;
let divisionSlug: string;
let positionId: string;
let positionSlug: string;

beforeAll(async () => {
    actorRole = await createRoleFixture(PREFIX, "actor", { permissions: ["system:role:manage", "activity_log:read"] });
    actorId = await createAccountFixture(PREFIX, "actor", actorRole.roleId);
    const division = await prisma.division.create({ data: { name: `${PREFIX} Gudang`, slug: `${PREFIX}-gudang` } });
    const position = await prisma.position.create({ data: { name: `${PREFIX} Kepala`, slug: `${PREFIX}-kepala`, rank: 20_000 } });
    divisionId = division.id;
    divisionSlug = division.slug;
    positionId = position.id;
    positionSlug = position.slug;
});

afterAll(() => cleanupRbacFixtures(PREFIX));

describe("createRole", () => {
    test("creates a Role with slug <division>-<position>, a display name and no keys", async () => {
        const role = await createRole({ division_id: divisionId, position_id: positionId });
        expect(role).toMatchObject({
            slug: `${divisionSlug}-${positionSlug}`,
            name: `${PREFIX} Gudang · ${PREFIX} Kepala`,
            permissions: [],
            account_count: 0,
            division: { id: divisionId },
            position: { id: positionId, is_system: false },
        });
    });

    test("409 for a duplicate Division × Position pair", async () => {
        await expect(createRole({ division_id: divisionId, position_id: positionId })).rejects.toThrow(ConflictError);
    });

    test("a create that waits behind a Division delete gets 404, not an FK error", async () => {
        const { DIVISION_TREE, takeLock } = await import("../../lib/rbac/locks.js");
        const doomed = await prisma.division.create({ data: { name: `${PREFIX} Doomed`, slug: `${PREFIX}-doomed` } });
        let pending: Promise<unknown> | undefined;
        await prisma.$transaction(async (tx) => {
            await takeLock(tx, DIVISION_TREE);
            await tx.division.delete({ where: { id: doomed.id } });
            pending = createRole({ division_id: doomed.id, position_id: positionId }).catch((err: unknown) => err);
            await Bun.sleep(300);
        });
        if (!pending) throw new Error("create not started");
        expect(await pending).toBeInstanceOf(NotFoundError);
        expect(await prisma.role.count({ where: { division_id: doomed.id } })).toBe(0);
    });

    test("the next Role with a taken slug gets -2", async () => {
        const division = await prisma.division.create({ data: { name: `${PREFIX} Slug Div`, slug: `${PREFIX}-slug` } });
        const position = await prisma.position.create({ data: { name: `${PREFIX} Slug Pos`, slug: `${PREFIX}-slugpos`, rank: 20_001 } });
        await prisma.role.create({
            data: { slug: `${division.slug}-${position.slug}`, division_id: divisionId, position_id: position.id, permissions: [] },
        });
        const role = await createRole({ division_id: division.id, position_id: position.id });
        expect(role.slug).toBe(`${division.slug}-${position.slug}-2`);
    });

    test("404 for a hidden or missing Division and a missing Position; 403 for a system Position", async () => {
        const hidden = await prisma.division.create({ data: { name: `${PREFIX} Hidden`, slug: `${PREFIX}-hidden`, deleted_at: new Date() } });
        await expect(createRole({ division_id: hidden.id, position_id: positionId })).rejects.toThrow(NotFoundError);
        await expect(createRole({ division_id: MISSING, position_id: positionId })).rejects.toThrow(NotFoundError);
        await expect(createRole({ division_id: divisionId, position_id: MISSING })).rejects.toThrow(NotFoundError);
        const system = await prisma.position.findUniqueOrThrow({ where: { slug: "superadmin" } });
        await expect(createRole({ division_id: divisionId, position_id: system.id })).rejects.toThrow(ForbiddenError);
    });
});

describe("listRoles and getRole", () => {
    test("filters by Division and counts Accounts without exposing them", async () => {
        const role = await createRoleFixture(PREFIX, "listed", { permissions: ["activity_log:read"] });
        await createAccountFixture(PREFIX, "listed", role.roleId);
        const result = await listRoles({ division_id: role.divisionId, page: 1, take: 20 });
        expect(result.items.map((r) => r.id)).toEqual([role.roleId]);
        const detail = await getRole(role.roleId);
        expect(detail.account_count).toBe(1);
        expect(JSON.stringify(detail)).not.toContain("@test.local");
        await expect(getRole(MISSING)).rejects.toThrow(NotFoundError);
    });

    test("search matches the Position name", async () => {
        const result = await listRoles({ search: `${PREFIX} Kepala`, page: 1, take: 20 });
        expect(result.items.some((r) => r.position.id === positionId)).toBe(true);
    });
});

describe("updateRolePermissions", () => {
    test("422 for an unknown key and for a system Role", async () => {
        const role = await createRoleFixture(PREFIX, "perm-invalid");
        await expect(updateRolePermissions(role.roleId, ["nope:nope:nope"], TEST_SUPERADMIN_ID)).rejects.toThrow(ValidationError);
        const system = await prisma.role.findUniqueOrThrow({ where: { slug: "superadmin" } });
        await expect(updateRolePermissions(system.id, ["activity_log:read"], TEST_SUPERADMIN_ID)).rejects.toThrow(ValidationError);
    });

    test("422 for the developer Role also when its Position is not system", async () => {
        const developer = await prisma.role.findUniqueOrThrow({ where: { slug: "developer" } });
        const plain = await createRoleFixture(PREFIX, "perm-dev");
        await prisma.role.update({ where: { id: developer.id }, data: { position_id: plain.positionId } });
        try {
            await expect(updateRolePermissions(developer.id, ["activity_log:read"], TEST_SUPERADMIN_ID)).rejects.toThrow(ValidationError);
            expect((await prisma.role.findUniqueOrThrow({ where: { id: developer.id } })).permissions).toEqual(developer.permissions);
        } finally {
            await prisma.role.update({
                where: { id: developer.id },
                data: { position_id: developer.position_id, permissions: developer.permissions },
            });
        }
    });

    test("a non-system actor may add held keys and remove any key, but not add a key it lacks", async () => {
        const role = await createRoleFixture(PREFIX, "perm-deleg", { permissions: ["master:user:read"] });
        expect((await updateRolePermissions(role.roleId, ["master:user:read", "activity_log:read"], actorId)).permissions).toEqual([
            "master:user:read",
            "activity_log:read",
        ]);
        expect((await updateRolePermissions(role.roleId, ["activity_log:read"], actorId)).permissions).toEqual(["activity_log:read"]);
        await expect(updateRolePermissions(role.roleId, ["activity_log:read", "master:user:read"], actorId)).rejects.toThrow(
            /master:user:read/,
        );
        expect((await prisma.role.findUniqueOrThrow({ where: { id: role.roleId } })).permissions).toEqual(["activity_log:read"]);
    });

    test("a system actor may add any key; duplicates are dropped", async () => {
        const role = await createRoleFixture(PREFIX, "perm-sys");
        const updated = await updateRolePermissions(role.roleId, ["user:create", "user:create"], TEST_SUPERADMIN_ID);
        expect(updated.permissions).toEqual(["user:create"]);
    });

    test("404 for a missing Role", async () => {
        await expect(updateRolePermissions(MISSING, [], TEST_SUPERADMIN_ID)).rejects.toThrow(NotFoundError);
    });
});

// BR6a (plan T11): a save that changes a satellite key or an access key stamps `roles.sso_revoked_at` in the same
// transaction, after RBAC_GRANT. The reconciler ends the open sessions of that Jabatan at or before the time (T12).
// A save of another key leaves the column null.
describe("deleteRole", () => {
    test("409 with Accounts, 403 for a system Role, 200 otherwise", async () => {
        const used = await createRoleFixture(PREFIX, "del-used");
        await createAccountFixture(PREFIX, "del-used", used.roleId);
        await expect(deleteRole(used.roleId)).rejects.toThrow(ConflictError);
        const system = await prisma.role.findUniqueOrThrow({ where: { slug: "developer" } });
        await expect(deleteRole(system.id)).rejects.toThrow(ForbiddenError);
        const free = await createRoleFixture(PREFIX, "del-free");
        await deleteRole(free.roleId);
        expect(await prisma.role.findUnique({ where: { id: free.roleId } })).toBeNull();
    });
});

// BR4 (server part) and plan N5: while FG Forecast is active, RM Issuance is off. The save keeps the stored
// `item:rm-issuance:*` keys and ignores submitted ones. While FG Forecast is inactive, the submitted set is saved.
