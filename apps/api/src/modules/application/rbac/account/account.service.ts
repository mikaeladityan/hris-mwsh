import prisma from "../../../../config/prisma.js";
import { lockAccountSessions, stampAccountRevocation } from "../../../../lib/account-session-lock.js";
import { NotFoundError } from "../../../../lib/errors.js";
import { isPrismaNotFoundError } from "../../../../lib/prisma-errors.js";
import { RBAC_GRANT, takeLock } from "../../../../lib/rbac/locks.js";
import { assertRoleAssignable } from "../../../../lib/rbac/role-assignment.js";
import { roleDisplayName } from "../../../../lib/rbac/role-name.js";
import { GetPagination } from "../../../../lib/utils/pagination.js";
import type { Prisma } from "@prisma/client";
import type { PaginatedResponse } from "../../../../types/index.js";
import type { QueryRbacAccountDTO, ResponseRbacAccountDTO } from "./account.schema.js";

// Only the fields of ResponseRbacAccountSchema: no password, token or status (spec §8).
const ACCOUNT_SELECT = {
    id: true,
    email: true,
    user: { select: { first_name: true, last_name: true } },
    role: {
        select: {
            id: true,
            slug: true,
            division: { select: { name: true } },
            position: { select: { name: true, is_system: true } },
        },
    },
} satisfies Prisma.AccountSelect;

type AccountRow = Prisma.AccountGetPayload<{ select: typeof ACCOUNT_SELECT }>;

function toAccountDTO(row: AccountRow): ResponseRbacAccountDTO {
    return {
        id: row.id,
        email: row.email,
        first_name: row.user?.first_name ?? "",
        last_name: row.user?.last_name ?? null,
        role: {
            id: row.role.id,
            slug: row.role.slug,
            name: roleDisplayName(row.role.division, row.role.position),
            is_system: row.role.position.is_system,
        },
    };
}

export async function listAccounts(
    query: QueryRbacAccountDTO,
): Promise<PaginatedResponse<ResponseRbacAccountDTO, QueryRbacAccountDTO>> {
    const { skip, take } = GetPagination(query.page, query.take);
    const where: Prisma.AccountWhereInput = {
        ...(query.role_id && { role_id: query.role_id }),
        ...(query.search && {
            OR: [
                { email: { contains: query.search, mode: "insensitive" } },
                { user: { is: { first_name: { contains: query.search, mode: "insensitive" } } } },
                { user: { is: { last_name: { contains: query.search, mode: "insensitive" } } } },
            ],
        }),
    };
    const [rows, total] = await Promise.all([
        prisma.account.findMany({ where, select: ACCOUNT_SELECT, orderBy: { email: "asc" }, skip, take }),
        prisma.account.count({ where }),
    ]);
    return { items: rows.map(toAccountDTO), total, page: query.page, take, query };
}

export async function assignRole(accountId: string, roleId: string, actorId: string): Promise<ResponseRbacAccountDTO> {
    try {
        const result = await prisma.$transaction(async (tx) => {
            await lockAccountSessions(tx, accountId);
            await takeLock(tx, RBAC_GRANT);
            await assertRoleAssignable(tx, { actorId, targetAccountId: accountId, roleId, via: "rbac" });
            const row = await tx.account.update({ where: { id: accountId }, data: { role_id: roleId }, select: ACCOUNT_SELECT });
            await tx.refreshToken.updateMany({
                where: { account_id: accountId, revoked_at: null },
                data: { revoked_at: new Date() },
            });
            // BR3: the revocation time is written in this transaction, under the lock (L168).
            await stampAccountRevocation(tx, accountId);
            return { dto: toAccountDTO(row) };
        });
        return result.dto;
    } catch (err) {
        if (isPrismaNotFoundError(err)) throw new NotFoundError("Account tidak ditemukan");
        throw err;
    }
}
