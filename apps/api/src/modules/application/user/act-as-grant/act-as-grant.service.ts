import type { Prisma } from "@prisma/client";
import prisma from "../../../../config/prisma.js";
import { ConflictError, ForbiddenError, NotFoundError, ValidationError } from "../../../../lib/errors.js";
import type { RequestActAsGrantDTO, ResponseActAsGrantDTO } from "./act-as-grant.schema.js";

/** The system account that saves the grant. `id` is read in the database, not taken from the token (F3). */
export type ActAsGrantActor = { id: string; email: string };
export type ActAsGrantChange = {
    grant: ResponseActAsGrantDTO;
    /** Email of the grantee, for the activity log. */
    target_email: string;
    /** Names of the Divisions in the set before the change, for the activity log (S14). */
    before: string[];
};

const GRANT_ROW_SELECT = {
    division_id: true,
    granted_by: true,
    created_at: true,
    division: { select: { id: true, name: true } },
} satisfies Prisma.ActAsGrantDivisionSelect;
type GrantRow = Prisma.ActAsGrantDivisionGetPayload<{ select: typeof GRANT_ROW_SELECT }>;

function toGrantDTO(accountId: string, rows: GrantRow[]): ResponseActAsGrantDTO {
    const sorted = [...rows].sort((a, b) => a.division.name.localeCompare(b.division.name) || a.division_id.localeCompare(b.division_id));
    const [first] = sorted;
    // Callers pass the rows of a grant that exists; an empty list is a programming error, not a state.
    if (!first) throw new Error("A grant holds at least one Division");
    return {
        account_id: accountId,
        division_ids: sorted.map((row) => row.division_id),
        divisions: sorted.map((row) => ({ id: row.division.id, name: row.division.name })),
        granted_by: first.granted_by,
        created_at: sorted.reduce((latest, row) => (row.created_at > latest ? row.created_at : latest), first.created_at),
    };
}

/** S05, S14: the caller is an active account on a system Position, read in the same transaction as the write. */
async function assertSystemCaller(tx: Prisma.TransactionClient, callerId: string): Promise<void> {
    const caller = await tx.account.findUnique({
        where: { id: callerId },
        select: { status: true, role: { select: { position: { select: { is_system: true } } } } },
    });
    if (!caller || caller.status !== "ACTIVE" || !caller.role.position.is_system) {
        throw new ForbiddenError("Akses terbatas untuk Developer atau System position");
    }
}

/** D13: lock the grantee account row, then read its current Role under the lock. */
async function lockGrantee(tx: Prisma.TransactionClient, accountId: string): Promise<{ email: string; isSystem: boolean }> {
    await tx.$queryRaw<Array<{ id: string }>>`SELECT id FROM accounts WHERE id = ${accountId} FOR UPDATE`;
    const account = await tx.account.findUnique({
        where: { id: accountId },
        select: { email: true, role: { select: { position: { select: { is_system: true } } } } },
    });
    if (!account) throw new NotFoundError("User tidak ditemukan");
    return { email: account.email, isSystem: account.role.position.is_system };
}

const readRows = (tx: Prisma.TransactionClient, accountId: string): Promise<GrantRow[]> =>
    tx.actAsGrantDivision.findMany({ where: { account_id: accountId }, select: GRANT_ROW_SELECT });

/**
 * The grant of one account: its Division ids and names.
 * Errors: 403 FORBIDDEN when the caller is not an active account on a system Position (read in the database);
 * 404 NOT_FOUND when the account does not exist or holds no grant.
 */
export async function getGrant(accountId: string, actor: ActAsGrantActor): Promise<ResponseActAsGrantDTO> {
    await assertSystemCaller(prisma, actor.id);
    const account = await prisma.account.findUnique({ where: { id: accountId }, select: { id: true } });
    if (!account) throw new NotFoundError("User tidak ditemukan");
    const rows = await readRows(prisma, accountId);
    if (rows.length === 0) throw new NotFoundError("Act-as grant tidak ditemukan");
    return toGrantDTO(accountId, rows);
}

/**
 * Replaces the Division set of the grantee in one transaction after a row lock on the account (D13).
 * BR1 (system caller) is the route's `requireSystem`; the service refuses a system grantee (409).
 */
export async function setGrant(
    accountId: string,
    input: RequestActAsGrantDTO,
    actor: ActAsGrantActor,
): Promise<ActAsGrantChange> {
    return prisma.$transaction(async (tx) => {
        await assertSystemCaller(tx, actor.id);
        const grantee = await lockGrantee(tx, accountId);
        if (grantee.isSystem) {
            throw new ConflictError("Akun System tidak dapat diberi act-as grant", "ACT_AS_GRANTEE_SYSTEM");
        }

        // Share-lock the Divisions in id order, so a Division delete waits for this save (and the other way).
        const wanted = [...input.division_ids].sort();
        await tx.$queryRaw<Array<{ id: string }>>`SELECT id FROM divisions WHERE id = ANY(${wanted}::text[]) ORDER BY id FOR SHARE`;
        const divisions = await tx.division.findMany({ where: { id: { in: wanted } }, select: { id: true, deleted_at: true } });
        if (divisions.length !== wanted.length) {
            throw new ValidationError("Divisi tidak ditemukan", [{ path: ["division_ids"], message: "Divisi tidak ditemukan" }]);
        }

        const before = await readRows(tx, accountId);
        // A4: a new grant never adds a hidden Division; a Division already in the set stays.
        const held = new Set(before.map((row) => row.division_id));
        if (divisions.some((division) => division.deleted_at !== null && !held.has(division.id))) {
            throw new ConflictError("Divisi disembunyikan dan tidak dapat ditambahkan", "DIVISION_HIDDEN");
        }

        await tx.actAsGrantDivision.deleteMany({ where: { account_id: accountId } });
        await tx.actAsGrantDivision.createMany({
            data: wanted.map((division_id) => ({ account_id: accountId, division_id, granted_by: actor.email })),
        });
        const after = await readRows(tx, accountId);
        return { grant: toGrantDTO(accountId, after), target_email: grantee.email, before: before.map((row) => row.division.name) };
    });
}

/** Deletes every grant row of the account. 404 when it holds none, also on a repeat. */
export async function revokeGrant(accountId: string, actor: ActAsGrantActor): Promise<{ target_email: string; before: string[] }> {
    return prisma.$transaction(async (tx) => {
        await assertSystemCaller(tx, actor.id);
        const grantee = await lockGrantee(tx, accountId);
        const before = await readRows(tx, accountId);
        if (before.length === 0) throw new NotFoundError("Act-as grant tidak ditemukan");
        await tx.actAsGrantDivision.deleteMany({ where: { account_id: accountId } });
        return { target_email: grantee.email, before: before.map((row) => row.division.name) };
    });
}

const CONTROL_CHARACTERS = /[\u0000-\u001f\u007f]/g;
const LOG_LINE_MAX = 255; // LoggingActivity.description; the logger cuts the text here.
const LIST_SEPARATOR = ", ";
const PART_MARKER_MAX = " (999/999)".length;

/** Packs names into groups whose joined text fits `room`. A name longer than `room` is split. */
function packNames(names: string[], room: number): string[] {
    const groups: string[] = [];
    let current = "";
    for (const name of names) {
        for (let start = 0; start < Math.max(name.length, 1); start += room) {
            const piece = name.slice(start, start + room);
            const joined = current === "" ? piece : `${current}${LIST_SEPARATOR}${piece}`;
            if (current !== "" && (joined.length > room || start > 0)) {
                groups.push(current);
                current = piece;
            } else {
                current = joined;
            }
        }
    }
    if (current !== "") groups.push(current);
    return groups;
}

/**
 * Activity log lines for a Division set (S14, Q23). Each line is sized by its full rendered text
 * (heading, email, phase, part marker, names) and holds at most 255 characters, so the logger never
 * cuts a name list. A longer set continues in numbered lines.
 */
export function grantLogLines(heading: string, email: string, phase: "sebelum" | "sesudah", names: string[]): string[] {
    const clean = names.map((name) => name.replace(CONTROL_CHARACTERS, " "));
    const prefix = (part: string) => `${heading} ${email} ${phase}${part}: `;
    if (clean.length === 0) return [`${prefix("")}-`];

    const single = packNames(clean, LOG_LINE_MAX - prefix("").length);
    if (single.length === 1) return [`${prefix("")}${single[0]}`];

    const groups = packNames(clean, LOG_LINE_MAX - prefix(" ".repeat(PART_MARKER_MAX)).length);
    return groups.map((group, index) => `${prefix(` (${index + 1}/${groups.length})`)}${group}`);
}
