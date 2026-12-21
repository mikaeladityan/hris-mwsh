import type { MiddlewareHandler } from "hono";
import type { STATUS } from "@prisma/client";
import prisma from "../config/prisma.js";
import { decryptAccess, decryptExpiredActAs, type AccessClaims } from "../lib/paseto.js";
import { UnauthorizedError } from "../lib/errors.js";
import { logger } from "../lib/logger.js";
import { isEligibleTarget } from "../lib/rbac/act-as-scope.js";
import { endActAsSessionLogged, readActAsSession } from "../lib/rbac/act-as-session.js";
import type { RequestUser } from "../types/index.js";

/** The token account as read by `authenticate`: the actor for an act-as token (N1). */
export type AuthAccount = { id: string; status: STATUS };
type AuthState = { status: STATUS; revoked: boolean | null; family_live: boolean | null };

const actAsEnded = () => new UnauthorizedError("Sesi act-as telah berakhir", "ACT_AS_ENDED");

/**
 * Resolves an act-as token (ADR 0007, BR6, BR10): the Redis session must exist with the same sid,
 * and the grant, Division, rank, and status checks must still hold. The target's permission keys
 * come from the database; the token's own `perms` and `is_system` are never used.
 * Every failure answers 401 ACT_AS_ENDED. A Redis failure fails closed.
 */
async function resolveActAs(claims: AccessClaims & { act: NonNullable<AccessClaims["act"]> }): Promise<RequestUser> {
    const { act } = claims;
    let session;
    try {
        session = await readActAsSession(act.sub);
    } catch (error) {
        logger.error("Act-as session read failed", { error });
        throw actAsEnded();
    }
    if (!session || session.sid !== act.sid || session.target_account_id !== claims.sub) throw actAsEnded();
    // Past `expires_at`: refuse, but keep the key. The web app ends it and writes the end entry (BR11).
    if (Date.parse(session.expires_at) <= Date.now()) throw actAsEnded();

    const eligible = await isEligibleTarget(act.sub, claims.sub);
    const target = eligible
        ? await prisma.account.findUnique({
            where: { id: claims.sub },
            select: { email: true, role: { select: { slug: true, permissions: true } } },
        })
        : null;
    if (!target) {
        try {
            await endActAsSessionLogged({ actorId: act.sub, actorEmail: act.email, targetEmail: claims.email, sid: act.sid, reason: "tidak berhak lagi" });
        } catch (error) {
            logger.error("Act-as end after a failed check did not complete", { error });
        }
        throw actAsEnded();
    }

    return {
        id: claims.sub,
        role: target.role.slug,
        perms: target.role.permissions,
        is_system: false,
        email: target.email,
        act: { id: act.sub, email: act.email, sid: act.sid },
    };
}

/**
 * BR9, BR11: an act-as token past its `exp` still ends its own session, so the cleanup does not
 * depend on the web app. Only the call whose compare-and-delete wins writes the end entry, and the
 * delete matches the `sid` of this token. A token that is not an expired act-as token falls through
 * to the normal 401. A Redis failure also falls through, to the same 401.
 */
async function endExpiredActAs(token: string): Promise<void> {
    let claims;
    try {
        claims = await decryptExpiredActAs(token);
    } catch {
        return;
    }
    try {
        await endActAsSessionLogged({
            actorId: claims.act.sub, actorEmail: claims.act.email, targetEmail: claims.email, sid: claims.act.sid, reason: "waktu habis",
        });
    } catch (error) {
        logger.error("Act-as end after an expired token did not complete", { error });
    }
    throw actAsEnded();
}

/**
 * S2 of docs/reviews/2026-11-24-auth-credential-hardening-be-security.md: `iat` reaches the statement only when it is a
 * timestamp. A value Postgres cannot read would raise 22007 and turn a forged claim into a 500, so it answers 401 here
 * instead. `undefined` keeps the BR4 meaning of "no iat": issued at the epoch, so an account revocation ends it.
 */
export function parseIssuedAt(iat: string | undefined): string | null {
    if (iat === undefined) return null;
    const ms = Date.parse(iat);
    if (Number.isNaN(ms)) throw new UnauthorizedError("Invalid or expired access token");
    return new Date(ms).toISOString();
}

/**
 * BR4, BR4a, BR5 (ADR 0010): one statement answers whether the token may pass. Postgres is the only authority,
 * so no Redis entry takes part and a Redis failure neither ends nor keeps a token. The timestamp crosses the
 * boundary as an ISO string with an explicit cast, so the session time zone of the connection cannot shift it.
 *
 * `revoked` is true when the `iat` of the token is at or before the revocation time of the account, and a token
 * without `iat` counts as issued at the epoch. `family_live` is true when the token names no family, or when that
 * family still has a row that is neither revoked nor expired. `refresh_tokens.expires_at` is a `timestamp` without
 * time zone and holds the UTC wall clock, so it compares against `now()` in UTC, not in the session time zone.
 */

async function readAuthState(accountId: string, issuedAt: string | undefined, fid: string | undefined): Promise<AuthState | null> {
    const issued = parseIssuedAt(issuedAt);
    const rows = await prisma.$queryRaw<AuthState[]>`
        SELECT a.status,
               (COALESCE(${issued}::timestamptz, 'epoch'::timestamptz) <= a.sessions_revoked_at) AS revoked,
               (${fid ?? null}::text IS NULL OR EXISTS (
                   SELECT 1 FROM refresh_tokens r
                   WHERE r.family_id = ${fid ?? null}::text
                     AND r.account_id = a.id
                     AND r.revoked_at IS NULL
                     AND r.expires_at > (now() AT TIME ZONE 'UTC')
               )) AS family_live
        FROM accounts a
        WHERE a.id = ${accountId}`;
    return rows[0] ?? null;
}

export const authenticate: MiddlewareHandler<{
    Variables: { user: RequestUser; authAccount: AuthAccount };
}> = async (c, next) => {
    const authHeader = c.req.header("Authorization");
    if (!authHeader || !authHeader.startsWith("Bearer ")) {
        throw new UnauthorizedError("Bearer token required");
    }

    const token = authHeader.slice(7).trim();
    if (!token) throw new UnauthorizedError("Empty bearer token");

    let claims: AccessClaims;
    try {
        claims = await decryptAccess(token);
    } catch {
        await endExpiredActAs(token);
        throw new UnauthorizedError("Invalid or expired access token");
    }

    // An act-as token is checked against the real actor, so the actor's revocation ends the act-as token too.
    const accountId = claims.act ? claims.act.sub : claims.sub;
    const state = await readAuthState(accountId, claims.iat, claims.fid);
    if (!state || state.revoked || !state.family_live) {
        throw new UnauthorizedError("Invalid or expired access token");
    }
    c.set("authAccount", { id: accountId, status: state.status });

    if (claims.act) {
        c.set("user", { ...(await resolveActAs({ ...claims, act: claims.act })), ...(claims.iat ? { iat: claims.iat } : {}) });
    } else {
        c.set("user", {
            id: claims.sub,
            role: claims.role,
            perms: claims.perms,
            is_system: claims.is_system,
            email: claims.email,
            ...(claims.fid ? { fid: claims.fid } : {}),
            ...(claims.iat ? { iat: claims.iat } : {}),
        });
    }

    await next();
};
