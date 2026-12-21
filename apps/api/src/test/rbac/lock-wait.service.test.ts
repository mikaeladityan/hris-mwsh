import { afterAll, beforeAll, describe, expect, test } from "bun:test";
import prisma from "../../config/prisma.js";
import { DIVISION_TREE, POSITION_ORDER, RBAC_GRANT, type RbacLockKey, takeLock } from "../../lib/rbac/locks.js";
import { changeVisibilitiesDivision } from "../../modules/application/rbac/division/division.service.js";
import { createRole, updateRolePermissions } from "../../modules/application/rbac/role/role.service.js";
import { cleanupRbacFixtures, createRoleFixture } from "../fixtures/rbac.js";
import { TEST_SUPERADMIN_ID } from "../setup.js";

// Code review r3 F1: the real writer must wait for a lock that another transaction holds.
// Each test fails when the service stops taking that lock.
const PREFIX = `lwsvc-${Date.now()}`;
const WAIT_MS = 300;

let divisionId: string;
let positionAId: string;
let positionBId: string;

beforeAll(async () => {
    divisionId = (await prisma.division.create({ data: { name: `${PREFIX} Gudang`, slug: `${PREFIX}-gudang` } })).id;
    positionAId = (await prisma.position.create({ data: { name: `${PREFIX} Kepala`, slug: `${PREFIX}-kepala`, rank: 30_001 } })).id;
    positionBId = (await prisma.position.create({ data: { name: `${PREFIX} Staf`, slug: `${PREFIX}-staf`, rank: 30_002 } })).id;
});

afterAll(() => cleanupRbacFixtures(PREFIX));

/**
 * Hold `key` in a test transaction, start the service call, and wait WAIT_MS.
 * Returns whether the call was still pending at that time, and its result after the test transaction commits.
 */
async function runBehindLock<T>(key: RbacLockKey, call: () => Promise<T>): Promise<{ pendingWhileHeld: boolean; result: T }> {
    let settled = false;
    let started: Promise<T> | undefined;
    let pendingWhileHeld = false;
    await prisma.$transaction(async (tx) => {
        await takeLock(tx, key);
        started = call().finally(() => {
            settled = true;
        });
        // Attach a handler now so an early rejection is not reported as unhandled; the test awaits `started` below.
        started.catch(() => undefined);
        await Bun.sleep(WAIT_MS);
        pendingWhileHeld = !settled;
    });
    if (!started) throw new Error("service call not started");
    const result = await started;
    expect(settled).toBe(true);
    return { pendingWhileHeld, result };
}

const visibleDivision = async (key: string) =>
    prisma.division.create({ data: { name: `${PREFIX} ${key}`, slug: `${PREFIX}-${key}` }, select: { id: true } });

describe("lock wait — the real service waits for the held lock", () => {
    test("updateRolePermissions waits on RBAC_GRANT", async () => {
        const role = await createRoleFixture(PREFIX, "grant", { permissions: ["activity_log:read"] });
        const { pendingWhileHeld, result } = await runBehindLock(RBAC_GRANT, () =>
            updateRolePermissions(role.roleId, ["activity_log:read", "master:user:read"], TEST_SUPERADMIN_ID),
        );
        expect(pendingWhileHeld).toBe(true);
        expect(result.permissions.sort()).toEqual(["activity_log:read", "master:user:read"]);
    });

    test("changeVisibilitiesDivision hide waits on RBAC_GRANT", async () => {
        const division = await visibleDivision("hide-grant");
        const { pendingWhileHeld, result } = await runBehindLock(RBAC_GRANT, () => changeVisibilitiesDivision(division.id, "hide"));
        expect(pendingWhileHeld).toBe(true);
        expect(result.deleted_at).not.toBeNull();
    });

    test("changeVisibilitiesDivision hide waits on DIVISION_TREE", async () => {
        const division = await visibleDivision("hide-tree");
        const { pendingWhileHeld, result } = await runBehindLock(DIVISION_TREE, () => changeVisibilitiesDivision(division.id, "hide"));
        expect(pendingWhileHeld).toBe(true);
        expect(result.deleted_at).not.toBeNull();
    });

    test("createRole waits on DIVISION_TREE", async () => {
        const { pendingWhileHeld, result } = await runBehindLock(DIVISION_TREE, () =>
            createRole({ division_id: divisionId, position_id: positionAId }),
        );
        expect(pendingWhileHeld).toBe(true);
        expect(result.slug).toBe(`${PREFIX}-gudang-${PREFIX}-kepala`);
    });

    test("createRole waits on POSITION_ORDER", async () => {
        const { pendingWhileHeld, result } = await runBehindLock(POSITION_ORDER, () =>
            createRole({ division_id: divisionId, position_id: positionBId }),
        );
        expect(pendingWhileHeld).toBe(true);
        expect(result.slug).toBe(`${PREFIX}-gudang-${PREFIX}-staf`);
    });
});
