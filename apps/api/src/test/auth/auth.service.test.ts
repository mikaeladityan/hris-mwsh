import { afterAll, beforeAll, describe, test, expect } from "bun:test";
import prisma from "../../config/prisma.js";
import { hashPassword } from "../../lib/password.js";
import { decryptAccess, decryptRefresh } from "../../lib/paseto.js";
import { login, refresh, logout, me } from "../../modules/auth/auth.service.js";
import { cleanupRbacFixtures, createRoleFixture } from "../fixtures/rbac.js";

const device = { ip: "127.0.0.1", userAgent: "bun-test/1.0" };
const PASSWORD = "Password1!";
const PREFIX = `auth-svc-${Date.now()}`;

afterAll(() => cleanupRbacFixtures(PREFIX));

/** Register was removed — seed accounts directly via Prisma. */
async function createAccount(email: string, firstName = "Svc", roleSlug = "staff") {
    const role = await prisma.role.findUnique({ where: { slug: roleSlug } });
    if (!role) throw new Error(`Role ${roleSlug} not found — check src/test/setup.ts`);
    const acc = await prisma.account.create({
        data: {
            email,
            password: await hashPassword(PASSWORD),
            status: "ACTIVE",
            role_id: role.id,
        },
    });
    await prisma.user.create({
        data: { account_id: acc.id, first_name: firstName },
    });
    return acc;
}

// ── login ─────────────────────────────────────────────────────────────
describe("login", () => {
    test("returns user + token pair on valid credentials", async () => {
        await createAccount("login1@example.com", "Login");
        const result = await login({ email: "login1@example.com", password: PASSWORD }, device);
        expect(result.user.email).toBe("login1@example.com");
        expect(result.accessToken).toMatch(/^v3\.local\./);
        expect(result.refreshToken).toMatch(/^v3\.local\./);
        expect(result.accessTokenExpiresIn).toBe(900);
        expect(result.refreshTokenExpiresIn).toBe(2592000);
    });

    test("throws UnauthorizedError on wrong password", async () => {
        await createAccount("login2@example.com");
        expect(
            login({ email: "login2@example.com", password: "WrongPass2@" }, device),
        ).rejects.toThrow("Invalid credentials");
    });

    test("throws UnauthorizedError on unknown email", () => {
        expect(
            login({ email: "nobody@example.com", password: PASSWORD }, device),
        ).rejects.toThrow("Invalid credentials");
    });

    test("throws UnauthorizedError when account is SUSPENDED", async () => {
        await createAccount("suspended@example.com");
        await prisma.account.update({
            where: { email: "suspended@example.com" },
            data: { status: "SUSPENDED" },
        });
        expect(
            login({ email: "suspended@example.com", password: PASSWORD }, device),
        ).rejects.toThrow("Invalid credentials");
    });

    test("does not let failed attempts from one IP block the same email from another IP", async () => {
        await createAccount("login-ip-isolated@example.com");
        const attackerDevice = { ip: "198.51.100.10", userAgent: device.userAgent };
        for (let attempt = 0; attempt < 10; attempt += 1) {
            await expect(
                login({ email: "login-ip-isolated@example.com", password: "WrongPass2@" }, attackerDevice),
            ).rejects.toThrow("Invalid credentials");
        }

        await expect(
            login(
                { email: "login-ip-isolated@example.com", password: PASSWORD },
                { ip: "198.51.100.11", userAgent: device.userAgent },
            ),
        ).resolves.toMatchObject({ user: { email: "login-ip-isolated@example.com" } });
    });
});

// ── refresh ───────────────────────────────────────────────────────────
describe("refresh", () => {
    test("rotates refresh token and returns new token pair", async () => {
        await createAccount("ref1@example.com");
        const { refreshToken: rt1 } = await login(
            { email: "ref1@example.com", password: PASSWORD },
            device,
        );
        const result = await refresh(rt1, device);
        expect(result.accessToken).toMatch(/^v3\.local\./);
        expect(result.refreshToken).toMatch(/^v3\.local\./);
        expect(result.refreshToken).not.toBe(rt1);
    });

    test("throws UnauthorizedError when called without token", () => {
        expect(refresh(undefined, device)).rejects.toThrow("Refresh token required");
    });

    test("throws UnauthorizedError on unknown jti", () => {
        const garbage = "v3.local.garbage";
        expect(refresh(garbage, device)).rejects.toThrow();
    });

    test("throws on reuse detection and revokes entire family", async () => {
        await createAccount("reuse@example.com");
        const { refreshToken: rt1 } = await login(
            { email: "reuse@example.com", password: PASSWORD },
            device,
        );
        const { refreshToken: rt2 } = await refresh(rt1, device);
        // rt1 is now replaced — using it again triggers reuse detection
        expect(refresh(rt1, device)).rejects.toThrow("Refresh token reuse detected");
        // rt2 should also be revoked now (entire family revoked)
        expect(refresh(rt2, device)).rejects.toThrow();
    });

    test("throws on expired refresh token", async () => {
        await createAccount("expired@example.com");
        const { refreshToken: rt } = await login(
            { email: "expired@example.com", password: PASSWORD },
            device,
        );
        // Force expire the token in DB
        const claims = await decryptRefresh(rt);
        await prisma.refreshToken.update({
            where: { jti: claims.jti },
            data: { expires_at: new Date(Date.now() - 1000) },
        });
        expect(refresh(rt, device)).rejects.toThrow("Refresh token expired");
    });

    test("throws UnauthorizedError when account is SUSPENDED and revokes family", async () => {
        await createAccount("ref_susp@example.com");
        const { refreshToken: rt } = await login(
            { email: "ref_susp@example.com", password: PASSWORD },
            device,
        );
        await prisma.account.update({
            where: { email: "ref_susp@example.com" },
            data: { status: "SUSPENDED" },
        });
        await expect(refresh(rt, device)).rejects.toThrow("Invalid credentials");
        // Verify family is revoked
        const claims = await decryptRefresh(rt);
        const tokens = await prisma.refreshToken.findMany({
            where: { family_id: claims.fid, revoked_at: null }
        });
        expect(tokens.length).toBe(0);
    });

    test("throws UnauthorizedError when account is hard-deleted", async () => {
        const account = await createAccount("ref_deleted@example.com");
        const { refreshToken: rt } = await login(
            { email: "ref_deleted@example.com", password: PASSWORD },
            device,
        );
        await prisma.account.delete({ where: { id: account.id } });

        await expect(refresh(rt, device)).rejects.toThrow("Refresh token not recognized");
    });

});

// ── logout ────────────────────────────────────────────────────────────
describe("logout", () => {
    test("revokes all tokens in family", async () => {
        await createAccount("lo1@example.com");
        const { refreshToken: rt } = await login(
            { email: "lo1@example.com", password: PASSWORD },
            device,
        );
        await logout(rt);
        expect(refresh(rt, device)).rejects.toThrow();
    });

    test("is idempotent — undefined token does nothing", async () => {
        await expect(logout(undefined)).resolves.toBeUndefined();
    });

    test("is idempotent — garbage token does nothing", async () => {
        await expect(logout("v3.local.garbage")).resolves.toBeUndefined();
    });

    test("does not revoke the current family when a rotated token is used for logout", async () => {
        await createAccount("logout-stale@example.com");
        const { refreshToken: oldToken } = await login(
            { email: "logout-stale@example.com", password: PASSWORD },
            device,
        );
        const { refreshToken: currentToken } = await refresh(oldToken, device);

        await logout(oldToken);

        await expect(refresh(currentToken, device)).resolves.toMatchObject({
            accessToken: expect.stringMatching(/^v3\.local\./),
        });
    });
});

// ── me ────────────────────────────────────────────────────────────────
describe("me", () => {
    test("returns account data for active account", async () => {
        const acc = await createAccount("me1@example.com", "Me");
        const result = await me(acc.id);
        expect(result.account.email).toBe("me1@example.com");
        expect(result.account.profile.first_name).toBe("Me");
        expect(Array.isArray(result.account.permissions)).toBe(true);
    });

    test("throws UnauthorizedError for unknown account id", () => {
        expect(me("non-existent-id")).rejects.toThrow("Invalid credentials");
    });
});

// ── me: no feature flags ──────────────────────────────────────────────
describe("me features", () => {
    test("the response carries no ERP feature flag", async () => {
        const acc = await createAccount("me-features-service@example.com");
        const result = await me(acc.id);
        expect(result.account.features).toBeUndefined();
    });
});

// ── Role claims (#109) ────────────────────────────────────────────────
describe("Role claims", () => {
    test("a staff login keeps the session shape and carries non-system claims", async () => {
        await createAccount("claims-staff@example.com");
        const result = await login({ email: "claims-staff@example.com", password: PASSWORD }, device);
        expect(result.user).toMatchObject({
            role: "staff",
            is_system: false,
            position: { name: "Staff", slug: "staff" },
            division: { name: "Test Unit", slug: "test-unit" },
            permissions: [],
        });
        expect(await decryptAccess(result.accessToken)).toMatchObject({ role: "staff", is_system: false, perms: [] });
    });

    test("is_system comes from the Role's Position", async () => {
        await createAccount("claims-sys@example.com", "Sys", "superadmin");
        const result = await login({ email: "claims-sys@example.com", password: PASSWORD }, device);
        expect(result.user).toMatchObject({
            role: "superadmin",
            is_system: true,
            position: { name: "Super Admin", slug: "superadmin" },
            division: { name: "System", slug: "system" },
        });
        expect(await decryptAccess(result.accessToken)).toMatchObject({ role: "superadmin", is_system: true });
    });

    test("refresh reads the current Role keys (system:role:manage after the migration)", async () => {
        const fixture = await createRoleFixture(PREFIX, "posmgr", { permissions: ["system:position:manage"] });
        const email = `${PREFIX}-posmgr@test.local`;
        const acc = await prisma.account.create({
            data: { email, password: await hashPassword(PASSWORD), status: "ACTIVE", role_id: fixture.roleId },
        });
        await prisma.user.create({ data: { account_id: acc.id, first_name: "PosMgr" } });
        const first = await login({ email, password: PASSWORD }, device);
        expect((await decryptAccess(first.accessToken)).perms).toEqual(["system:position:manage"]);

        // Migration step 8 adds the key to the Role while the old token lives.
        await prisma.role.update({
            where: { id: fixture.roleId },
            data: { permissions: ["system:position:manage", "system:role:manage"] },
        });
        const next = await refresh(first.refreshToken, device);
        expect((await decryptAccess(next.accessToken)).perms).toContain("system:role:manage");
    });

    test("AB7: refresh drops a key the Role lost, so the old token is the only one that still carries it", async () => {
        const key = "warehouse:read:ab7-gudang";
        const fixture = await createRoleFixture(PREFIX, "ab7", { permissions: ["activity_log:read", key] });
        const email = `${PREFIX}-ab7@test.local`;
        const acc = await prisma.account.create({
            data: { email, password: await hashPassword(PASSWORD), status: "ACTIVE", role_id: fixture.roleId },
        });
        await prisma.user.create({ data: { account_id: acc.id, first_name: "Ab7" } });
        const first = await login({ email, password: PASSWORD }, device);
        expect((await decryptAccess(first.accessToken)).perms).toContain(key);

        await prisma.role.update({ where: { id: fixture.roleId }, data: { permissions: ["activity_log:read"] } });
        const next = await refresh(first.refreshToken, device);
        const perms = (await decryptAccess(next.accessToken)).perms;
        expect(perms).toEqual(["activity_log:read"]);
        expect(perms).not.toContain(key);
        // The token issued before the change keeps its claim until it expires (at most ACCESS_TOKEN_TTL_SEC).
        expect((await decryptAccess(first.accessToken)).perms).toContain(key);
    });

    test("me returns the same session shape as login", async () => {
        const acc = await createAccount("claims-me@example.com", "Me");
        const result = await me(acc.id);
        expect(result.account).toMatchObject({
            role: "staff",
            is_system: false,
            position: { name: "Staff", slug: "staff" },
            division: { name: "Test Unit", slug: "test-unit" },
        });
    });
});
