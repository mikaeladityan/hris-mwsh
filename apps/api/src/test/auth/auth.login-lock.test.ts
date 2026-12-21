import { afterAll, beforeAll, beforeEach, describe, expect, test } from "bun:test";
import prisma from "../../config/prisma.js";
import { lockAccountSessions } from "../../lib/account-session-lock.js";
import { hashPassword } from "../../lib/password.js";
import { login } from "../../modules/auth/auth.service.js";
import * as UserService from "../../modules/application/user/user.service.js";
import { cleanupRbacFixtures, createAccountFixture, createRoleFixture, type RoleFixture } from "../fixtures/rbac.js";
import { flushRedis } from "../setup.js";

// Code review be r2, r2a-F1 (high, D14): login creates its refresh token under the account lock and re-reads the
// account first. A test transaction holds the lock, so the order of the calls is the order in which they queued.
// The password check (argon2, slow) stays outside the lock: WAIT_MS lets login finish it and reach the lock.
const PREFIX = `loginlock${Date.now()}`;
const device = { ip: "127.0.0.1", userAgent: "bun-test/1.0" };
const PASSWORD = "Password1!";
const WAIT_MS = 900;

let regular: RoleFixture;
let actorId = "";
let counter = 0;

async function newAccount() {
    return prisma.account.create({
        data: { email: `${PREFIX}-${++counter}@example.com`, password: await hashPassword(PASSWORD), status: "ACTIVE", role_id: regular.roleId },
    });
}

const liveTokens = (accountId: string) => prisma.refreshToken.count({ where: { account_id: accountId, revoked_at: null } });
const allTokens = (accountId: string) => prisma.refreshToken.count({ where: { account_id: accountId } });

beforeAll(async () => {
    regular = await createRoleFixture(PREFIX, "regular", { permissions: ["activity_log:read"] });
    actorId = await createAccountFixture(PREFIX, "actor", regular.roleId);
});
beforeEach(flushRedis);
afterAll(async () => {
    await prisma.refreshToken.deleteMany({ where: { account: { email: { startsWith: PREFIX } } } });
    await prisma.account.deleteMany({ where: { email: { startsWith: PREFIX } } });
    await cleanupRbacFixtures(PREFIX);
});

describe("login and the account lock (r2a-F1)", () => {
    test("a suspend that commits while login waits for the lock: login fails and no refresh token exists", async () => {
        const account = await newAccount();
        let settled = false;
        let outcome: Promise<PromiseSettledResult<unknown>> | undefined;

        await prisma.$transaction(async (tx) => {
            await lockAccountSessions(tx, account.id);
            outcome = login({ email: account.email, password: PASSWORD }, device).then(
                (value) => ({ status: "fulfilled", value }) as const,
                (reason: unknown) => ({ status: "rejected", reason }) as const,
            ).finally(() => { settled = true; });
            await Bun.sleep(WAIT_MS);
            expect(settled).toBe(false);
            await tx.account.update({ where: { id: account.id }, data: { status: "SUSPENDED" } });
        });
        const result = await outcome;

        expect(result).toMatchObject({ status: "rejected", reason: { message: "Invalid credentials", statusCode: 401 } });
        expect(await allTokens(account.id)).toBe(0);
    });

    test("a password change that commits while login waits: the old password gives no token", async () => {
        const account = await newAccount();
        const newHash = await hashPassword("Another1!");
        let outcome: Promise<PromiseSettledResult<unknown>> | undefined;

        await prisma.$transaction(async (tx) => {
            await lockAccountSessions(tx, account.id);
            outcome = login({ email: account.email, password: PASSWORD }, device).then(
                (value) => ({ status: "fulfilled", value }) as const,
                (reason: unknown) => ({ status: "rejected", reason }) as const,
            );
            await Bun.sleep(WAIT_MS);
            await tx.account.update({ where: { id: account.id }, data: { password: newHash } });
        });

        expect(await outcome).toMatchObject({ status: "rejected", reason: { message: "Invalid credentials" } });
        expect(await allTokens(account.id)).toBe(0);
    });

    test("login first, then a suspend: both queue behind the lock and no live token is left", async () => {
        const account = await newAccount();
        const settled = [false, false];
        let loginResult: Promise<unknown> | undefined;
        let suspendResult: Promise<unknown> | undefined;

        await prisma.$transaction(async (tx) => {
            await lockAccountSessions(tx, account.id);
            loginResult = login({ email: account.email, password: PASSWORD }, device).finally(() => { settled[0] = true; });
            await Bun.sleep(WAIT_MS);
            suspendResult = UserService.changeStatus(account.id, { status: "SUSPENDED" }, actorId).finally(() => { settled[1] = true; });
            await Bun.sleep(300);
            expect(settled).toEqual([false, false]);
        });
        await Promise.all([loginResult, suspendResult]);

        expect(await allTokens(account.id)).toBe(1);
        expect(await liveTokens(account.id)).toBe(0);
    });

    test("a suspend first, then login: login is refused and no token is created", async () => {
        const account = await newAccount();
        let loginResult: Promise<PromiseSettledResult<unknown>> | undefined;
        let suspendResult: Promise<unknown> | undefined;

        await prisma.$transaction(async (tx) => {
            await lockAccountSessions(tx, account.id);
            suspendResult = UserService.changeStatus(account.id, { status: "SUSPENDED" }, actorId);
            await Bun.sleep(300);
            loginResult = login({ email: account.email, password: PASSWORD }, device).then(
                (value) => ({ status: "fulfilled", value }) as const,
                (reason: unknown) => ({ status: "rejected", reason }) as const,
            );
            await Bun.sleep(WAIT_MS);
        });
        await suspendResult;

        expect(await loginResult).toMatchObject({ status: "rejected", reason: { message: "Invalid credentials" } });
        expect(await allTokens(account.id)).toBe(0);
    });

    test("an active account still logs in, and the claims come from the row read under the lock", async () => {
        const account = await newAccount();

        const result = await login({ email: account.email, password: PASSWORD }, device);

        expect(result.user).toMatchObject({ email: account.email, status: "ACTIVE", role: `${PREFIX}-regular`, is_system: false });
        expect(await liveTokens(account.id)).toBe(1);
    });
});
