import { createHash } from "node:crypto";
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, spyOn, test } from "bun:test";
import app from "../../app.js";
import prisma from "../../config/prisma.js";
import { redisClient } from "../../config/redis.js";
import { lockAccountSessions } from "../../lib/account-session-lock.js";
import { hashPassword } from "../../lib/password.js";
import { decryptAccess, decryptRefresh, encryptAccess } from "../../lib/paseto.js";
import { cleanupRbacFixtures, createAccountFixture, createRoleFixture, type RoleFixture } from "../fixtures/rbac.js";
import { TEST_SUPERADMIN_ID } from "../setup.js";

// BR4, BR4a, BR5, BR5a; AC6–AC9, AC18–AC20, AC23 (docs/plans/2026-11-24-auth-credential-hardening.md).
// The database is the only authority for access token revocation: one statement in `authenticate` reads the
// revocation time and status of the account and the liveness of the token family. No Redis entry takes part.
const PREFIX = `accrev${Date.now()}`;
const PASSWORD = "Password1!";
const json = { "Content-Type": "application/json" };
let counter = 0;
let roleA: RoleFixture;
let roleB: RoleFixture;
let superToken: string;

beforeAll(async () => {
    roleA = await createRoleFixture(PREFIX, "a", { permissions: ["user:read"] });
    roleB = await createRoleFixture(PREFIX, "b", { permissions: ["user:read"] });
    superToken = await encryptAccess({ sub: TEST_SUPERADMIN_ID, role: "superadmin", perms: [], is_system: true, email: "superadmin@test.local" });
});
beforeEach(async () => {
    // Every login here comes from the same test IP (127.0.0.1). The serial run flushes Redis once, not per file, so
    // logins of earlier files count against the per-IP limit of 30 per 15 minutes. Clear the login counters first.
    const keys = await redisClient.keys("login_attempts:*");
    if (keys.length > 0) await redisClient.del(...keys);
});
afterEach(() => {
    spies.forEach((spy) => spy.mockRestore());
    spies.length = 0;
});
afterAll(async () => {
    await cleanupRbacFixtures(PREFIX);
});
const spies: Array<{ mockRestore: () => void }> = [];
// Redis down for the revocation read: the request must still pass (BR5, AC23).
const breakRevocationRead = () => {
    const spy = spyOn(redisClient, "mget").mockImplementation(() => Promise.reject(new Error("redis down")));
    spies.push(spy);
    return spy;
};

async function newAccount(roleId = roleA.roleId) {
    counter += 1;
    const id = await createAccountFixture(PREFIX, `u${counter}`, roleId);
    const email = `${PREFIX}-u${counter}@test.local`;
    await prisma.account.update({ where: { id }, data: { password: await hashPassword(PASSWORD), status: "ACTIVE" } });
    return { id, email };
}
const post = (path: string, body: object, headers: Record<string, string> = {}) =>
    app.request(`/api/auth${path}`, { method: "POST", headers: { ...json, ...headers }, body: JSON.stringify(body) });
async function login(email: string) {
    const res = await post("/login", { email, password: PASSWORD });
    expect(res.status).toBe(200);
    const { data } = (await res.json()) as { data: { accessToken: string } };
    const refreshToken = /REFRESH-TOKEN=([^;]+)/.exec(res.headers.get("set-cookie") ?? "")?.[1] ?? "";
    return { accessToken: data.accessToken, refreshToken };
}
const protectedCall = (token: string) => app.request("/api/app/me", { headers: { Authorization: `Bearer ${token}` } });
const code = async (res: Response) => ((await res.json()) as { code?: string }).code;
const revokeNow = (accountId: string) =>
    prisma.$executeRaw`UPDATE accounts SET sessions_revoked_at = clock_timestamp() WHERE id = ${accountId}`;
const changeRoleViaApi = (id: string, roleId: string) =>
    app.request(`/api/app/rbac/accounts/${id}/role`, {
        method: "PATCH", headers: { Authorization: `Bearer ${superToken}`, ...json }, body: JSON.stringify({ role_id: roleId }),
    });

describe("BR4: an account revocation ends the access tokens issued at or before it", () => {
    test("a password change of the account ends the earlier tokens (AC6)", async () => {
        const { email } = await newAccount();
        const session = await login(email);
        expect((await protectedCall(session.accessToken)).status).toBe(200);

        const res = await app.request("/api/app/me/password", {
            method: "PATCH", headers: { Authorization: `Bearer ${session.accessToken}`, ...json },
            body: JSON.stringify({ current_password: PASSWORD, new_password: "NewPassword2!", confirm_password: "NewPassword2!" }),
        });
        expect([200, 204]).toContain(res.status);

        expect((await protectedCall(session.accessToken)).status).toBe(401);
    });

    test("an admin password reset ends the earlier tokens (AC7)", async () => {
        const { id, email } = await newAccount();
        const session = await login(email);
        expect((await protectedCall(session.accessToken)).status).toBe(200);

        const res = await app.request(`/api/app/users/${id}/reset-password`, {
            method: "POST", headers: { Authorization: `Bearer ${superToken}`, ...json }, body: JSON.stringify({ password: "ResetSecret1!" }),
        });
        expect(res.status).toBe(200);

        expect((await protectedCall(session.accessToken)).status).toBe(401);
    });

    test("a suspend ends the earlier tokens, and a reactivation keeps them ended", async () => {
        const { id, email } = await newAccount();
        const session = await login(email);
        const status = (status: string) => app.request(`/api/app/users/${id}/status`, {
            method: "PATCH", headers: { Authorization: `Bearer ${superToken}`, ...json }, body: JSON.stringify({ status }),
        });

        expect((await status("SUSPENDED")).status).toBe(200);
        expect((await protectedCall(session.accessToken)).status).toBe(401);

        expect((await status("ACTIVE")).status).toBe(200);
        expect((await protectedCall(session.accessToken)).status).toBe(401);
    });

    test("a role change through the RBAC account route ends the earlier tokens; a new login works", async () => {
        const { id, email } = await newAccount();
        const session = await login(email);
        expect((await protectedCall(session.accessToken)).status).toBe(200);

        expect((await changeRoleViaApi(id, roleB.roleId)).status).toBe(200);

        expect((await protectedCall(session.accessToken)).status).toBe(401);
        const fresh = await login(email);
        expect((await protectedCall(fresh.accessToken)).status).toBe(200);
    });

    test("a token issued after the account revocation stays valid; an older one ends (AC8)", async () => {
        const { id, email } = await newAccount();
        const older = await encryptAccess({ sub: id, role: "a", perms: [], is_system: false, email });
        await revokeNow(id);
        await Bun.sleep(10);
        const newer = await encryptAccess({ sub: id, role: "a", perms: [], is_system: false, email });

        expect((await protectedCall(older)).status).toBe(401);
        expect((await protectedCall(newer)).status).toBe(200);
    });

    test("an act-as token ends when the actor's password is reset (AC9)", async () => {
        const actor = await newAccount();
        const target = await newAccount();
        const actAsToken = await encryptAccess({
            sub: target.id, role: "a", perms: [], is_system: false, email: target.email,
            act: { sub: actor.id, email: actor.email, sid: `${PREFIX}-sid` },
        });
        expect((await code(await protectedCall(actAsToken)))).toBe("ACT_AS_ENDED");

        const res = await app.request(`/api/app/users/${actor.id}/reset-password`, {
            method: "POST", headers: { Authorization: `Bearer ${superToken}`, ...json }, body: JSON.stringify({ password: "ResetSecret1!" }),
        });
        expect(res.status).toBe(200);

        // The revocation check runs before the act-as session read, so the answer names the revoked token.
        expect((await protectedCall(actAsToken)).status).toBe(401);
        expect(await code(await protectedCall(actAsToken))).toBe("UNAUTHORIZED");
    });
});

describe("BR4a, BR5: a family without a live refresh row ends its access tokens, with no Redis entry", () => {
    test("200 before and 401 at once after POST /api/auth/logout, with no Redis read (AC18)", async () => {
        const { email } = await newAccount();
        const session = await login(email);
        expect((await protectedCall(session.accessToken)).status).toBe(200);
        const mget = spyOn(redisClient, "mget");
        const get = spyOn(redisClient, "get");

        expect((await post("/logout", { refreshToken: session.refreshToken })).status).toBe(200);

        expect((await protectedCall(session.accessToken)).status).toBe(401);
        expect(mget).not.toHaveBeenCalled();
        expect(get).not.toHaveBeenCalled();
    });

    test("another family of the same account keeps working after the first family logs out", async () => {
        const { email } = await newAccount();
        const first = await login(email);
        const second = await login(email);

        await post("/logout", { refreshToken: first.refreshToken });

        expect((await protectedCall(first.accessToken)).status).toBe(401);
        expect((await protectedCall(second.accessToken)).status).toBe(200);
    });

    test("refresh token reuse detection ends the access tokens of that family", async () => {
        const { email } = await newAccount();
        const session = await login(email);
        const cookie = (token: string) => ({ Cookie: `REFRESH-TOKEN=${token}` });
        expect((await post("/refresh", {}, cookie(session.refreshToken))).status).toBe(200);

        expect((await post("/refresh", {}, cookie(session.refreshToken))).status).toBe(401);

        expect((await protectedCall(session.accessToken)).status).toBe(401);
        const { fid } = await decryptRefresh(session.refreshToken);
        expect(await prisma.refreshToken.count({ where: { family_id: fid, revoked_at: null } })).toBe(0);
    });

    test("a rotated access token of the same family answers 200 (AC19)", async () => {
        const { email } = await newAccount();
        const session = await login(email);

        const res = await post("/refresh", {}, { Cookie: `REFRESH-TOKEN=${session.refreshToken}` });

        expect(res.status).toBe(200);
        const { data } = (await res.json()) as { data: { accessToken: string } };
        expect((await protectedCall(data.accessToken)).status).toBe(200);
    });

    test("a family whose rows only expired ends the token", async () => {
        const { id, email } = await newAccount();
        const fid = `${PREFIX}-expired`;
        await prisma.refreshToken.create({
            data: { jti: `${fid}-jti`, family_id: fid, account_id: id, expires_at: new Date(Date.now() - 60_000) },
        });
        const token = await encryptAccess({ sub: id, role: "a", perms: [], is_system: false, email, fid });

        expect((await protectedCall(token)).status).toBe(401);
    });

    test("a token without fid is checked by the account only", async () => {
        const { id, email } = await newAccount();
        const token = await encryptAccess({ sub: id, role: "a", perms: [], is_system: false, email });

        expect((await protectedCall(token)).status).toBe(200);
    });
});

describe("BR5: a Redis failure neither ends nor keeps a token", () => {
    test("a valid token answers 200 when Redis is down, not 503 (AC23)", async () => {
        const { email } = await newAccount();
        const session = await login(email);
        breakRevocationRead();

        const res = await protectedCall(session.accessToken);

        expect(res.status).toBe(200);
    });

    test("a password change answers 200 and ends the old token (AC20)", async () => {
        const { email } = await newAccount();
        const session = await login(email);

        const res = await app.request("/api/app/me/password", {
            method: "PATCH", headers: { Authorization: `Bearer ${session.accessToken}`, ...json },
            body: JSON.stringify({ current_password: PASSWORD, new_password: "NewPassword2!", confirm_password: "NewPassword2!" }),
        });

        expect([200, 204]).toContain(res.status);
        expect((await protectedCall(session.accessToken)).status).toBe(401);
    });
});

/** A live refresh row of the family, so a token with that `fid` passes the family check. */
async function createRefreshFamily(accountId: string, fid: string): Promise<string> {
    await prisma.refreshToken.create({
        data: { jti: `${fid}-${PREFIX}-jti`, family_id: fid, account_id: accountId, expires_at: new Date(Date.now() + 60_000) },
    });
    return fid;
}

// D14, L168: the revocation time and the token issue time are both taken under the account session lock.
describe("ordering under the account session lock", () => {
    // The route tests log in from 127.0.0.1; these tests add logins, so they reset that IP counter for later files.
    afterAll(async () => {
        await redisClient.del(`login_attempts:ip:${createHash("sha256").update("127.0.0.1").digest("hex")}`);
    });
    // Holds the account session lock until `release()`. The callers queue behind it.
    async function holdLock(accountId: string) {
        let release!: () => void;
        const gate = new Promise<void>((resolve) => { release = resolve; });
        let locked!: () => void;
        const ready = new Promise<void>((resolve) => { locked = resolve; });
        const held = prisma.$transaction(async (tx) => {
            await lockAccountSessions(tx, accountId);
            locked();
            await gate;
        }, { timeout: 30_000 });
        await ready;
        return { release, done: held };
    }
    // Waits until `count` requests queue on the advisory lock of the account (pg_locks, not granted).
    // The classid is ACCOUNT_SESSION_LOCK_NAMESPACE of lib/account-session-lock.ts. Postgres grants waiters in order.
    async function waitForLockWaiters(accountId: string, count: number) {
        for (let attempt = 0; attempt < 200; attempt += 1) {
            const rows = await prisma.$queryRaw<Array<{ waiting: bigint }>>`
                SELECT count(*) AS waiting FROM pg_locks
                WHERE locktype = 'advisory' AND NOT granted AND classid = 7302001
                  AND objid::bigint = (hashtext(${accountId}) & x'7fffffff'::int)::bigint + CASE WHEN hashtext(${accountId}) < 0 THEN 2147483648 ELSE 0 END`;
            if (Number(rows[0]?.waiting ?? 0) >= count) return;
            await Bun.sleep(25);
        }
        throw new Error(`Fewer than ${count} requests wait on the account session lock`);
    }

    test("a refresh that read the old Role before a waiting role change gets a token that ends with the role change", async () => {
        const { id, email } = await newAccount(roleA.roleId);
        const session = await login(email);
        const lock = await holdLock(id);

        const refreshing = post("/refresh", {}, { Cookie: `REFRESH-TOKEN=${session.refreshToken}` });
        await waitForLockWaiters(id, 1);
        const changing = changeRoleViaApi(id, roleB.roleId);
        await waitForLockWaiters(id, 2);
        lock.release();
        await lock.done;
        const refreshed = await refreshing;
        const changed = await changing;

        expect(refreshed.status).toBe(200);
        expect(changed.status).toBe(200);
        const { data } = (await refreshed.json()) as { data: { accessToken: string } };
        expect((await decryptAccess(data.accessToken)).role).toBe(`${PREFIX}-a`);
        expect((await protectedCall(data.accessToken)).status).toBe(401);
        const fresh = await login(email);
        expect((await protectedCall(fresh.accessToken)).status).toBe(200);
        expect((await decryptAccess(fresh.accessToken)).role).toBe(`${PREFIX}-b`);
    });

    test("a logout with a token a refresh rotated under the lock ends the family (r5-g1-F1)", async () => {
        const { id, email } = await newAccount();
        const session = await login(email);
        const { fid } = await decryptRefresh(session.refreshToken);
        const lock = await holdLock(id);

        // The refresh queues first and wins the lock; the logout read R1 as current before it queued.
        const refreshing = post("/refresh", {}, { Cookie: `REFRESH-TOKEN=${session.refreshToken}` });
        await waitForLockWaiters(id, 1);
        const loggingOut = post("/logout", { refreshToken: session.refreshToken });
        await waitForLockWaiters(id, 2);
        lock.release();
        await lock.done;
        const refreshed = await refreshing;
        const logout = await loggingOut;

        expect(refreshed.status).toBe(200);
        expect(logout.status).toBe(200);
        const { data } = (await refreshed.json()) as { data: { accessToken: string } };
        expect(await prisma.refreshToken.count({ where: { family_id: fid, revoked_at: null } })).toBe(0);
        expect((await protectedCall(data.accessToken)).status).toBe(401);
    });

    test("a logout with a stale rotated token of a live family changes nothing (r5-g1-F1)", async () => {
        const { email } = await newAccount();
        const session = await login(email);
        const { fid } = await decryptRefresh(session.refreshToken);
        const refreshed = await post("/refresh", {}, { Cookie: `REFRESH-TOKEN=${session.refreshToken}` });
        const { data } = (await refreshed.json()) as { data: { accessToken: string } };
        const count = () => prisma.loggingActivity.count({ where: { email, activity: "LOGOUT" } });
        const before = await count();

        const res = await post("/logout", { refreshToken: session.refreshToken });

        expect(res.status).toBe(200);
        expect(await prisma.refreshToken.count({ where: { family_id: fid, revoked_at: null } })).toBe(1);
        expect((await protectedCall(data.accessToken)).status).toBe(200);
        expect(await count()).toBe(before);
    });

    test("a login that read the old Role before a waiting role change gets a token that ends with the role change", async () => {
        const { id, email } = await newAccount(roleA.roleId);
        const lock = await holdLock(id);

        const loggingIn = post("/login", { email, password: PASSWORD });
        await waitForLockWaiters(id, 1);
        const changing = changeRoleViaApi(id, roleB.roleId);
        await waitForLockWaiters(id, 2);
        lock.release();
        await lock.done;
        const loggedIn = await loggingIn;
        const changed = await changing;

        expect(loggedIn.status).toBe(200);
        expect(changed.status).toBe(200);
        const { data } = (await loggedIn.json()) as { data: { accessToken: string } };
        expect((await decryptAccess(data.accessToken)).role).toBe(`${PREFIX}-a`);
        expect((await protectedCall(data.accessToken)).status).toBe(401);
        const fresh = await login(email);
        expect((await protectedCall(fresh.accessToken)).status).toBe(200);
        expect((await decryptAccess(fresh.accessToken)).role).toBe(`${PREFIX}-b`);
    });
});
