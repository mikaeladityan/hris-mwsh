import { describe, expect, test } from "bun:test";
import prisma from "../../config/prisma.js";
import { seedRbac } from "../../../prisma/seed-data/rbac.js";

class Rollback extends Error {}

async function snapshot() {
    const [divisions, positions, roles] = await Promise.all([
        prisma.division.findMany({ orderBy: { id: "asc" } }),
        prisma.position.findMany({ orderBy: { id: "asc" } }),
        prisma.role.findMany({ orderBy: { id: "asc" } }),
    ]);
    return { divisions, positions, roles };
}

describe("seedRbac", () => {
    test("a second run creates nothing and changes nothing", async () => {
        await seedRbac(prisma);
        const before = await snapshot();
        expect(await seedRbac(prisma)).toEqual({ divisions: 0, positions: 0, roles: 0 });
        expect(await snapshot()).toEqual(before);
    });

    test("holds the generic base: System Division, system Positions without rank, system Roles without keys", async () => {
        const system = await prisma.division.findUniqueOrThrow({ where: { slug: "system" } });
        const systemPositions = await prisma.position.findMany({
            where: { slug: { in: ["superadmin", "developer"] } },
            select: { slug: true, is_system: true, rank: true },
            orderBy: { slug: "asc" },
        });
        expect(systemPositions).toEqual([
            { slug: "developer", is_system: true, rank: null },
            { slug: "superadmin", is_system: true, rank: null },
        ]);
        const systemRoles = await prisma.role.findMany({ where: { slug: { in: ["superadmin", "developer"] } } });
        expect(systemRoles).toHaveLength(2);
        for (const role of systemRoles) {
            expect(role.division_id).toBe(system.id);
            expect(role.permissions).toEqual([]);
        }
        const levels = await prisma.position.findMany({
            where: { slug: { in: ["c-level", "manager", "kepala-unit", "staff"] } },
            select: { slug: true, is_system: true, is_cross_division: true, rank: true },
        });
        expect(levels).toHaveLength(4);
        for (const level of levels) {
            expect(level.is_system).toBe(false);
            expect(level.rank).not.toBeNull();
            expect(level.is_cross_division).toBe(level.slug === "c-level");
        }
    });

    test("skips a Position whose name exists under another slug and ranks a new Position after the largest rank", async () => {
        await expect(
            prisma.$transaction(async (tx) => {
                await tx.role.deleteMany({ where: { position: { slug: { in: ["manager", "kepala-unit"] } } } });
                await tx.position.deleteMany({ where: { slug: { in: ["manager", "kepala-unit"] } } });
                await tx.position.create({ data: { name: "KEPALA UNIT", slug: "head-of-unit", rank: 900 } });

                const result = await seedRbac(tx);

                expect(result).toEqual({ divisions: 0, positions: 1, roles: 0 });
                expect(await tx.position.findUnique({ where: { slug: "kepala-unit" } })).toBeNull();
                const manager = await tx.position.findUniqueOrThrow({ where: { slug: "manager" } });
                const others = await tx.position.aggregate({
                    _max: { rank: true },
                    where: { is_system: false, NOT: { slug: "manager" } },
                });
                expect(manager.rank).toBe((others._max.rank ?? 0) + 1);
                throw new Rollback();
            }),
        ).rejects.toBeInstanceOf(Rollback);
    });

    test("refuses a Division named System under another slug", async () => {
        await expect(
            prisma.$transaction(async (tx) => {
                await tx.division.update({ where: { slug: "system" }, data: { slug: "system-old" } });
                await seedRbac(tx);
                throw new Rollback();
            }),
        ).rejects.toThrow('RBAC seed conflict: Division "System" exists with slug "system-old"');
        expect(await prisma.division.findUnique({ where: { slug: "system" } })).not.toBeNull();
    });

    test("refuses a non-system Position found by slug for a system Role", async () => {
        await expect(
            prisma.$transaction(async (tx) => {
                await tx.position.update({ where: { slug: "superadmin" }, data: { is_system: false } });
                await seedRbac(tx);
                throw new Rollback();
            }),
        ).rejects.toThrow('RBAC seed conflict: Position "Super Admin" matches "superadmin", which is not a system Position');
        const superadmin = await prisma.position.findUniqueOrThrow({ where: { slug: "superadmin" } });
        expect(superadmin.is_system).toBe(true);
    });

    test("refuses a non-system Position found by name for a system Role", async () => {
        await expect(
            prisma.$transaction(async (tx) => {
                await tx.position.update({
                    where: { slug: "developer" },
                    data: { slug: "developer-old", name: "DEVELOPER", is_system: false },
                });
                await seedRbac(tx);
                throw new Rollback();
            }),
        ).rejects.toThrow('RBAC seed conflict: Position "Developer" matches "developer-old", which is not a system Position');
    });
});
