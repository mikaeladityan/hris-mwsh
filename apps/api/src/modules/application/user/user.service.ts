import prisma from "../../../config/prisma.js";
import { lockAccountSessions, stampAccountRevocation } from "../../../lib/account-session-lock.js";
import {
    NotFoundError,
    ForbiddenError,
    ConflictError,
} from "../../../lib/errors.js";
import {
    isPrismaUniqueError,
    isPrismaNotFoundError,
    isPrismaForeignKeyError,
} from "../../../lib/prisma-errors.js";
import { hashPassword } from "../../../lib/password.js";
import { eligibleAmong, readActAsActor } from "../../../lib/rbac/act-as-scope.js";
import { RBAC_GRANT, takeLock } from "../../../lib/rbac/locks.js";
import { assertRoleAssignable, isProtectedRole } from "../../../lib/rbac/role-assignment.js";
import { roleDisplayName } from "../../../lib/rbac/role-name.js";
import { GetPagination } from "../../../lib/utils/pagination.js";
import type { PaginatedResponse } from "../../../types/index.js";
import type { Prisma } from "@prisma/client";
import type {
    QueryUserDTO,
    RequestUserDTO,
    ResponseUserDTO,
    ResponseUserListItemDTO,
} from "./user.schema.js";
import type { ResponseRoleOptionDTO } from "@hris/shared/rbac/role/role-options.schema";

// ── constants ─────────────────────────────────────────────────────────────────

const ROLE_SELECT = {
    id: true,
    slug: true,
    division: { select: { name: true } },
    position: { select: { name: true, is_system: true } },
} satisfies Prisma.RoleSelect;
const PROFILE_SELECT = {
    first_name: true,
    last_name: true,
    photo: true,
    phone: true,
    whatsapp: true,
} satisfies Prisma.UserSelect;
const ACCOUNT_INCLUDE = {
    role: { select: ROLE_SELECT },
    user: { select: PROFILE_SELECT },
} satisfies Prisma.AccountInclude;

type RoleSummaryRow = Prisma.RoleGetPayload<{ select: typeof ROLE_SELECT }>;
type AccountWithRole = Prisma.AccountGetPayload<{ include: typeof ACCOUNT_INCLUDE }>;

// ── mappers ───────────────────────────────────────────────────────────────────

function toRoleSummary(role: RoleSummaryRow): ResponseRoleOptionDTO {
    return {
        id: role.id,
        slug: role.slug,
        name: roleDisplayName(role.division, role.position),
        is_system: role.position.is_system,
    };
}

function toUserDTO(account: AccountWithRole): ResponseUserDTO {
    return {
        id: account.id,
        email: account.email,
        status: account.status,
        is_restricted: isProtectedRole(account.role),
        role: toRoleSummary(account.role),
        profile: {
            first_name: account.user?.first_name ?? "",
            last_name: account.user?.last_name ?? null,
            photo: account.user?.photo ?? null,
            phone: account.user?.phone ?? null,
            whatsapp: account.user?.whatsapp ?? null,
        },
        created_at: account.created_at,
        updated_at: account.updated_at,
    };
}

// ── exports ───────────────────────────────────────────────────────────────────

export async function list(
    query: QueryUserDTO,
    actorId: string,
): Promise<PaginatedResponse<ResponseUserListItemDTO, QueryUserDTO>> {
    const page = Number(query.page ?? 1);
    const { skip, take } = GetPagination(page, Number(query.take ?? 20));
    const { search, role_id, status } = query;
    const where: Prisma.AccountWhereInput = {
        id: { not: actorId },
        role: { slug: { not: "developer" } },
        ...(status && { status }),
        ...(role_id && { role_id }),
        ...(search && {
            OR: [
                { user: { first_name: { contains: search, mode: "insensitive" } } },
                { user: { last_name: { contains: search, mode: "insensitive" } } },
                { email: { contains: search, mode: "insensitive" } },
            ],
        }),
    };

    const [items, total] = await Promise.all([
        prisma.account.findMany({ where, orderBy: [{ created_at: "desc" }, { email: "asc" }], skip, take, include: ACCOUNT_INCLUDE }),
        prisma.account.count({ where }),
    ]);

    // BR13, BR14: both flags for the page come from one batch, never a query per row (D09).
    const actor = await readActAsActor(actorId);
    const pageIds = items.map((account) => account.id);
    const [eligible, granted] = await Promise.all([
        eligibleAmong(actor, pageIds),
        actor?.isSystem && pageIds.length > 0
            ? prisma.actAsGrantDivision.findMany({ where: { account_id: { in: pageIds } }, select: { account_id: true }, distinct: ["account_id"] })
            : Promise.resolve([]),
    ]);
    const grantedIds = new Set(granted.map((row) => row.account_id));

    return {
        items: items.map((account) => ({
            ...toUserDTO(account),
            can_act_as: eligible.has(account.id),
            has_act_as_grant: actor?.isSystem ? grantedIds.has(account.id) : null,
        })),
        total,
        page,
        take,
        query, // echo-back — FE uses this to restore filter state (list SOP)
    };
}

/** Roles for the User form. Roles in hidden Divisions are left out (spec §8). */
export async function listRoleOptions(): Promise<ResponseRoleOptionDTO[]> {
    const roles = await prisma.role.findMany({
        where: { division: { deleted_at: null } },
        select: ROLE_SELECT,
        orderBy: [{ division: { name: "asc" } }, { position: { name: "asc" } }],
    });
    return roles.map(toRoleSummary);
}

export async function getById(id: string): Promise<ResponseUserDTO> {
    const account = await prisma.account.findFirst({ where: { id }, include: ACCOUNT_INCLUDE });
    if (!account) throw new NotFoundError("User tidak ditemukan");
    return toUserDTO(account);
}

export async function create(
    data: Omit<RequestUserDTO, "status">,
    actorId: string,
): Promise<ResponseUserDTO> {
    const hashedPw = await hashPassword(data.password);

    try {
        return await prisma.$transaction(async (tx) => {
            await takeLock(tx, RBAC_GRANT);
            await assertRoleAssignable(tx, { actorId, targetAccountId: null, roleId: data.role_id, via: "user" });
            const account = await tx.account.create({
                data: {
                    email: data.email,
                    password: hashedPw,
                    status: "ACTIVE",
                    role_id: data.role_id,
                    user: { create: { first_name: data.first_name, last_name: data.last_name ?? null } },
                },
                include: ACCOUNT_INCLUDE,
            });
            return toUserDTO(account);
        });
    } catch (err) {
        if (isPrismaUniqueError(err)) throw new ConflictError("Email sudah digunakan");
        throw err;
    }
}

export async function update(
    id: string,
    data: Partial<RequestUserDTO>,
    actorId?: string,
): Promise<ResponseUserDTO> {
    await fetchManageable(id, actorId);

    const { first_name, last_name } = data;

    try {
        const result = await prisma.$transaction(async (tx) => {
            await tx.user.upsert({
                where: { account_id: id },
                create: { account_id: id, first_name: first_name ?? "", last_name: last_name ?? null },
                update: { first_name, last_name },
            });
            return tx.account.update({
                where: { id },
                data: { updated_at: new Date() },
                include: ACCOUNT_INCLUDE,
            });
        });
        return toUserDTO(result);
    } catch (err) {
        if (isPrismaNotFoundError(err)) throw new NotFoundError("User tidak ditemukan");
        if (isPrismaForeignKeyError(err)) throw new ConflictError("User tidak dapat diperbarui");
        throw err;
    }
}

export async function changeRole(
    id: string,
    data: Pick<RequestUserDTO, "role_id">,
    actorId: string,
): Promise<ResponseUserDTO> {
    await fetchManageable(id, actorId);

    try {
        const result = await prisma.$transaction(async (tx) => {
            await lockAccountSessions(tx, id);
            await takeLock(tx, RBAC_GRANT);
            await assertRoleAssignable(tx, { actorId, targetAccountId: id, roleId: data.role_id, via: "user" });
            const account = await tx.account.update({
                where: { id },
                data: { role_id: data.role_id },
                include: ACCOUNT_INCLUDE,
            });
            await revokeAllTokens(tx, id);
            // BR3: the revocation time is written in this transaction, under the lock (L168).
            await stampAccountRevocation(tx, id);
            return { dto: toUserDTO(account) };
        });
        return result.dto;
    } catch (err) {
        if (isPrismaNotFoundError(err)) throw new NotFoundError("User tidak ditemukan");
        throw err;
    }
}

export async function changeStatus(
    id: string,
    data: Pick<RequestUserDTO, "status">,
    actorId?: string,
): Promise<ResponseUserDTO> {
    await fetchManageable(id, actorId);

    try {
        const result = await prisma.$transaction(async (tx) => {
            await lockAccountSessions(tx, id);
            await recheckManageableLocked(tx, id);

            const acc = await tx.account.update({
                where: { id },
                data: { status: data.status, updated_at: new Date() },
                include: ACCOUNT_INCLUDE,
            });
            if (data.status === "SUSPENDED") {
                await revokeAllTokens(tx, id);
                // BR3: a suspend writes the revocation time in this transaction, under the lock (L168).
                await stampAccountRevocation(tx, id);
            }
            return { acc };
        });
        return toUserDTO(result.acc);
    } catch (err) {
        if (isPrismaNotFoundError(err)) throw new NotFoundError("User tidak ditemukan");
        throw err;
    }
}

export async function resetPassword(id: string, newPassword: string, actorId?: string): Promise<{ success: true }> {
    await fetchManageable(id, actorId);

    const hashedPw = await hashPassword(newPassword);

    try {
        await prisma.$transaction(async (tx) => {
            await lockAccountSessions(tx, id);
            await recheckManageableLocked(tx, id);
            await tx.account.update({ where: { id }, data: { password: hashedPw } });
            await revokeAllTokens(tx, id);
            // BR3: the revocation time is written in this transaction, under the lock (L168).
            await stampAccountRevocation(tx, id);
        });
    } catch (err) {
        if (isPrismaNotFoundError(err)) throw new NotFoundError("User tidak ditemukan");
        throw err;
    }

    return { success: true };
}

export async function hardDelete(id: string, actorId?: string): Promise<{ message: string }> {
    if (actorId && id === actorId) throw new ForbiddenError("Tidak dapat mengelola akun sendiri");
    const account = await prisma.account.findFirst({
        where: { id, status: "SUSPENDED" },
        include: { role: { select: { slug: true, position: { select: { is_system: true } } } } },
    });
    if (!account) {
        const live = await prisma.account.findFirst({
            where: { id },
            select: { id: true },
        });
        if (live) {
            throw new ConflictError(
                "User harus di-suspend terlebih dahulu",
            );
        }
        throw new NotFoundError("User tidak ditemukan");
    }
    if (isProtectedRole(account.role)) {
        throw new ForbiddenError(
            "Tidak dapat mengelola user dengan jabatan Developer atau System",
        );
    }

    await prisma.$transaction(async (tx) => {
        await recheckManageableLocked(tx, id);
        // Re-check status atomically — a concurrent unsuspend between the guard
        // above and this delete must not purge an active account (TOCTOU).
        const deleted = await tx.account.deleteMany({
            where: { id, status: "SUSPENDED" },
        });
        if (deleted.count === 0) throw new NotFoundError("User tidak ditemukan");
    });
    return { message: "User permanently deleted" };
}

// ── private helpers ───────────────────────────────────────────────────────────

async function revokeAllTokens(
    tx: Prisma.TransactionClient,
    accountId: string,
): Promise<void> {
    // D14: serialize with refresh and logout of this account (b6-F1).
    await lockAccountSessions(tx, accountId);
    await tx.refreshToken.updateMany({
        where: { account_id: accountId, revoked_at: null },
        data: { revoked_at: new Date() },
    });
}

async function fetchManageable(id: string, actorId?: string) {
    if (actorId && id === actorId) throw new ForbiddenError("Tidak dapat mengelola akun sendiri");
    const account = await prisma.account.findFirst({
        where: { id },
        include: { role: { select: ROLE_SELECT } },
    });
    if (!account) throw new NotFoundError("User tidak ditemukan");
    if (isProtectedRole(account.role)) {
        throw new ForbiddenError(
            "Tidak dapat mengelola user dengan jabatan Developer atau System",
        );
    }
    return account;
}

// The fetchManageable check runs before the transaction. A Role change (changeRole, Role assignment) that
// commits in between could make the target protected (#133). Take RBAC_GRANT, the lock every Role writer
// takes, then read the Role again inside the transaction before the write.
async function recheckManageableLocked(tx: Prisma.TransactionClient, id: string): Promise<void> {
    await takeLock(tx, RBAC_GRANT);
    const account = await tx.account.findUnique({
        where: { id },
        select: { role: { select: ROLE_SELECT } },
    });
    if (!account) throw new NotFoundError("User tidak ditemukan");
    if (isProtectedRole(account.role)) {
        throw new ForbiddenError(
            "Tidak dapat mengelola user dengan jabatan Developer atau System",
        );
    }
}
