import type { Prisma } from "@prisma/client";
import prisma from "../../../../config/prisma.js";
import { ForbiddenError, NotFoundError } from "../../../../lib/errors.js";
import { encryptAccess } from "../../../../lib/paseto.js";
import {
    actAsTargetFilter,
    canStartActAs,
    isEligibleTarget,
    readActAsActor,
} from "../../../../lib/rbac/act-as-scope.js";
import {
    endActAsSession,
    endActAsSessionLogged,
    readActAsSession,
    startActAsSession,
    type ActAsEndReason,
    type ActAsSession,
} from "../../../../lib/rbac/act-as-session.js";
import { roleDisplayName } from "../../../../lib/rbac/role-name.js";
import { GetPagination } from "../../../../lib/utils/pagination.js";
import type { PaginatedResponse, RequestUser } from "../../../../types/index.js";
import type {
    QueryActAsTargetDTO,
    ResponseActAsSessionDTO,
    ResponseActAsStatusDTO,
    ResponseActAsTargetDTO,
} from "./act-as.schema.js";

export type ActAsActorRef = { id: string; email: string };

const TARGET_SELECT = {
    id: true,
    email: true,
    user: { select: { first_name: true, last_name: true } },
    role: { select: { slug: true, division: { select: { name: true } }, position: { select: { name: true } } } },
} satisfies Prisma.AccountSelect;
type TargetRow = Prisma.AccountGetPayload<{ select: typeof TARGET_SELECT }>;

const displayName = (row: Pick<TargetRow, "user">) =>
    [row.user?.first_name, row.user?.last_name].filter(Boolean).join(" ");
const identityOf = (row: TargetRow) => ({ id: row.id, email: row.email, name: displayName(row) });

const notEligible = () => new ForbiddenError("Akun ini tidak dapat diakses dengan act-as", "ACT_AS_NOT_ELIGIBLE");
const isActive = (session: ActAsSession) => Date.parse(session.expires_at) > Date.now();

// Wall-clock time for the activity log text (Asia/Jakarta, as the cron jobs use).
const clock = (date: Date) =>
    new Intl.DateTimeFormat("en-GB", { timeZone: "Asia/Jakarta", hour: "2-digit", minute: "2-digit", hourCycle: "h23" }).format(date);

/**
 * The act-as token of a session: the target's identity plus the actor in `act`. It ends with the session (BR9).
 * `issuedAt` is the issue time of the token that authenticated the request, so an account revocation after
 * that token also ends the act-as token (r4-f1-F3, L168).
 */
async function issueResponse(
    actor: ActAsActorRef, session: ActAsSession, target: TargetRow, issuedAt?: Date,
): Promise<ResponseActAsSessionDTO> {
    const expiresAt = new Date(session.expires_at);
    const accessToken = await encryptAccess(
        // `perms` stay empty: `authenticate` reads the target's keys from the database (BR6).
        {
            sub: target.id, role: target.role.slug, perms: [], is_system: false, email: target.email,
            act: { sub: actor.id, email: actor.email, sid: session.sid },
        },
        { expiresAt, ...(issuedAt ? { issuedAt } : {}) },
    );
    return {
        tokens: { accessToken, accessTokenExpiresIn: Math.max(1, Math.floor((expiresAt.getTime() - Date.now()) / 1000)) },
        started_at: new Date(session.started_at),
        expires_at: expiresAt,
        target: identityOf(target),
    };
}
/** GET /me/act-as. An act-as token reads the session of its actor. */
export async function getStatus(user: Pick<RequestUser, "id" | "act">): Promise<ResponseActAsStatusDTO> {
    const actorId = user.act?.id ?? user.id;
    const [actor, session] = await Promise.all([readActAsActor(actorId), readActAsSession(actorId)]);
    let target: TargetRow | null = null;
    if (session && isActive(session)) {
        target = await prisma.account.findUnique({ where: { id: session.target_account_id }, select: TARGET_SELECT });
    }
    return {
        can_start: actor !== null && canStartActAs(actor),
        session: session && target
            ? { target: identityOf(target), started_at: new Date(session.started_at), expires_at: new Date(session.expires_at) }
            : null,
    };
}

/** GET /me/act-as/targets: one paged query, with the eligibility filter in `where` (D09). */
export async function listTargets(
    actorId: string,
    query: QueryActAsTargetDTO,
): Promise<PaginatedResponse<ResponseActAsTargetDTO, QueryActAsTargetDTO>> {
    const page = Number(query.page ?? 1);
    const { skip, take } = GetPagination(page, Number(query.take ?? 20));
    const actor = await readActAsActor(actorId);
    const eligible = actor ? actAsTargetFilter(actor) : null;
    if (!eligible) return { items: [], total: 0, page, take, query };

    const search = query.search?.trim();
    const where: Prisma.AccountWhereInput = {
        AND: [
            eligible,
            ...(search ? [{
                OR: [
                    { user: { first_name: { contains: search, mode: "insensitive" as const } } },
                    { user: { last_name: { contains: search, mode: "insensitive" as const } } },
                    { email: { contains: search, mode: "insensitive" as const } },
                ],
            }] : []),
        ],
    };
    const [rows, total] = await Promise.all([
        prisma.account.findMany({
            where,
            select: TARGET_SELECT,
            orderBy: [{ user: { first_name: "asc" } }, { email: "asc" }],
            skip,
            take,
        }),
        prisma.account.count({ where }),
    ]);
    return {
        items: rows.map((row) => ({
            ...identityOf(row),
            role_name: roleDisplayName(row.role.division, row.role.position),
            division_name: row.role.division.name,
        })),
        total,
        page,
        take,
        query,
    };
}

/**
 * POST /me/act-as/session. BR4, BR5 are checked in the database. A start replaces the old session
 * of the actor; `replacedTargetEmail` names it once, for its end entry (BR11, Q20).
 */
export async function startSession(
    actor: ActAsActorRef,
    targetAccountId: string,
    authIssuedAt?: Date,
): Promise<{ response: ResponseActAsSessionDTO; replacedTargetEmail: string | null; until: string }> {
    const target = await prisma.account.findUnique({ where: { id: targetAccountId }, select: TARGET_SELECT });
    if (!target) throw new NotFoundError("Akun target tidak ditemukan");
    if (!(await isEligibleTarget(actor.id, target.id))) throw notEligible();

    const { session, replaced } = await startActAsSession(actor.id, target.id);
    let replacedTargetEmail: string | null = null;
    if (replaced) {
        const old = await prisma.account.findUnique({ where: { id: replaced.target_account_id }, select: { email: true } });
        replacedTargetEmail = old?.email ?? replaced.target_account_id;
    }
    return { response: await issueResponse(actor, session, target, authIssuedAt), replacedTargetEmail, until: clock(new Date(session.expires_at)) };
}

/** POST /me/act-as/session/resume: a new token for the active session, after a reload (Q19). */
export async function resumeSession(actor: ActAsActorRef, authIssuedAt?: Date): Promise<{ response: ResponseActAsSessionDTO; until: string }> {
    const session = await readActAsSession(actor.id);
    if (!session || !isActive(session)) throw new NotFoundError("Tidak ada sesi act-as yang aktif");

    const target = await prisma.account.findUnique({ where: { id: session.target_account_id }, select: TARGET_SELECT });
    if (!target || !(await isEligibleTarget(actor.id, target.id))) {
        // BR10, BR11: the right is gone. Only the call whose compare-and-delete wins writes the end entry.
        await endActAsSessionLogged({
            actorId: actor.id,
            actorEmail: actor.email,
            targetEmail: target?.email ?? session.target_account_id,
            sid: session.sid,
            reason: "tidak berhak lagi",
        });
        throw notEligible();
    }
    return { response: await issueResponse(actor, session, target, authIssuedAt), until: clock(new Date(session.expires_at)) };
}

export type ActAsEndResult =
    | { ended: false }
    | { ended: true; targetEmail: string; reason: ActAsEndReason | null };

/**
 * DELETE /me/act-as/session. Without a key (never started, ended, or past the cleanup TTL) it answers
 * `ended: false` and the caller writes no entry (Q21). With `sid` it ends only that session. Only the call that deletes the key reports `ended`.
 */
export async function endSession(actorId: string, sid?: string): Promise<ActAsEndResult> {
    const session = await readActAsSession(actorId);
    if (!session) return { ended: false };
    // An act-as token ends only the session of its own `sid`; the own token (no `sid`) ends the current one.
    if (sid !== undefined && session.sid !== sid) return { ended: false };
    if (!(await endActAsSession(actorId, session.sid))) return { ended: false };

    const target = await prisma.account.findUnique({ where: { id: session.target_account_id }, select: { email: true } });
    return {
        ended: true,
        targetEmail: target?.email ?? session.target_account_id,
        reason: isActive(session) ? null : "waktu habis",
    };
}
