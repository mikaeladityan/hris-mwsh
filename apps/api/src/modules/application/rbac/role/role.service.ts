import prisma from "../../../../config/prisma.js";
import { ConflictError, ForbiddenError, NotFoundError, ValidationError } from "../../../../lib/errors.js";
import {
    isPrismaForeignKeyError,
    isPrismaNotFoundError,
    isPrismaUniqueError,
} from "../../../../lib/prisma-errors.js";
import { isValidPermissionKey } from "../../../../lib/permissions.js";
import { DIVISION_TREE, POSITION_ORDER, RBAC_GRANT, takeLock } from "../../../../lib/rbac/locks.js";
import { assertPermissionsDelegable, isProtectedRole } from "../../../../lib/rbac/role-assignment.js";
import { roleDisplayName } from "../../../../lib/rbac/role-name.js";
import { nextAvailableSlug, slugLookupPrefix } from "../../../../lib/rbac/slug.js";
import { GetPagination } from "../../../../lib/utils/pagination.js";
import type { Prisma } from "@prisma/client";
import type { PaginatedResponse } from "../../../../types/index.js";
import type { QueryRoleDTO, RequestRoleDTO, ResponseRoleDTO } from "./role.schema.js";

const ROLE_SLUG_MAX = 200;
// BR29: every key must be a static registry key (packages/shared/src/rbac/permissions.ts).
function assertKeysValid(keys: string[]): void {
    const invalid = keys.filter((key) => !isValidPermissionKey(key));
    if (invalid.length > 0) throw new ValidationError(`Permission key tidak valid: ${invalid.join(", ")}`);
}

// No Account fields: RBAC_READ_KEYS holders may read Roles (spec §7).
const ROLE_SELECT = {
    id: true,
    slug: true,
    permissions: true,
    created_at: true,
    updated_at: true,
    division: { select: { id: true, name: true, slug: true } },
    position: { select: { id: true, name: true, slug: true, rank: true, is_system: true, is_cross_division: true } },
    _count: { select: { accounts: true } },
} satisfies Prisma.RoleSelect;

type RoleRow = Prisma.RoleGetPayload<{ select: typeof ROLE_SELECT }>;

function toRoleDTO(row: RoleRow): ResponseRoleDTO {
    return {
        id: row.id,
        slug: row.slug,
        name: roleDisplayName(row.division, row.position),
        division: row.division,
        position: row.position,
        permissions: row.permissions,
        account_count: row._count.accounts,
        created_at: row.created_at,
        updated_at: row.updated_at,
    };
}

export async function listRoles(query: QueryRoleDTO): Promise<PaginatedResponse<ResponseRoleDTO, QueryRoleDTO>> {
    const page = Number(query.page ?? 1);
    const { skip, take } = GetPagination(page, Number(query.take ?? 20));
    const where: Prisma.RoleWhereInput = {
        ...(query.division_id && { division_id: query.division_id }),
        ...(query.position_id && { position_id: query.position_id }),
        ...(query.search && {
            OR: [
                { slug: { contains: query.search, mode: "insensitive" } },
                { division: { name: { contains: query.search, mode: "insensitive" } } },
                { position: { name: { contains: query.search, mode: "insensitive" } } },
            ],
        }),
    };
    const [rows, total] = await Promise.all([
        prisma.role.findMany({
            where,
            select: ROLE_SELECT,
            orderBy: [{ division: { name: "asc" } }, { position: { name: "asc" } }],
            skip,
            take,
        }),
        prisma.role.count({ where }),
    ]);
    return { items: rows.map(toRoleDTO), total, page, take, query };
}

export async function getRole(id: string): Promise<ResponseRoleDTO> {
    const row = await prisma.role.findUnique({ where: { id }, select: ROLE_SELECT });
    if (!row) throw new NotFoundError("Jabatan tidak ditemukan");
    return toRoleDTO(row);
}

export async function createRole(data: RequestRoleDTO): Promise<ResponseRoleDTO> {
    try {
        return await prisma.$transaction(async (tx) => {
            // Serialize with Division delete/hide (DIVISION_TREE) and Position delete (POSITION_ORDER).
            // Lock order DIVISION_TREE → POSITION_ORDER; no other path takes them in reverse order.
            await takeLock(tx, DIVISION_TREE);
            await takeLock(tx, POSITION_ORDER);
            const division = await tx.division.findFirst({
                where: { id: data.division_id, deleted_at: null },
                select: { id: true, slug: true },
            });
            if (!division) throw new NotFoundError("Divisi tidak ditemukan");
            const position = await tx.position.findUnique({
                where: { id: data.position_id },
                select: { id: true, slug: true, is_system: true },
            });
            if (!position) throw new NotFoundError("Posisi tidak ditemukan");
            if (position.is_system) throw new ForbiddenError("Posisi system tidak dapat dipakai untuk jabatan baru");

            const existing = await tx.role.findUnique({
                where: { division_id_position_id: { division_id: division.id, position_id: position.id } },
                select: { id: true },
            });
            if (existing) throw new ConflictError("Jabatan dengan divisi dan posisi ini sudah ada");

            // Spec §3 rule 4: slug = <division slug>-<position slug>, suffix -2, -3; it never changes.
            const base = `${division.slug}-${position.slug}`;
            const taken = await tx.role.findMany({
                where: { slug: { startsWith: slugLookupPrefix(base, ROLE_SLUG_MAX) } },
                select: { slug: true },
            });
            const slug = nextAvailableSlug(base, taken.map((row) => row.slug), ROLE_SLUG_MAX);
            const row = await tx.role.create({
                data: { slug, division_id: division.id, position_id: position.id, permissions: [] },
                select: ROLE_SELECT,
            });
            return toRoleDTO(row);
        });
    } catch (err) {
        if (isPrismaUniqueError(err)) throw new ConflictError("Jabatan dengan divisi dan posisi ini sudah ada");
        if (isPrismaForeignKeyError(err)) throw new NotFoundError("Divisi atau posisi tidak ditemukan");
        throw err;
    }
}

export async function updateRolePermissions(id: string, permissions: string[], actorId: string): Promise<ResponseRoleDTO> {
    const next = [...new Set(permissions)];
    assertKeysValid(next);

    try {
        return await prisma.$transaction(async (tx) => {
            await takeLock(tx, RBAC_GRANT);
            // Compare the old and new lists on the same row version (spec §8).
            await tx.$queryRaw<Array<{ id: string }>>`SELECT id FROM roles WHERE id = ${id} FOR UPDATE`;
            const current = await tx.role.findUnique({
                where: { id },
                select: { slug: true, permissions: true, position: { select: { is_system: true } } },
            });
            if (!current) throw new NotFoundError("Jabatan tidak ditemukan");
            if (isProtectedRole(current)) {
                throw new ValidationError("Jabatan system memiliki akses penuh otomatis. Daftar hak akses tidak dipakai.");
            }
            const previous = new Set(current.permissions);
            await assertPermissionsDelegable(tx, actorId, next.filter((key) => !previous.has(key)));
            const row = await tx.role.update({ where: { id }, data: { permissions: next }, select: ROLE_SELECT });
            return toRoleDTO(row);
        });
    } catch (err) {
        if (isPrismaNotFoundError(err)) throw new NotFoundError("Jabatan tidak ditemukan");
        throw err;
    }
}

export async function deleteRole(id: string): Promise<ResponseRoleDTO> {
    try {
        return await prisma.$transaction(async (tx) => {
            await takeLock(tx, RBAC_GRANT);
            const row = await tx.role.findUnique({ where: { id }, select: ROLE_SELECT });
            if (!row) throw new NotFoundError("Jabatan tidak ditemukan");
            if (isProtectedRole(row)) throw new ForbiddenError("Jabatan system tidak dapat dihapus");
            if (row._count.accounts > 0) throw new ConflictError(`Jabatan masih dipakai oleh ${row._count.accounts} akun`);
            await tx.role.delete({ where: { id } });
            return toRoleDTO(row);
        });
    } catch (err) {
        if (isPrismaNotFoundError(err)) throw new NotFoundError("Jabatan tidak ditemukan");
        if (isPrismaForeignKeyError(err)) throw new ConflictError("Jabatan masih dipakai oleh akun");
        throw err;
    }
}
