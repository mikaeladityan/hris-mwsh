import { afterAll, beforeAll, describe, expect, test } from "bun:test";
import app from "../../app.js";
import prisma from "../../config/prisma.js";
import { lockAccountSessions, stampAccountRevocation } from "../../lib/account-session-lock.js";
import { decryptAccess } from "../../lib/paseto.js";
import { hashPassword } from "../../lib/password.js";
import { changePassword } from "../../modules/application/me/me.service.js";
import { changeRole, changeStatus, resetPassword } from "../../modules/application/user/user.service.js";
import { assignRole } from "../../modules/application/rbac/account/account.service.js";
import { login, refresh } from "../../modules/auth/auth.service.js";
import { cleanupRbacFixtures, createRoleFixture, type RoleFixture } from "../fixtures/rbac.js";
import { TEST_SUPERADMIN_ID } from "../setup.js";

// BR3, BR4b; AC10, AC26 (docs/plans/2026-11-24-auth-credential-hardening.md).
// BR3: every revocation site writes the account revocation time in its own transaction, under the account lock,
// from the Postgres clock. BR4b: login and refresh issue `iat` at least 1 ms after that time.
const PREFIX = `rvk-${Date.now()}`;
const PASSWORD = "OldSecret1!";
const ACTOR = TEST_SUPERADMIN_ID;
const DEVICE = { ip: "127.0.0.1", userAgent: "bun-test" };
// The account revocation time is set this far ahead of the host clock, so a token issued from the host clock is
// clearly too early (BR4b covers clock skew between the API host and Postgres).
const AHEAD_MS = 50;

let regular: RoleFixture;
let destination: RoleFixture;

const newAccount = async (key: string): Promise<string> =>
    (
        await prisma.account.create({
            data: {
                email: `${PREFIX}-${key}@test.local`,
                password: await hashPassword(PASSWORD),
                status: "ACTIVE",
                role_id: regular.roleId,
                user: { create: { first_name: key, last_name: null } },
            },
            select: { id: true },
        })
    ).id;

// Read the epoch from Postgres, not through the Prisma model: the model returns a `timestamptz` shifted by the
// session time zone in this environment, and the token `iat` is a true instant.
const revokedAtOf = async (accountId: string): Promise<Date | null> => {
    const rows = await prisma.$queryRaw<Array<{ epoch: number | null }>>`
        SELECT extract(epoch FROM sessions_revoked_at) AS epoch FROM accounts WHERE id = ${accountId}`;
    const epoch = rows[0]?.epoch;
    return epoch === null || epoch === undefined ? null : new Date(Math.round(Number(epoch) * 1000));
};

/** Set the revocation time ahead of the host clock (a skewed Postgres clock); returns the stored time. */
const revokeAheadOfHostClock = async (accountId: string): Promise<Date> => {
    await prisma.$executeRaw`
        UPDATE accounts
        SET sessions_revoked_at = clock_timestamp() + make_interval(secs => ${AHEAD_MS}::float8 / 1000)
        WHERE id = ${accountId}`;
    return (await revokedAtOf(accountId)) ?? new Date(0);
};

beforeAll(async () => {
    regular = await createRoleFixture(PREFIX, "regular");
    destination = await createRoleFixture(PREFIX, "destination");
});

afterAll(async () => {
    await prisma.account.deleteMany({ where: { email: { startsWith: PREFIX } } });
    await cleanupRbacFixtures(PREFIX);
});

describe("every revocation site stamps the account in its own transaction (BR3)", () => {
    test("a password change stamps the account", async () => {
        const id = await newAccount("password-change");
        expect(await revokedAtOf(id)).toBeNull();

        await changePassword(id, { current_password: PASSWORD, new_password: "NewSecret1!" });

        const revokedAt = await revokedAtOf(id);
        expect(revokedAt).not.toBeNull();
        expect(revokedAt!.getTime()).toBeGreaterThan(0);
    });

    test("a password reset stamps the account", async () => {
        const id = await newAccount("password-reset");

        await resetPassword(id, "ResetSecret1!", ACTOR);

        expect(await revokedAtOf(id)).not.toBeNull();
    });

    test("a role change stamps the account", async () => {
        const id = await newAccount("role-change");

        await changeRole(id, { role_id: destination.roleId }, ACTOR);

        expect(await revokedAtOf(id)).not.toBeNull();
    });

    test("a suspend stamps the account and a reactivation keeps the value", async () => {
        const id = await newAccount("status");

        await changeStatus(id, { status: "SUSPENDED" }, ACTOR);
        const suspendedAt = await revokedAtOf(id);
        expect(suspendedAt).not.toBeNull();

        await changeStatus(id, { status: "ACTIVE" }, ACTOR);
        expect((await revokedAtOf(id))!.getTime()).toBe(suspendedAt!.getTime());
    });

    test("a role assignment stamps the account", async () => {
        const id = await newAccount("role-assignment");

        await assignRole(id, destination.roleId, ACTOR);

        expect(await revokedAtOf(id)).not.toBeNull();
    });

    test("a rolled back transaction leaves the revocation time unchanged (AC10)", async () => {
        const id = await newAccount("rollback");
        await prisma.$executeRaw`UPDATE accounts SET sessions_revoked_at = clock_timestamp() WHERE id = ${id}`;
        const before = await revokedAtOf(id);
        expect(before).not.toBeNull();

        await expect(
            prisma.$transaction(async (tx) => {
                await lockAccountSessions(tx, id);
                await stampAccountRevocation(tx, id);
                throw new Error("rollback");
            }),
        ).rejects.toThrow("rollback");

        expect((await revokedAtOf(id))!.getTime()).toBe(before!.getTime());
    });
});

describe("login and refresh take iat from the Postgres clock (BR4b, AC26)", () => {
    const callMe = (accessToken: string) =>
        app.request("/api/app/me", { headers: { Authorization: `Bearer ${accessToken}` } });

    test("a login in the same millisecond as the revocation issues a later iat", async () => {
        const id = await newAccount("login-iat");
        const revokedAt = await revokeAheadOfHostClock(id);

        const session = await login({ email: `${PREFIX}-login-iat@test.local`, password: PASSWORD }, DEVICE);

        // Wait until the revocation time (ahead of the host clock) is in the past, so PASETO accepts the `iat` and
        // `authenticate` can answer with 200.
        await Bun.sleep(AHEAD_MS + 20);
        const { iat } = await decryptAccess(session.accessToken);
        expect(Date.parse(iat!)).toBeGreaterThanOrEqual(revokedAt.getTime() + 1);
        expect((await callMe(session.accessToken)).status).toBe(200);
    });

    test("a refresh in the same millisecond as the revocation issues a later iat", async () => {
        const id = await newAccount("refresh-iat");
        const session = await login({ email: `${PREFIX}-refresh-iat@test.local`, password: PASSWORD }, DEVICE);

        const revokedAt = await revokeAheadOfHostClock(id);
        const rotated = await refresh(session.refreshToken, DEVICE);

        await Bun.sleep(AHEAD_MS + 20);
        const { iat } = await decryptAccess(rotated.accessToken);
        expect(Date.parse(iat!)).toBeGreaterThanOrEqual(revokedAt.getTime() + 1);
        expect((await callMe(rotated.accessToken)).status).toBe(200);
    });
});
