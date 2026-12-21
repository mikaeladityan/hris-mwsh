import prisma from "../../../config/prisma.js";

// Example data of docs/modules/act-as/README.md → Acceptance criteria. Divisions: Operasional
// (ops) with sub-Division Gudang, and Purchasing. Ranks: Manager 2, Kepala Unit 3, Staff 4.
export type ActAsFixture = { ids: Record<string, string>; email: (key: string) => string; acc: (key: string) => string; cleanup: () => Promise<void> };

export async function createActAsFixture(prefix: string): Promise<ActAsFixture> {
    const ids: Record<string, string> = {};
    const email = (key: string) => `${prefix}-${key}@test.local`;
    const division = async (key: string, parent?: string) => {
        ids[`div:${key}`] = (await prisma.division.create({
            data: { name: `${prefix} ${key}`, slug: `${prefix}-${key}`, parent_id: parent ? ids[`div:${parent}`]! : null }, select: { id: true },
        })).id;
    };
    const position = async (key: string, rank: number | null, isSystem = false) => {
        ids[`pos:${key}`] = (await prisma.position.create({
            data: { name: `${prefix} ${key}`, slug: `${prefix}-${key}`, rank, is_system: isSystem }, select: { id: true },
        })).id;
    };
    const account = async (key: string, divisionKey: string, positionKey: string, firstName: string, status: "ACTIVE" | "SUSPENDED" = "ACTIVE") => {
        const division_id = ids[`div:${divisionKey}`]!;
        const position_id = ids[`pos:${positionKey}`]!;
        const role = await prisma.role.upsert({
            where: { division_id_position_id: { division_id, position_id } },
            create: { slug: `${prefix}-${divisionKey}-${positionKey}`, division_id, position_id, permissions: ["user:read"] },
            update: {},
            select: { id: true },
        });
        ids[`acc:${key}`] = (await prisma.account.create({
            data: { email: email(key), password: "x", status, role_id: role.id, user: { create: { first_name: firstName, last_name: "Test" } } },
            select: { id: true },
        })).id;
    };

    await division("ops");
    await division("gudang", "ops");
    await division("purch");
    await position("manager", 1_000_002);
    await position("head", 1_000_003);
    await position("staff", 1_000_004);
    await position("sys", null, true);
    await account("budi", "ops", "manager", "Budi");
    await account("andi", "ops", "head", "Andi");
    await account("sari", "gudang", "staff", "Sari");
    await account("rina", "gudang", "manager", "Rina");
    await account("tono", "purch", "staff", "Tono");
    await account("off", "gudang", "staff", "Off", "SUSPENDED");
    await account("dev", "ops", "sys", "Dev");
    await account("dev2", "purch", "sys", "Dev2");
    // Grant G1: Budi → Operasional.
    await prisma.actAsGrantDivision.create({ data: { account_id: ids["acc:budi"]!, division_id: ids["div:ops"]!, granted_by: "dev@test.local" } });

    return {
        ids,
        email,
        acc: (key) => ids[`acc:${key}`]!,
        cleanup: async () => {
            await prisma.actAsGrantDivision.deleteMany({ where: { account: { email: { startsWith: prefix } } } });
            const { cleanupRbacFixtures } = await import("../../fixtures/rbac.js");
            await cleanupRbacFixtures(prefix);
        },
    };
}
