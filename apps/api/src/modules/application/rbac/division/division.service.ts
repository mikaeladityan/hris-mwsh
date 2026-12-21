import prisma from "../../../../config/prisma.js";
import { ConflictError, ForbiddenError, NotFoundError } from "../../../../lib/errors.js";
import { isPrismaNotFoundError, isPrismaUniqueError } from "../../../../lib/prisma-errors.js";
import { buildTree, wouldCreateCycle, type TreeNode } from "../../../../lib/rbac/division-tree.js";
import { DIVISION_TREE, RBAC_GRANT, takeLock } from "../../../../lib/rbac/locks.js";
import { roleDisplayName } from "../../../../lib/rbac/role-name.js";
import { nextAvailableSlug, slugLookupPrefix } from "../../../../lib/rbac/slug.js";
import { normalizeSlug } from "../../../../lib/utils/normalize-slug.js";
import { GetPagination } from "../../../../lib/utils/pagination.js";
import type { Prisma } from "@prisma/client";
import type { PaginatedResponse } from "../../../../types/index.js";
import type {
    QueryDivisionDTO,
    RequestDivisionDTO,
    ResponseDivisionDTO,
    ResponseDivisionTreeNodeDTO,
    ResponseDivisionTreeRoleDTO,
} from "./division.schema.js";

const SYSTEM_DIVISION_SLUG = "system";
const DIVISION_SLUG_MAX = 100;

const DIVISION_SELECT = {
    id: true,
    name: true,
    slug: true,
    parent_id: true,
    created_at: true,
    updated_at: true,
    deleted_at: true,
} satisfies Prisma.DivisionSelect;

type TreeDivisionRow = { id: string; name: string; slug: string; parent_id: string | null };

async function assertParentVisible(tx: Prisma.TransactionClient, parentId: string): Promise<void> {
    const parent = await tx.division.findFirst({ where: { id: parentId, deleted_at: null }, select: { id: true } });
    if (!parent) throw new NotFoundError("Divisi induk tidak ditemukan");
}

// Spec §3 rule 5: unique among siblings with the same parent, case-insensitive. Hidden siblings count.
async function assertSiblingNameFree(
    tx: Prisma.TransactionClient,
    name: string,
    parentId: string | null,
    excludeId?: string,
): Promise<void> {
    const existing = await tx.division.findFirst({
        where: {
            parent_id: parentId,
            name: { equals: name, mode: "insensitive" },
            ...(excludeId && { NOT: { id: excludeId } }),
        },
        select: { id: true },
    });
    if (existing) throw new ConflictError("Nama divisi sudah digunakan di induk yang sama");
}

async function nextDivisionSlug(tx: Prisma.TransactionClient, name: string): Promise<string> {
    const base = normalizeSlug(name);
    const taken = await tx.division.findMany({
        where: { slug: { startsWith: slugLookupPrefix(base, DIVISION_SLUG_MAX) } },
        select: { slug: true },
    });
    return nextAvailableSlug(base, taken.map((row) => row.slug), DIVISION_SLUG_MAX);
}

// System Roles (rank null) first, then by rank, then by Position name.
function compareTreeRoles(
    a: { position: { rank: number | null; name: string } },
    b: { position: { rank: number | null; name: string } },
): number {
    return (a.position.rank ?? 0) - (b.position.rank ?? 0) || a.position.name.localeCompare(b.position.name);
}

/** The caller of a visibility-scoped read: permission keys from the token, plus the system bypass. */
export type DivisionReader = { perms: readonly string[]; is_system: boolean };

const visibilityWhere = (visibility: QueryDivisionDTO["visibility"]): Prisma.DivisionWhereInput => {
    if (visibility === "hidden") return { deleted_at: { not: null } };
    if (visibility === "all") return {};
    return { deleted_at: null };
};

export async function listDivisions(
    query: QueryDivisionDTO,
    reader: DivisionReader,
): Promise<PaginatedResponse<ResponseDivisionDTO, QueryDivisionDTO>> {
    const visibility = query.visibility ?? "active";
    // Any RBAC read key lists active Divisions; hidden ones are a manage-only view (#114, S05).
    if (visibility !== "active" && !reader.is_system && !reader.perms.includes("system:division:manage")) {
        throw new ForbiddenError("Hanya pengelola Divisi yang dapat melihat Divisi tersembunyi", "DIVISION_HIDDEN_FORBIDDEN");
    }
    const page = Number(query.page ?? 1);
    const { skip, take } = GetPagination(page, Number(query.take ?? 20));
    const where: Prisma.DivisionWhereInput = {
        ...visibilityWhere(visibility),
        ...(query.parent_id && { parent_id: query.parent_id }),
        ...(query.search && { name: { contains: query.search, mode: "insensitive" } }),
    };
    const [items, total] = await Promise.all([
        prisma.division.findMany({ where, select: DIVISION_SELECT, orderBy: [{ name: "asc" }, { slug: "asc" }], skip, take }),
        prisma.division.count({ where }),
    ]);
    return { items, total, page, take, query };
}

/** Active Divisions as a forest. One query per table, joined in memory (spec §8). */
export async function getDivisionTree(): Promise<ResponseDivisionTreeNodeDTO[]> {
    const [divisions, roles, counts] = await Promise.all([
        prisma.division.findMany({
            where: { deleted_at: null },
            select: { id: true, name: true, slug: true, parent_id: true },
            orderBy: { name: "asc" },
        }),
        prisma.role.findMany({
            where: { division: { deleted_at: null } },
            select: {
                id: true,
                slug: true,
                division_id: true,
                division: { select: { name: true } },
                position: { select: { id: true, name: true, slug: true, rank: true, is_system: true, is_cross_division: true } },
            },
        }),
        prisma.account.groupBy({ by: ["role_id"], _count: { _all: true } }),
    ]);

    const accountCount = new Map(counts.map((row) => [row.role_id, row._count._all]));
    const rolesByDivision = new Map<string, ResponseDivisionTreeRoleDTO[]>();
    for (const role of [...roles].sort(compareTreeRoles)) {
        const list = rolesByDivision.get(role.division_id) ?? [];
        list.push({
            id: role.id,
            slug: role.slug,
            name: roleDisplayName(role.division, role.position),
            position: role.position,
            account_count: accountCount.get(role.id) ?? 0,
        });
        rolesByDivision.set(role.division_id, list);
    }

    const toNode = (node: TreeNode<TreeDivisionRow>): ResponseDivisionTreeNodeDTO => ({
        id: node.id,
        name: node.name,
        slug: node.slug,
        parent_id: node.parent_id,
        roles: rolesByDivision.get(node.id) ?? [],
        children: node.children.map(toNode),
    });
    return buildTree(divisions).map(toNode);
}

export async function getDivision(id: string): Promise<ResponseDivisionDTO> {
    const division = await prisma.division.findFirst({ where: { id, deleted_at: null }, select: DIVISION_SELECT });
    if (!division) throw new NotFoundError("Divisi tidak ditemukan");
    return division;
}

export async function createDivision(data: RequestDivisionDTO): Promise<ResponseDivisionDTO> {
    const parentId = data.parent_id ?? null;
    try {
        return await prisma.$transaction(async (tx) => {
            await takeLock(tx, DIVISION_TREE);
            if (parentId !== null) await assertParentVisible(tx, parentId);
            await assertSiblingNameFree(tx, data.name, parentId);
            const slug = await nextDivisionSlug(tx, data.name);
            return tx.division.create({ data: { name: data.name, slug, parent_id: parentId }, select: DIVISION_SELECT });
        });
    } catch (err) {
        if (isPrismaUniqueError(err)) throw new ConflictError("Slug divisi sudah digunakan");
        throw err;
    }
}

export async function updateDivision(id: string, data: Partial<RequestDivisionDTO>): Promise<ResponseDivisionDTO> {
    try {
        return await prisma.$transaction(async (tx) => {
            await takeLock(tx, DIVISION_TREE);
            const current = await tx.division.findFirst({
                where: { id, deleted_at: null },
                select: { id: true, name: true, slug: true, parent_id: true },
            });
            if (!current) throw new NotFoundError("Divisi tidak ditemukan");

            const parentId = data.parent_id === undefined ? current.parent_id : data.parent_id;
            if (parentId !== current.parent_id) {
                if (current.slug === SYSTEM_DIVISION_SLUG) throw new ConflictError("Divisi System tidak dapat dipindah");
                if (parentId !== null) {
                    await assertParentVisible(tx, parentId);
                    // Read the tree after the lock: a parallel move is committed or not started.
                    const rows = await tx.division.findMany({ select: { id: true, parent_id: true } });
                    if (wouldCreateCycle(rows, id, parentId)) {
                        throw new ConflictError(
                            "Divisi tidak dapat dipindah ke dirinya sendiri atau ke sub-divisinya",
                            "DIVISION_CYCLE",
                        );
                    }
                }
            }

            const name = data.name ?? current.name;
            if (name !== current.name || parentId !== current.parent_id) {
                await assertSiblingNameFree(tx, name, parentId, id);
            }
            return tx.division.update({ where: { id }, data: { name, parent_id: parentId }, select: DIVISION_SELECT });
        });
    } catch (err) {
        if (isPrismaNotFoundError(err)) throw new NotFoundError("Divisi tidak ditemukan");
        throw err;
    }
}

export async function changeVisibilitiesDivision(id: string, action: "hide" | "show"): Promise<ResponseDivisionDTO> {
    try {
        return await prisma.$transaction(async (tx) => {
            await takeLock(tx, DIVISION_TREE);
            // Hide competes with every Role assignment (ROLE_DIVISION_HIDDEN): take the grant lock too.
            // Order is always DIVISION_TREE → RBAC_GRANT; assignment takes RBAC_GRANT only, so no deadlock.
            await takeLock(tx, RBAC_GRANT);
            const division = await tx.division.findUnique({
                where: { id },
                select: { slug: true, deleted_at: true, parent: { select: { deleted_at: true } } },
            });
            if (!division) throw new NotFoundError("Divisi tidak ditemukan");

            if (action === "hide") {
                if (division.slug === SYSTEM_DIVISION_SLUG) throw new ConflictError("Divisi System tidak dapat disembunyikan");
                if (division.deleted_at !== null) throw new ConflictError("Divisi sudah disembunyikan");
                const children = await tx.division.count({ where: { parent_id: id, deleted_at: null } });
                if (children > 0) throw new ConflictError(`Divisi memiliki ${children} sub-divisi aktif`);
                const accounts = await tx.account.count({ where: { role: { division_id: id } } });
                if (accounts > 0) throw new ConflictError(`Divisi memiliki ${accounts} akun`);
            } else {
                if (division.deleted_at === null) throw new ConflictError("Divisi sudah terlihat");
                if (division.parent && division.parent.deleted_at !== null) {
                    throw new ConflictError("Tampilkan divisi induk terlebih dahulu");
                }
            }

            return tx.division.update({
                where: { id },
                data: { deleted_at: action === "hide" ? new Date() : null },
                select: DIVISION_SELECT,
            });
        });
    } catch (err) {
        if (isPrismaNotFoundError(err)) throw new NotFoundError("Divisi tidak ditemukan");
        throw err;
    }
}

export async function hardDeleteDivision(id: string): Promise<ResponseDivisionDTO> {
    try {
        return await prisma.$transaction(async (tx) => {
            await takeLock(tx, DIVISION_TREE);
            const division = await tx.division.findUnique({ where: { id }, select: DIVISION_SELECT });
            if (!division) throw new NotFoundError("Divisi tidak ditemukan");
            if (division.slug === SYSTEM_DIVISION_SLUG) throw new ConflictError("Divisi System tidak dapat dihapus");

            const children = await tx.division.count({ where: { parent_id: id } });
            if (children > 0) throw new ConflictError(`Hapus ${children} sub-divisi dulu sebelum hapus divisi`);
            const roles = await tx.role.count({ where: { division_id: id } });
            if (roles > 0) throw new ConflictError(`Hapus ${roles} jabatan dulu sebelum hapus divisi`);

            await tx.division.delete({ where: { id } });
            return division;
        });
    } catch (err) {
        if (isPrismaNotFoundError(err)) throw new NotFoundError("Divisi tidak ditemukan");
        throw err;
    }
}
