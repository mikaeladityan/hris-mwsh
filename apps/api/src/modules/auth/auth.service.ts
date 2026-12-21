import { createHash } from "node:crypto";
import prisma from "../../config/prisma.js";
import { env } from "../../config/env.js";
import { verifyPassword } from "../../lib/password.js";
import {
    encryptAccess,
    encryptRefresh,
    decryptRefresh,
    newJti,
    newFamilyId,
} from "../../lib/paseto.js";
import { UnauthorizedError, TooManyRequestsError } from "../../lib/errors.js";
import { redisClient } from "../../config/redis.js";
import { countWithinWindow } from "../../lib/rate-counter.js";
import { logger } from "../../lib/logger.js";
import { accountTokenIssuedAt, lockAccountSessions } from "../../lib/account-session-lock.js";
import { ResponseAuthMeSchema } from "./auth.schema.js";
import type { RequestLoginDTO, DeviceMeta } from "./auth.schema.js";
import type { RefreshClaims } from "../../lib/paseto.js";
import type { Prisma } from "@prisma/client";

const SESSION_ROLE_SELECT = {
    slug: true,
    permissions: true,
    division: { select: { name: true, slug: true } },
    position: { select: { name: true, slug: true, is_system: true } },
} satisfies Prisma.RoleSelect;

type SessionRole = Prisma.RoleGetPayload<{ select: typeof SESSION_ROLE_SELECT }>;

// The session shape stays as before #109 (plan refinement 1): `role` is the Role
// slug, `position` and `division` are the master names. The FE builds the display name.
function sessionAccess(role: SessionRole) {
    return {
        role: role.slug,
        position: { name: role.position.name, slug: role.position.slug },
        division: role.division,
        permissions: role.permissions,
        is_system: role.position.is_system,
    };
}

type RefreshAccount = Prisma.AccountGetPayload<{
    include: { role: { select: { slug: true; permissions: true; position: { select: { is_system: true } } } } };
}>;

/** Revoked/rotated credentials must not spend the active account's rate-limit quota. */
export async function getActiveRefreshRateLimitAccount(claims: RefreshClaims): Promise<string | null> {
    const record = await prisma.refreshToken.findFirst({
        where: {
            jti: claims.jti, account_id: claims.sub, family_id: claims.fid,
            revoked_at: null, replaced_by_id: null, expires_at: { gt: new Date() },
            account: { status: "ACTIVE" },
        },
        select: { account_id: true },
    });
    return record?.account_id ?? null;
}

const LOGIN_ATTEMPT_MAX = 10;
const LOGIN_IP_ATTEMPT_MAX = 30;
const LOGIN_ATTEMPT_WINDOW_SEC = 900; // 15 minutes
const DUMMY_PASSWORD_HASH = "$argon2id$v=19$m=65536,t=2,p=1$in3ZgqmlC1k7r8E5eaS5cELWSzE3Y9B5AFIDNebF8yA$5ZVSHIuDDJwFObLtppPuPjnKSvLCRvuHkjF7AA5MbR0";

const hashKeyPart = (value: string): string =>
    createHash("sha256").update(value).digest("hex");

const loginAttemptKey = (email: string, ip: string): string =>
    `login_attempts:${hashKeyPart(`${email}\0${ip}`)}`;

const loginIpAttemptKey = (ip: string): string =>
    `login_attempts:ip:${hashKeyPart(ip)}`;

async function assertLoginRateLimit(key: string, max: number): Promise<void> {
    const { count: attempts } = await countWithinWindow(key, LOGIN_ATTEMPT_WINDOW_SEC);
    if (attempts > max) {
        throw new TooManyRequestsError("Too many login attempts. Try again later.");
    }
}

function assertActiveAccount<T extends { status: string }>(
    account: T | null,
): asserts account is T & { status: "ACTIVE" } {
    if (!account || account.status !== "ACTIVE") {
        throw new UnauthorizedError("Invalid credentials");
    }
}

export async function login(input: RequestLoginDTO, device: DeviceMeta) {
    const attemptKey = loginAttemptKey(input.email, device.ip);
    await assertLoginRateLimit(attemptKey, LOGIN_ATTEMPT_MAX);
    await assertLoginRateLimit(loginIpAttemptKey(device.ip), LOGIN_IP_ATTEMPT_MAX);

    const account = await prisma.account.findUnique({
        where: { email: input.email },
        include: {
            role: { select: SESSION_ROLE_SELECT },
            user: true,
        },
    });

    const valid = await verifyPassword(account?.password ?? DUMMY_PASSWORD_HASH, input.password);
    assertActiveAccount(account);
    if (!valid) {
        throw new UnauthorizedError("Invalid credentials");
    }

    const jti = newJti();
    const familyId = newFamilyId();
    const expiresAt = new Date(Date.now() + env.REFRESH_TOKEN_TTL_SEC * 1000);

    // D14 (r2a-F1): the password check above is slow and runs outside the lock. The token is created under the account
    // lock that suspend, password reset, role change, and refresh take, after the account is read again. A suspend,
    // a password change, or a Role change that committed in between is seen here, and no token is created for it.
    // The Role is read and the access token issue time is taken under the lock (L168): a Role change that waits for
    // the lock takes its revocation time after `issuedAt`, so its revocation entry ends this token.
    const { current, issuedAt } = await prisma.$transaction(async (tx) => {
        await lockAccountSessions(tx, account.id);
        const row = await tx.account.findUnique({
            where: { id: account.id },
            include: { role: { select: SESSION_ROLE_SELECT }, user: true },
        });
        assertActiveAccount(row);
        if (row.password !== account.password) throw new UnauthorizedError("Invalid credentials");
        // BR4b: `iat` comes from the Postgres clock, at least 1 ms after the account revocation time.
        const issuedAt = (await accountTokenIssuedAt(tx, row.id)) ?? new Date();
        await tx.refreshToken.create({
            data: {
                jti,
                family_id: familyId,
                account_id: row.id,
                expires_at: expiresAt,
                user_agent: device.userAgent.slice(0, 500),
                ip: device.ip,
            },
        });
        return { current: row, issuedAt };
    });

    // Reset the attempt counter only for a login that produced a session
    await redisClient.del(attemptKey);

    const access = sessionAccess(current.role);

    const [accessToken, refreshToken] = await Promise.all([
        encryptAccess({ sub: current.id, role: access.role, perms: access.permissions, is_system: access.is_system, email: current.email, fid: familyId }, { issuedAt }),
        encryptRefresh({ sub: current.id, jti, fid: familyId }),
    ]);

    return {
        user: {
            id: current.id,
            email: current.email,
            status: current.status,
            ...access,
            profile: {
                first_name: current.user?.first_name ?? "",
                last_name: current.user?.last_name ?? null,
                photo: current.user?.photo ?? null,
            },
        },
        accessToken,
        refreshToken,
        accessTokenExpiresIn: env.ACCESS_TOKEN_TTL_SEC,
        refreshTokenExpiresIn: env.REFRESH_TOKEN_TTL_SEC,
    };
}

export async function refresh(rawToken: string | undefined, device: DeviceMeta) {
    if (!rawToken) throw new UnauthorizedError("Refresh token required");

    let claims: Awaited<ReturnType<typeof decryptRefresh>>;
    try {
        claims = await decryptRefresh(rawToken);
    } catch (error) {
        logger.debug("Refresh token decryption failed", {
            error: error instanceof Error ? error.name : "UnknownError",
        });
        throw new UnauthorizedError("Invalid refresh token");
    }

    const record = await prisma.refreshToken.findUnique({ where: { jti: claims.jti } });
    if (!record) throw new UnauthorizedError("Refresh token not recognized");

    // Reject tokens at or before the exact expiry boundary.
    if (record.expires_at <= new Date()) {
        throw new UnauthorizedError("Refresh token expired");
    }

    const newJtiValue = newJti();
    const newExpiresAt = new Date(Date.now() + env.REFRESH_TOKEN_TTL_SEC * 1000);

    let reuseDetected = false;
    let rotated: { account: RefreshAccount | null; issuedAt: Date } | undefined;

    // C2: Atomic rotate inside $transaction — prevents TOCTOU race on concurrent refresh requests.
    // updateMany guards on revoked_at/replaced_by_id; count=0 means token already used → reuse.
    await prisma.$transaction(async (tx) => {
        // D14: rotation, logout, and every revocation of this account take the same lock (b6-F1).
        await lockAccountSessions(tx, record.account_id);
        const revoked = await tx.refreshToken.updateMany({
            where: { jti: claims.jti, revoked_at: null, replaced_by_id: null },
            data: { revoked_at: new Date() },
        });
        if (revoked.count === 0) {
            await tx.refreshToken.updateMany({
                where: { family_id: claims.fid, revoked_at: null },
                data: { revoked_at: new Date() },
            });
            reuseDetected = true;
            return;
        }
        // L168: read the Role and take the access token issue time under the account lock. A Role change or suspend
        // that waits for the lock takes its revocation time after `issuedAt`, so its entry ends the token minted here.
        const account = await tx.account.findUnique({
            where: { id: record.account_id },
            include: { role: { select: { slug: true, permissions: true, position: { select: { is_system: true } } } } },
        });
        // BR4b: `iat` comes from the Postgres clock, at least 1 ms after the account revocation time. No account row
        // means the token is refused below; the issue time then no longer matters.
        const issuedAt = (await accountTokenIssuedAt(tx, record.account_id)) ?? new Date();
        rotated = { account, issuedAt };
        const created = await tx.refreshToken.create({
            data: {
                jti: newJtiValue,
                family_id: claims.fid,
                account_id: record.account_id,
                expires_at: newExpiresAt,
                user_agent: device.userAgent.slice(0, 500),
                ip: device.ip,
            },
        });
        await tx.refreshToken.update({
            where: { id: record.id },
            data: { replaced_by_id: created.id },
        });
        return created;
    });

    if (reuseDetected) {
        throw new UnauthorizedError("Refresh token reuse detected");
    }

    if (!rotated) throw new UnauthorizedError("Invalid refresh token");
    const { account, issuedAt } = rotated;

    try {
        assertActiveAccount(account);
    } catch (error) {
        await prisma.$transaction(async (tx) => {
            await lockAccountSessions(tx, record.account_id);
            await tx.refreshToken.updateMany({
                where: { family_id: claims.fid, revoked_at: null },
                data: { revoked_at: new Date() },
            });
        });
        throw error;
    }

    const [accessToken, refreshToken] = await Promise.all([
        encryptAccess({
            sub: account.id,
            role: account.role.slug,
            perms: account.role.permissions,
            is_system: account.role.position.is_system,
            email: account.email,
            fid: claims.fid,
        }, { issuedAt }),
        encryptRefresh({ sub: account.id, jti: newJtiValue, fid: claims.fid }),
    ]);

    return {
        accessToken,
        refreshToken,
        accountId: account.id,
        accessTokenExpiresIn: env.ACCESS_TOKEN_TTL_SEC,
        refreshTokenExpiresIn: env.REFRESH_TOKEN_TTL_SEC,
    };
}

export async function logout(rawToken: string | undefined): Promise<string | undefined> {
    if (!rawToken) return;
    // M3: Only catch decode errors — DB failures must propagate (user must know logout failed)
    let payload: Awaited<ReturnType<typeof decryptRefresh>>;
    try {
        payload = await decryptRefresh(rawToken);
    } catch (error) {
        logger.debug("Refresh token decryption failed", {
            error: error instanceof Error ? error.name : "UnknownError",
        });
        return; // Invalid token — treat as already logged out
    }
    type TokenRow = Awaited<ReturnType<typeof prisma.refreshToken.findUnique>>;
    // Only the family and account named by the authentic token are ever touched.
    const ownsFamily = (row: NonNullable<TokenRow>): boolean => row.family_id === payload.fid && row.account_id === payload.sub;
    const isCurrent = (row: TokenRow): boolean =>
        row !== null &&
        ownsFamily(row) &&
        row.revoked_at === null &&
        row.replaced_by_id === null &&
        row.expires_at > new Date();

    // The repair condition (r5-g1-F1): the token is authentic, its own row is not expired, and its family has no
    // active row. Then every row of the family is revoked, whether or not this token was rotated first. The family
    // has no entry outside the database, so nothing else is written. A rotated token of a family that still has an
    // active row changes nothing: a stale token must not end the live session.
    // This early read takes no lock and cannot race with a refresh: a refresh needs an active row of the family
    // to rotate, so a family with no active row never gets one again (a token of a revoked family only triggers
    // reuse detection, which revokes itself). The transaction below decides under the lock.
    const record = await prisma.refreshToken.findUnique({ where: { jti: payload.jti } });
    if (!record) return;
    if (!isCurrent(record)) return;

    // D14 (b6-F1): serialize with refresh and every other revocation of this account, then read the token again.
    // A refresh that committed while this request waited has rotated the token: the logout still applies to its
    // family, because the token was current when the request arrived. A family with no active row left is a no-op
    // in the database (r5-g1-F1).
    const outcome = await prisma.$transaction(async (tx): Promise<{ email?: string; repair: boolean }> => {
        await lockAccountSessions(tx, record.account_id);
        const again = await tx.refreshToken.findUnique({ where: { jti: payload.jti } });
        if (!again || !ownsFamily(again) || again.expires_at <= new Date()) return { repair: false };
        const account = await tx.account.findUnique({ where: { id: record.account_id } });
        if (!account) return { repair: false };
        // C3: Revoke instead of delete: reuse detection needs the row until it expires. The cleanup job
        // deletes the row REFRESH_TOKEN_RETENTION_DAYS (default 30) after expires_at.
        const { count } = await tx.refreshToken.updateMany({
            where: { family_id: record.family_id, account_id: record.account_id, revoked_at: null },
            data: { revoked_at: new Date() },
        });
        // Under the lock, count 0 means the family had no active row: an earlier request revoked it, and the logout
        // is not a second LOGOUT event.
        return count === 0 ? { repair: true } : { email: account.email, repair: true };
    });
    if (!outcome.repair) return;
    if (outcome.email === undefined) return;
    return outcome.email;
}

export async function me(sub: string) {
    const account = await prisma.account.findUnique({
        where: { id: sub },
        include: {
            user: true,
            role: { select: SESSION_ROLE_SELECT },
        },
    });

    assertActiveAccount(account);

    return ResponseAuthMeSchema.parse({
        account: {
            id: account.id,
            email: account.email,
            status: account.status,
            ...sessionAccess(account.role),
            profile: {
                first_name: account.user?.first_name ?? "",
                last_name: account.user?.last_name ?? null,
                photo: account.user?.photo ?? null,
            },
            created_at: account.created_at.toISOString(),
        },
    });
}
