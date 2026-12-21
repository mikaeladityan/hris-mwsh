import prisma from "../../../../config/prisma.js";
import { ConflictError, ForbiddenError, NotFoundError } from "../../../../lib/errors.js";
import {
    isPrismaForeignKeyError,
    isPrismaNotFoundError,
    isPrismaUniqueError,
} from "../../../../lib/prisma-errors.js";
import { POSITION_ORDER, takeLock } from "../../../../lib/rbac/locks.js";
import { nextAvailableSlug, slugLookupPrefix } from "../../../../lib/rbac/slug.js";
import { normalizeSlug } from "../../../../lib/utils/normalize-slug.js";
import type { Prisma } from "@prisma/client";
import type { QueryPositionDTO, RequestPositionDTO, ResponsePositionDTO } from "./position.schema.js";

const POSITION_SLUG_MAX = 100;

const POSITION_SELECT = {
    id: true,
    name: true,
    slug: true,
    rank: true,
    is_cross_division: true,
    is_system: true,
    created_at: true,
    updated_at: true,
    _count: { select: { roles: true } },
} satisfies Prisma.PositionSelect;

// Postgres sorts NULL last on ASC, so system Positions (rank null) come last.
const POSITION_ORDER_BY = [{ rank: "asc" }, { name: "asc" }] satisfies Prisma.PositionOrderByWithRelationInput[];

type PositionRow = Prisma.PositionGetPayload<{ select: typeof POSITION_SELECT }>;

function toPositionDTO(row: PositionRow): ResponsePositionDTO {
    const { _count, ...position } = row;
    return { ...position, role_count: _count.roles };
}

async function assertNameFree(tx: Prisma.TransactionClient, name: string, excludeId?: string): Promise<void> {
    const existing = await tx.position.findFirst({
        where: { name: { equals: name, mode: "insensitive" }, ...(excludeId && { NOT: { id: excludeId } }) },
        select: { id: true },
    });
    if (existing) throw new ConflictError("Nama posisi sudah digunakan");
}

async function nextPositionSlug(tx: Prisma.TransactionClient, name: string): Promise<string> {
    const base = normalizeSlug(name);
    const taken = await tx.position.findMany({
        where: { slug: { startsWith: slugLookupPrefix(base, POSITION_SLUG_MAX) } },
        select: { slug: true },
    });
    return nextAvailableSlug(base, taken.map((row) => row.slug), POSITION_SLUG_MAX);
}

// One statement rewrites every rank (spec §3 rule 7).
async function writeRanks(tx: Prisma.TransactionClient, ids: readonly string[]): Promise<void> {
    const ranks = ids.map((_, index) => index + 1);
    await tx.$executeRaw`
        UPDATE "positions" AS p
        SET "rank" = v."rank", "updated_at" = NOW() AT TIME ZONE 'UTC'
        FROM unnest(${[...ids]}::text[], ${ranks}::int[]) AS v("id", "rank")
        WHERE p."id" = v."id"`;
}

export async function listPositions(query: QueryPositionDTO): Promise<ResponsePositionDTO[]> {
    const where: Prisma.PositionWhereInput = {
        ...(query.include_system ? {} : { is_system: false }),
        ...(query.search && { name: { contains: query.search, mode: "insensitive" } }),
    };
    const rows = await prisma.position.findMany({ where, select: POSITION_SELECT, orderBy: POSITION_ORDER_BY });
    return rows.map(toPositionDTO);
}

export async function createPosition(data: RequestPositionDTO): Promise<ResponsePositionDTO> {
    try {
        return await prisma.$transaction(async (tx) => {
            await takeLock(tx, POSITION_ORDER);
            await assertNameFree(tx, data.name);
            const max = await tx.position.aggregate({ _max: { rank: true }, where: { is_system: false } });
            const slug = await nextPositionSlug(tx, data.name);
            const row = await tx.position.create({
                data: {
                    name: data.name,
                    slug,
                    rank: (max._max.rank ?? 0) + 1,
                    is_cross_division: data.is_cross_division ?? false,
                },
                select: POSITION_SELECT,
            });
            return toPositionDTO(row);
        });
    } catch (err) {
        if (isPrismaUniqueError(err)) throw new ConflictError("Slug posisi sudah digunakan");
        throw err;
    }
}

export async function updatePosition(id: string, data: Partial<RequestPositionDTO>): Promise<ResponsePositionDTO> {
    try {
        return await prisma.$transaction(async (tx) => {
            // The lock also keeps the name unique: the table has no DB constraint on name.
            await takeLock(tx, POSITION_ORDER);
            const current = await tx.position.findUnique({ where: { id }, select: { is_system: true } });
            if (!current) throw new NotFoundError("Posisi tidak ditemukan");
            if (current.is_system) throw new ForbiddenError("Posisi system tidak dapat diubah");
            if (data.name !== undefined) await assertNameFree(tx, data.name, id);
            const row = await tx.position.update({
                where: { id },
                data: { name: data.name, is_cross_division: data.is_cross_division },
                select: POSITION_SELECT,
            });
            return toPositionDTO(row);
        });
    } catch (err) {
        if (isPrismaNotFoundError(err)) throw new NotFoundError("Posisi tidak ditemukan");
        throw err;
    }
}

export async function reorderPositions(ids: string[]): Promise<ResponsePositionDTO[]> {
    return prisma.$transaction(async (tx) => {
        await takeLock(tx, POSITION_ORDER);
        const current = await tx.position.findMany({ where: { is_system: false }, select: { id: true } });
        const currentIds = new Set(current.map((row) => row.id));
        if (ids.length !== currentIds.size || ids.some((id) => !currentIds.has(id))) {
            throw new ConflictError("Daftar posisi sudah berubah. Muat ulang lalu coba lagi.", "POSITION_ORDER_STALE");
        }
        await writeRanks(tx, ids);
        const rows = await tx.position.findMany({ where: { is_system: false }, select: POSITION_SELECT, orderBy: POSITION_ORDER_BY });
        return rows.map(toPositionDTO);
    });
}

export async function deletePosition(id: string): Promise<ResponsePositionDTO> {
    try {
        return await prisma.$transaction(async (tx) => {
            await takeLock(tx, POSITION_ORDER);
            const row = await tx.position.findUnique({ where: { id }, select: POSITION_SELECT });
            if (!row) throw new NotFoundError("Posisi tidak ditemukan");
            if (row.is_system) throw new ForbiddenError("Posisi system tidak dapat dihapus");
            if (row._count.roles > 0) throw new ConflictError(`Posisi dipakai oleh ${row._count.roles} jabatan`);
            await tx.position.delete({ where: { id } });
            // Keep ranks 1..n after the gap.
            const remaining = await tx.position.findMany({ where: { is_system: false }, select: { id: true }, orderBy: POSITION_ORDER_BY });
            if (remaining.length > 0) await writeRanks(tx, remaining.map((r) => r.id));
            return toPositionDTO(row);
        });
    } catch (err) {
        if (isPrismaNotFoundError(err)) throw new NotFoundError("Posisi tidak ditemukan");
        if (isPrismaForeignKeyError(err)) throw new ConflictError("Posisi dipakai oleh jabatan");
        throw err;
    }
}
