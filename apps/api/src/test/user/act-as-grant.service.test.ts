import { afterAll, beforeAll, beforeEach, describe, expect, test } from "bun:test";
import prisma from "../../config/prisma.js";
import { ResponseActAsGrantSchema } from "@hris/shared/user/act-as-grant.schema";
import { getGrant, grantLogLines, revokeGrant, setGrant } from "../../modules/application/user/act-as-grant/act-as-grant.service.js";
import { cleanupRbacFixtures, createAccountFixture, createRoleFixture } from "../fixtures/rbac.js";

// BR1, BR2, BR14 (service); AC3, AC4; ASSUMPTION A4; D13 (docs/modules/act-as/README.md).
const P = `aag-${Date.now()}`;
let DEV: { id: string; email: string };
const ids: Record<string, string> = {};
const MISSING = "00000000-0000-4000-8000-000000000000";

beforeAll(async () => {
    for (const key of ["d1", "d2", "d3"]) {
        ids[`div:${key}`] = (await prisma.division.create({ data: { name: `${P} ${key}`, slug: `${P}-${key}` }, select: { id: true } })).id;
    }
    ids["div:hidden"] = (await prisma.division.create({
        data: { name: `${P} hidden`, slug: `${P}-hidden`, deleted_at: new Date() }, select: { id: true },
    })).id;
    const staff = await createRoleFixture(P, "staff", { divisionId: ids["div:d1"]! });
    const system = await createRoleFixture(P, "sys", { isSystem: true, divisionId: ids["div:d1"]! });
    ids["acc:budi"] = await createAccountFixture(P, "budi", staff.roleId);
    ids["acc:sys"] = await createAccountFixture(P, "sys", system.roleId);
    // The caller: an active account on a system Position, read from the database (F3).
    DEV = { id: ids["acc:sys"]!, email: `${P}-sys@test.local` };
});
beforeEach(async () => {
    await prisma.actAsGrantDivision.deleteMany({ where: { account_id: ids["acc:budi"]! } });
    await prisma.loggingActivity.deleteMany({ where: { email: { startsWith: P } } });
});
afterAll(async () => {
    await prisma.actAsGrantDivision.deleteMany({ where: { account: { email: { startsWith: P } } } });
    await cleanupRbacFixtures(P);
    await prisma.division.deleteMany({ where: { slug: { startsWith: P } } });
});

const d = (...keys: string[]) => keys.map((key) => ids[`div:${key}`]!);
const rows = () => prisma.actAsGrantDivision.findMany({ where: { account_id: ids["acc:budi"]! }, select: { division_id: true, granted_by: true } });

describe("setGrant", () => {
    test("one grant covers several Divisions, saved by the system account (AC3)", async () => {
        const result = await setGrant(ids["acc:budi"]!, { division_ids: d("d1", "d2") }, DEV);

        expect(ResponseActAsGrantSchema.safeParse(result.grant).success).toBe(true);
        expect([...result.grant.division_ids].sort()).toEqual(d("d1", "d2").sort());
        expect(result.grant.granted_by).toBe(DEV.email);
        expect(result.before).toEqual([]);
        expect((await rows()).map((row) => row.granted_by)).toEqual([DEV.email, DEV.email]);
    });

    test("a second save replaces the set and reports the set before", async () => {
        await setGrant(ids["acc:budi"]!, { division_ids: d("d1", "d2") }, DEV);

        const result = await setGrant(ids["acc:budi"]!, { division_ids: d("d3") }, DEV);

        expect(result.before.sort()).toEqual([`${P} d1`, `${P} d2`]);
        expect((await rows()).map((row) => row.division_id)).toEqual(d("d3"));
    });

    test("refuses a system account with 409 ACT_AS_GRANTEE_SYSTEM (AC4)", async () => {
        await expect(setGrant(ids["acc:sys"]!, { division_ids: d("d1") }, DEV))
            .rejects.toMatchObject({ statusCode: 409, code: "ACT_AS_GRANTEE_SYSTEM" });
        expect(await prisma.actAsGrantDivision.count({ where: { account_id: ids["acc:sys"]! } })).toBe(0);
    });

    test("refuses a hidden Division with 409 DIVISION_HIDDEN, and keeps the grant unchanged (A4)", async () => {
        await setGrant(ids["acc:budi"]!, { division_ids: d("d1") }, DEV);

        await expect(setGrant(ids["acc:budi"]!, { division_ids: d("d1", "hidden") }, DEV))
            .rejects.toMatchObject({ statusCode: 409, code: "DIVISION_HIDDEN" });
        expect((await rows()).map((row) => row.division_id)).toEqual(d("d1"));
    });

    test("an existing grant keeps a Division that became hidden (A4)", async () => {
        await prisma.actAsGrantDivision.create({ data: { account_id: ids["acc:budi"]!, division_id: ids["div:hidden"]!, granted_by: "x" } });

        const result = await setGrant(ids["acc:budi"]!, { division_ids: d("hidden", "d2") }, DEV);

        expect([...result.grant.division_ids].sort()).toEqual(d("hidden", "d2").sort());
    });

    test("refuses an unknown Division with 422", async () => {
        await expect(setGrant(ids["acc:budi"]!, { division_ids: [ids["div:d1"]!, MISSING] }, DEV))
            .rejects.toMatchObject({ statusCode: 422, code: "VALIDATION_ERROR" });
        expect(await rows()).toHaveLength(0);
    });

    test("refuses an unknown account with 404", async () => {
        await expect(setGrant(MISSING, { division_ids: d("d1") }, DEV)).rejects.toMatchObject({ statusCode: 404 });
    });

    test("two parallel saves end with one complete set (D13)", async () => {
        const first = d("d1", "d2");
        const second = d("d2", "d3");

        await Promise.all([
            setGrant(ids["acc:budi"]!, { division_ids: first }, DEV),
            setGrant(ids["acc:budi"]!, { division_ids: second }, DEV),
        ]);

        const final = (await rows()).map((row) => row.division_id).sort();
        expect([first.slice().sort(), second.slice().sort()]).toContainEqual(final);
    });

    test("waits for a held lock on the grantee account row (D13)", async () => {
        let release!: () => void;
        const held = new Promise<void>((resolve) => { release = resolve; });
        const locked = prisma.$transaction(async (tx) => {
            await tx.$queryRaw`SELECT id FROM accounts WHERE id = ${ids["acc:budi"]!} FOR UPDATE`;
            await held;
        });
        await new Promise((resolve) => setTimeout(resolve, 100));

        let settled = false;
        const saving = setGrant(ids["acc:budi"]!, { division_ids: d("d1") }, DEV).then(() => { settled = true; });
        await new Promise((resolve) => setTimeout(resolve, 400));
        expect(settled).toBe(false);

        release();
        await locked;
        await saving;
        expect(settled).toBe(true);
    });
});

describe("the caller is re-read in the database (F3, S05, S14)", () => {
    const seed = () => prisma.actAsGrantDivision.create({ data: { account_id: ids["acc:budi"]!, division_id: ids["div:d1"]!, granted_by: "x" } });

    test("a caller that is not on a system Position gets 403 FORBIDDEN on set and revoke, and nothing changes", async () => {
        await seed();
        const notSystem = { id: ids["acc:budi"]!, email: `${P}-budi@test.local` };

        await expect(setGrant(ids["acc:budi"]!, { division_ids: d("d2") }, notSystem)).rejects.toMatchObject({ statusCode: 403, code: "FORBIDDEN" });
        await expect(revokeGrant(ids["acc:budi"]!, notSystem)).rejects.toMatchObject({ statusCode: 403, code: "FORBIDDEN" });
        expect((await rows()).map((row) => row.division_id)).toEqual(d("d1"));
    });

    test("a suspended system caller gets 403, and nothing changes", async () => {
        await seed();
        await prisma.account.update({ where: { id: DEV.id }, data: { status: "SUSPENDED" } });
        try {
            await expect(setGrant(ids["acc:budi"]!, { division_ids: d("d2") }, DEV)).rejects.toMatchObject({ statusCode: 403, code: "FORBIDDEN" });
            await expect(revokeGrant(ids["acc:budi"]!, DEV)).rejects.toMatchObject({ statusCode: 403, code: "FORBIDDEN" });
            expect((await rows()).map((row) => row.division_id)).toEqual(d("d1"));
        } finally {
            await prisma.account.update({ where: { id: DEV.id }, data: { status: "ACTIVE" } });
        }
    });

    test("getGrant also refuses a caller that is not on a system Position (F2)", async () => {
        await seed();

        await expect(getGrant(ids["acc:budi"]!, { id: ids["acc:budi"]!, email: "x@test.local" })).rejects.toMatchObject({ statusCode: 403, code: "FORBIDDEN" });
    });

    test("an unknown caller gets 403", async () => {
        await expect(setGrant(ids["acc:budi"]!, { division_ids: d("d1") }, { id: MISSING, email: "x@test.local" })).rejects.toMatchObject({ statusCode: 403 });
    });
});

describe("getGrant", () => {
    test("returns the Division ids and names", async () => {
        await setGrant(ids["acc:budi"]!, { division_ids: d("d1", "d2") }, DEV);

        const grant = await getGrant(ids["acc:budi"]!, DEV);

        expect(grant.account_id).toBe(ids["acc:budi"]!);
        expect(grant.divisions.map((division) => division.name).sort()).toEqual([`${P} d1`, `${P} d2`]);
    });

    test("404 for an account without a grant, and for an unknown account", async () => {
        await expect(getGrant(ids["acc:budi"]!, DEV)).rejects.toMatchObject({ statusCode: 404 });
        await expect(getGrant(MISSING, DEV)).rejects.toMatchObject({ statusCode: 404 });
    });
});

describe("revokeGrant", () => {
    test("removes every row and reports the revoked set", async () => {
        await setGrant(ids["acc:budi"]!, { division_ids: d("d1", "d2") }, DEV);

        const result = await revokeGrant(ids["acc:budi"]!, DEV);

        expect(result.before.sort()).toEqual([`${P} d1`, `${P} d2`]);
        expect(await rows()).toHaveLength(0);
    });

    test("404 when no grant exists, also on a repeat", async () => {
        await expect(revokeGrant(ids["acc:budi"]!, DEV)).rejects.toMatchObject({ statusCode: 404 });
        await setGrant(ids["acc:budi"]!, { division_ids: d("d1") }, DEV);
        await revokeGrant(ids["acc:budi"]!, DEV);
        await expect(revokeGrant(ids["acc:budi"]!, DEV)).rejects.toMatchObject({ statusCode: 404 });
    });
});

// CODE be r1 b4-F1 (S02, S14): the 255-character limit of the log must never cut a name list.
describe("grantLogLines", () => {
    const heading = "Act-as grant diatur:";
    const longEmail = `${"e".repeat(89)}@test.local`; // 100 characters

    test("sizes each line by its full rendered length: every line at most 255, every name once", () => {
        expect(longEmail).toHaveLength(100);
        const names = Array.from({ length: 14 }, (_, index) => `Divisi-${String(index).padStart(2, "0")}-${"n".repeat(70 + (index % 3) * 10)}`);

        const lines = grantLogLines(heading, longEmail, "sesudah", names);

        expect(lines.length).toBeGreaterThan(1);
        for (const line of lines) expect(line.length).toBeLessThanOrEqual(255);
        for (const name of names) expect(lines.join("\n").split(name)).toHaveLength(2); // present exactly once
        for (const [index, line] of lines.entries()) expect(line).toContain(`(${index + 1}/${lines.length})`);
    });

    test("a name longer than a line is split over lines and stays whole in the join", () => {
        const name = "x".repeat(400);

        const lines = grantLogLines(heading, longEmail, "sebelum", [name]);

        for (const line of lines) expect(line.length).toBeLessThanOrEqual(255);
        expect(lines.map((line) => line.slice(line.indexOf("): ") + 3)).join("")).toBe(name);
    });

    test("a short set is one line without a part marker; an empty set is a dash", () => {
        expect(grantLogLines(heading, "a@test.local", "sesudah", ["Ops", "Gudang"])).toEqual([`${heading} a@test.local sesudah: Ops, Gudang`]);
        expect(grantLogLines(heading, "a@test.local", "sebelum", [])).toEqual([`${heading} a@test.local sebelum: -`]);
    });

    test("control characters in a name become spaces", () => {
        expect(grantLogLines(heading, "a@test.local", "sesudah", ["Ops\nX"])[0]).toBe(`${heading} a@test.local sesudah: Ops X`);
    });
});
