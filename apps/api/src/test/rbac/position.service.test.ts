import { afterAll, describe, expect, test } from "bun:test";
import prisma from "../../config/prisma.js";
import { ConflictError, ForbiddenError, NotFoundError } from "../../lib/errors.js";
import {
    createPosition,
    deletePosition,
    listPositions,
    reorderPositions,
    updatePosition,
} from "../../modules/application/rbac/position/position.service.js";
import { cleanupRbacFixtures, createRoleFixture } from "../fixtures/rbac.js";

const PREFIX = `psvc-${Date.now()}`;
const n = (label: string) => `${PREFIX} ${label}`;
const MISSING = "11111111-1111-4111-8111-111111111111";

afterAll(() => cleanupRbacFixtures(PREFIX));

const maxRank = async () =>
    (await prisma.position.aggregate({ _max: { rank: true }, where: { is_system: false } }))._max.rank ?? 0;

describe("createPosition", () => {
    test("puts a new Position last, with a slug from the name", async () => {
        const before = await maxRank();
        const pos = await createPosition({ name: n("Supervisor"), is_cross_division: true });
        expect(pos).toMatchObject({ slug: `${PREFIX}-supervisor`, rank: before + 1, is_cross_division: true, is_system: false, role_count: 0 });
    });

    test("409 for a duplicate name (case-insensitive)", async () => {
        await createPosition({ name: n("Lead") });
        await expect(createPosition({ name: `${PREFIX} LEAD` })).rejects.toThrow(ConflictError);
    });

    test("another name with the same slug gets a -2 suffix", async () => {
        const first = await createPosition({ name: n("Chief") });
        const second = await createPosition({ name: n("Chief!") });
        expect(first.slug).toBe(`${PREFIX}-chief`);
        expect(second.slug).toBe(`${PREFIX}-chief-2`);
    });

    test("a name whose slug ends with a dash gets a -2 suffix, not 409", async () => {
        const first = await createPosition({ name: n("Admin") });
        const second = await createPosition({ name: n("Admin +") });
        expect(first.slug).toBe(`${PREFIX}-admin`);
        expect(second.slug).toBe(`${PREFIX}-admin-2`);
    });

    test("two parallel creates on an empty non-system set get ranks 1 and 2", async () => {
        const levels = await prisma.position.findMany({ where: { is_system: false }, select: { id: true, rank: true } });
        await prisma.position.updateMany({ where: { id: { in: levels.map((l) => l.id) } }, data: { is_system: true, rank: null } });
        try {
            const results = await Promise.all([createPosition({ name: n("Race A") }), createPosition({ name: n("Race B") })]);
            expect(results.map((p) => p.rank).sort()).toEqual([1, 2]);
        } finally {
            await prisma.position.deleteMany({ where: { slug: { in: [`${PREFIX}-race-a`, `${PREFIX}-race-b`] } } });
            for (const level of levels) {
                await prisma.position.update({ where: { id: level.id }, data: { is_system: false, rank: level.rank } });
            }
        }
    });
});

describe("listPositions", () => {
    test("orders by rank and hides system Positions unless asked", async () => {
        const visible = await listPositions({});
        expect(visible.every((p) => !p.is_system)).toBe(true);
        const ranks = visible.map((p) => p.rank ?? 0);
        expect(ranks).toEqual([...ranks].sort((a, b) => a - b));
        const all = await listPositions({ include_system: true });
        expect(all.some((p) => p.slug === "superadmin" && p.rank === null)).toBe(true);
    });

    test("counts Roles per Position", async () => {
        const role = await createRoleFixture(PREFIX, "counted");
        const list = await listPositions({ search: `${PREFIX} counted` });
        expect(list.find((p) => p.id === role.positionId)?.role_count).toBe(1);
    });
});

describe("updatePosition", () => {
    test("changes name and is_cross_division, keeps the slug", async () => {
        const pos = await createPosition({ name: n("Rename Me") });
        const updated = await updatePosition(pos.id, { name: n("Renamed"), is_cross_division: true });
        expect(updated).toMatchObject({ name: n("Renamed"), slug: pos.slug, is_cross_division: true, rank: pos.rank });
    });

    test("403 for a system Position, 409 for a name clash, 404 for a missing id", async () => {
        const system = await prisma.position.findUniqueOrThrow({ where: { slug: "superadmin" } });
        await expect(updatePosition(system.id, { name: n("Hack") })).rejects.toThrow(ForbiddenError);
        const a = await createPosition({ name: n("Clash A") });
        await createPosition({ name: n("Clash B") });
        await expect(updatePosition(a.id, { name: n("Clash B") })).rejects.toThrow(ConflictError);
        await expect(updatePosition(MISSING, { name: n("Ghost") })).rejects.toThrow(NotFoundError);
    });
});

describe("reorderPositions", () => {
    test("writes ranks 1..n in the given order", async () => {
        const current = await listPositions({});
        const reversed = [...current].reverse().map((p) => p.id);
        try {
            const result = await reorderPositions(reversed);
            expect(result.map((p) => p.id)).toEqual(reversed);
            expect(result.map((p) => p.rank)).toEqual(reversed.map((_, i) => i + 1));
        } finally {
            await reorderPositions(current.map((p) => p.id));
        }
    });

    test("409 POSITION_ORDER_STALE when the id set differs", async () => {
        const current = (await listPositions({})).map((p) => p.id);
        await expect(reorderPositions(current.slice(1))).rejects.toMatchObject({ statusCode: 409, code: "POSITION_ORDER_STALE" });
        await expect(reorderPositions([...current.slice(1), MISSING])).rejects.toMatchObject({ code: "POSITION_ORDER_STALE" });
    });
});

describe("deletePosition", () => {
    test("409 when a Role uses it; 403 for a system Position", async () => {
        const role = await createRoleFixture(PREFIX, "used");
        await expect(deletePosition(role.positionId)).rejects.toThrow(ConflictError);
        const system = await prisma.position.findUniqueOrThrow({ where: { slug: "developer" } });
        await expect(deletePosition(system.id)).rejects.toThrow(ForbiddenError);
    });

    test("deletes an unused Position and re-ranks the rest 1..n", async () => {
        const pos = await createPosition({ name: n("Delete Me") });
        await deletePosition(pos.id);
        expect(await prisma.position.findUnique({ where: { id: pos.id } })).toBeNull();
        const ranks = (await listPositions({})).map((p) => p.rank);
        expect(ranks).toEqual(ranks.map((_, i) => i + 1));
    });
});
