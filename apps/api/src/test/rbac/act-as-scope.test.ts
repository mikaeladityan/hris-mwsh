import { afterAll, beforeAll, describe, expect, spyOn, test } from "bun:test";
import pg from "pg";
import prisma from "../../config/prisma.js";
import {
    actAsTargetFilter,
    canStartActAs,
    eligibleTargetIds,
    isEligibleTarget,
    readActAsActor,
} from "../../lib/rbac/act-as-scope.js";
import { cleanupRbacFixtures } from "../fixtures/rbac.js";

// BR3, BR4, BR5 with the AC5-AC12 data set (docs/modules/act-as/README.md).
// Operasional > Gudang; Purchasing apart. Ranks: C-Level 1, Manager 2, Kepala Unit 3, Staff 4.
const P = `aas-${Date.now()}`;
const ids: Record<string, string> = {};
const email = (key: string) => `${P}-${key}@test.local`;

async function division(key: string, parentKey?: string) {
    ids[`div:${key}`] = (await prisma.division.create({
        data: { name: `${P} ${key}`, slug: `${P}-${key}`, parent_id: parentKey ? ids[`div:${parentKey}`]! : null },
        select: { id: true },
    })).id;
}
async function position(key: string, rank: number | null, isSystem = false) {
    ids[`pos:${key}`] = (await prisma.position.create({
        data: { name: `${P} ${key}`, slug: `${P}-${key}`, rank, is_system: isSystem },
        select: { id: true },
    })).id;
}
async function account(key: string, divisionKey: string, positionKey: string, status: "ACTIVE" | "SUSPENDED" = "ACTIVE") {
    const division_id = ids[`div:${divisionKey}`]!;
    const position_id = ids[`pos:${positionKey}`]!;
    const role = await prisma.role.upsert({
        where: { division_id_position_id: { division_id, position_id } },
        create: { slug: `${P}-${divisionKey}-${positionKey}`, division_id, position_id, permissions: [] },
        update: {},
        select: { id: true },
    });
    ids[`acc:${key}`] = (await prisma.account.create({
        data: { email: email(key), password: "x", status, role_id: role.id, user: { create: { first_name: key } } },
        select: { id: true },
    })).id;
}
const acc = (key: string) => ids[`acc:${key}`]!;
const grant = (key: string, ...divisionKeys: string[]) =>
    prisma.actAsGrantDivision.createMany({
        data: divisionKeys.map((d) => ({ account_id: acc(key), division_id: ids[`div:${d}`]!, granted_by: "dev@test.local" })),
    });

beforeAll(async () => {
    await division("ops");
    await division("gudang", "ops");
    await division("purch");
    await position("clevel", 1_000_001);
    await position("manager", 1_000_002);
    await position("head", 1_000_003);
    await position("staff", 1_000_004);
    await position("norank", null);
    await position("sys", null, true);
    await account("budi", "ops", "manager");
    await account("andi", "ops", "head");
    await account("sari", "gudang", "staff");
    await account("rina", "gudang", "manager");
    await account("tono", "purch", "staff");
    await account("dev", "ops", "sys");
    await account("dev2", "purch", "sys");
    await account("sari-off", "gudang", "staff", "SUSPENDED");
    await account("norank", "gudang", "norank");
    await account("clevel", "ops", "clevel");
    await grant("budi", "ops");
});
afterAll(async () => {
    await prisma.actAsGrantDivision.deleteMany({ where: { account: { email: { startsWith: P } } } });
    await cleanupRbacFixtures(P);
});

const eligible = async (actor: string, ...targets: string[]) =>
    [...(await eligibleTargetIds(acc(actor), targets.map(acc)))].sort();
const only = (...keys: string[]) => keys.map(acc).sort();

describe("grantee (BR3, BR4)", () => {
    test("covers the granted Division and its sub-Division with a larger rank (AC5, AC6)", async () => {
        expect(await eligible("budi", "sari", "andi")).toEqual(only("sari", "andi"));
    });

    test("refuses the same rank (AC7), an ungranted Division (AC8), and a higher rank", async () => {
        expect(await eligible("budi", "rina", "tono", "clevel")).toEqual([]);
    });

    test("refuses a suspended target (AC9)", async () => {
        expect(await eligible("budi", "sari-off")).toEqual([]);
    });

    test("refuses a target without a rank, a system target, and the grantee itself", async () => {
        expect(await eligible("budi", "norank", "dev", "budi")).toEqual([]);
    });

    test("an account without a grant has no target (AC10)", async () => {
        expect(await eligible("andi", "sari")).toEqual([]);
    });

    test("a grantee without a rank matches nothing", async () => {
        await grant("norank", "ops");
        expect(await eligible("norank", "sari", "tono")).toEqual([]);
    });

    test("a grant on the sub-Division does not cover the parent Division", async () => {
        await grant("rina", "gudang");
        expect(await eligible("rina", "sari", "andi")).toEqual(only("sari"));
    });
});

describe("system account (BR5)", () => {
    test("acts as any active non-system account without a grant (AC11)", async () => {
        expect(await eligible("dev", "tono", "sari", "clevel", "norank")).toEqual(only("tono", "sari", "clevel", "norank"));
    });

    test("never acts as a system account or a suspended account (AC12)", async () => {
        expect(await eligible("dev", "dev2", "dev", "sari-off")).toEqual([]);
    });
});

describe("actor read", () => {
    test("returns null for an unknown or suspended actor", async () => {
        expect(await readActAsActor("00000000-0000-4000-8000-000000000000")).toBeNull();
        await prisma.account.update({ where: { id: acc("andi") }, data: { status: "SUSPENDED" } });
        try {
            expect(await readActAsActor(acc("andi"))).toBeNull();
            expect(await eligible("andi", "sari")).toEqual([]);
        } finally {
            await prisma.account.update({ where: { id: acc("andi") }, data: { status: "ACTIVE" } });
        }
    });

    test("canStartActAs: grant with a Division, or system Position", async () => {
        expect(canStartActAs((await readActAsActor(acc("budi")))!)).toBe(true);
        expect(canStartActAs((await readActAsActor(acc("dev")))!)).toBe(true);
        expect(canStartActAs((await readActAsActor(acc("andi")))!)).toBe(false);
    });

    test("isEligibleTarget answers for one pair", async () => {
        expect(await isEligibleTarget(acc("budi"), acc("sari"))).toBe(true);
        expect(await isEligibleTarget(acc("budi"), acc("tono"))).toBe(false);
    });

    test("actAsTargetFilter is null when the actor can start nothing", async () => {
        expect(actAsTargetFilter((await readActAsActor(acc("andi")))!)).toBeNull();
        expect(actAsTargetFilter((await readActAsActor(acc("budi")))!)).not.toBeNull();
    });
});

describe("query shape (D09)", () => {
    // Count at the driver: every Prisma statement goes through pg's Client.query.
    function countQueries() {
        const spy = spyOn(pg.Client.prototype, "query");
        return { calls: () => spy.mock.calls.length, restore: () => spy.mockRestore() };
    }

    test("runs the same fixed set of queries for one account and for many", async () => {
        const one = countQueries();
        await eligibleTargetIds(acc("budi"), [acc("sari")]);
        const callsForOne = one.calls();
        one.restore();

        const many = countQueries();
        await eligibleTargetIds(acc("budi"), ["sari", "andi", "rina", "tono", "dev", "clevel", "norank"].map(acc));
        const callsForMany = many.calls();
        many.restore();

        expect(callsForOne).toBeGreaterThan(0);
        expect(callsForMany).toBe(callsForOne);
        // Three Prisma queries; the driver may run more than one statement for each.
        expect(callsForOne).toBeLessThanOrEqual(8);
    });
});
