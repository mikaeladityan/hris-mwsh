import prisma from "../../config/prisma.js";

export type RoleFixture = { divisionId: string; positionId: string; roleId: string };

export type RoleFixtureOptions = {
    permissions?: string[];
    isSystem?: boolean;
    divisionId?: string;
    hiddenDivision?: boolean;
};

let rankSequence = 0;

/** Create a Role with its own Position (and its own Division unless `divisionId` is given). */
export async function createRoleFixture(prefix: string, key: string, options: RoleFixtureOptions = {}): Promise<RoleFixture> {
    const divisionId = options.divisionId ?? (
        await prisma.division.create({
            data: {
                name: `${prefix} ${key} Divisi`,
                slug: `${prefix}-${key}-div`,
                deleted_at: options.hiddenDivision ? new Date() : null,
            },
            select: { id: true },
        })
    ).id;
    rankSequence += 1;
    const isSystem = options.isSystem ?? false;
    const position = await prisma.position.create({
        data: {
            name: `${prefix} ${key} Posisi`,
            slug: `${prefix}-${key}-pos`,
            is_system: isSystem,
            rank: isSystem ? null : 10_000 + rankSequence,
        },
        select: { id: true },
    });
    const role = await prisma.role.create({
        data: { slug: `${prefix}-${key}`, division_id: divisionId, position_id: position.id, permissions: options.permissions ?? [] },
        select: { id: true },
    });
    return { divisionId, positionId: position.id, roleId: role.id };
}

/** Create an ACTIVE Account with a profile. Email: `<prefix>-<key>@test.local`. */
export async function createAccountFixture(prefix: string, key: string, roleId: string): Promise<string> {
    const account = await prisma.account.create({
        data: {
            email: `${prefix}-${key}@test.local`,
            password: "dummy-not-used-in-token-tests",
            status: "ACTIVE",
            role_id: roleId,
            user: { create: { first_name: key, last_name: null } },
        },
        select: { id: true },
    });
    return account.id;
}

/** Remove every row a test file created under `prefix`, children first. */
export async function cleanupRbacFixtures(prefix: string): Promise<void> {
    await prisma.loggingActivity.deleteMany({ where: { email: { startsWith: prefix } } });
    await prisma.refreshToken.deleteMany({ where: { account: { email: { startsWith: prefix } } } });
    await prisma.account.deleteMany({ where: { email: { startsWith: prefix } } });
    await prisma.role.deleteMany({
        where: {
            OR: [
                { slug: { startsWith: prefix } },
                { division: { slug: { startsWith: prefix } } },
                { position: { slug: { startsWith: prefix } } },
            ],
        },
    });
    await prisma.position.deleteMany({ where: { slug: { startsWith: prefix } } });
    await prisma.division.updateMany({ where: { slug: { startsWith: prefix } }, data: { parent_id: null } });
    await prisma.division.deleteMany({ where: { slug: { startsWith: prefix } } });
}
