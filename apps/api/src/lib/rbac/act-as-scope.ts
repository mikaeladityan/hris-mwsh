import type { Prisma } from "@prisma/client";
import prisma from "../../config/prisma.js";
import { descendantIds } from "./division-tree.js";

/**
 * Who may act as whom (docs/modules/act-as/README.md BR3-BR5).
 * Business-agnostic: it knows accounts, grants, Positions, and the Division tree.
 * Eligibility is computed from the database on every call, never from a token claim (S05).
 */
export type ActAsActor = {
    id: string;
    isSystem: boolean;
    rank: number | null;
    /** Divisions named in the grant. */
    grantedDivisionIds: string[];
    /** Granted Divisions and every sub-Division of them (BR3). */
    coveredDivisionIds: string[];
};

/** BR4, BR5: the actor is active, and is a system account or holds a grant with a Division. */
export function canStartActAs(actor: ActAsActor): boolean {
    return actor.isSystem || actor.grantedDivisionIds.length > 0;
}

/**
 * Reads the actor in at most two queries: the account with its Position and grant, then the
 * Division tree when a grant needs it. Returns null for a missing or inactive account.
 */
export async function readActAsActor(accountId: string): Promise<ActAsActor | null> {
    const account = await prisma.account.findUnique({
        where: { id: accountId },
        select: {
            status: true,
            role: { select: { position: { select: { is_system: true, rank: true } } } },
            actAsGrantDivisions: { select: { division_id: true } },
        },
    });
    if (!account || account.status !== "ACTIVE") return null;

    const { is_system, rank } = account.role.position;
    const grantedDivisionIds = is_system ? [] : account.actAsGrantDivisions.map((row) => row.division_id);
    let coveredDivisionIds: string[] = [];
    if (grantedDivisionIds.length > 0) {
        const divisions = await prisma.division.findMany({ select: { id: true, parent_id: true } });
        const covered = new Set(grantedDivisionIds);
        for (const id of grantedDivisionIds) {
            for (const child of descendantIds(divisions, id)) covered.add(child);
        }
        coveredDivisionIds = [...covered];
    }
    return { id: accountId, isSystem: is_system, rank, grantedDivisionIds, coveredDivisionIds };
}

/**
 * The `where` for the accounts the actor may act as (BR4, BR5), or null when it may act as none.
 * Use it in a paged list or as an extra `AND` clause, so no check runs per row (D09).
 */
export function actAsTargetFilter(actor: ActAsActor): Prisma.AccountWhereInput | null {
    const base: Prisma.AccountWhereInput = { status: "ACTIVE", id: { not: actor.id } };
    if (actor.isSystem) return { ...base, role: { position: { is_system: false } } };
    if (actor.rank === null || actor.coveredDivisionIds.length === 0) return null;
    return {
        ...base,
        role: {
            division_id: { in: actor.coveredDivisionIds },
            position: { is_system: false, rank: { gt: actor.rank } },
        },
    };
}

/** The ids in `targetIds` that a loaded actor may act as: one query. A null actor matches nothing. */
export async function eligibleAmong(actor: ActAsActor | null, targetIds: readonly string[]): Promise<Set<string>> {
    if (targetIds.length === 0) return new Set();
    const filter = actor ? actAsTargetFilter(actor) : null;
    if (!filter) return new Set();
    const rows = await prisma.account.findMany({
        where: { AND: [filter, { id: { in: [...targetIds] } }] },
        select: { id: true },
    });
    return new Set(rows.map((row) => row.id));
}

/** The ids in `targetIds` that the actor may act as: one batch, a fixed set of queries. */
export async function eligibleTargetIds(actorId: string, targetIds: readonly string[]): Promise<Set<string>> {
    if (targetIds.length === 0) return new Set();
    return eligibleAmong(await readActAsActor(actorId), targetIds);
}

export async function isEligibleTarget(actorId: string, targetId: string): Promise<boolean> {
    return (await eligibleTargetIds(actorId, [targetId])).has(targetId);
}
