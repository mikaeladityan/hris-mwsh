import { afterAll, afterEach, beforeAll, describe, expect, spyOn, test } from "bun:test";
import app from "../../app.js";
import prisma from "../../config/prisma.js";
import { logger } from "../../lib/logger.js";
import { hashPassword } from "../../lib/password.js";
import { encryptAccess } from "../../lib/paseto.js";
import { TEST_SUPERADMIN_ID } from "../setup.js";

// BR1, AC1–AC3: a credential endpoint never puts a request body in the request log.
// The decision is taken before the route runs, so it holds for an accepted, refused, invalid,
// or unauthenticated request alike. Credential endpoints: `/api/auth/*`, `/api/app/me/password`,
// and `/api/app/users/:id/reset-password`.
const PREFIX = `rlc-${Date.now()}`;
const auth = (token: string) => ({ Authorization: `Bearer ${token}` });
// An explicit Content-Length makes the logger's raw-body re-read path reachable too (a refused body is re-read
// only when its length is known and small): the leak must stay closed on both paths.
const jsonBody = (body: string) => ({
    "Content-Type": "application/json",
    "Content-Length": String(Buffer.byteLength(body)),
});

const PASSWORD_BODY = JSON.stringify({ current_password: "WrongSecret1!", new_password: "NewSecret1!" });
const REFRESH_BODY = JSON.stringify({ refreshToken: "RAHASIA-REFRESH" });
// The reset schema needs an upper case, a lower case, a digit, and a special character.
const RESET_BODY = JSON.stringify({ password: "Rahasia-Reset-1!" });
const LOGIN_BODY = JSON.stringify({ email: `${PREFIX}-nobody@test.local`, password: "RAHASIA-LOGIN-1!" });

let memberToken: string;
let memberId: string;
let resetTargetId: string;

const warn = spyOn(logger, "warn");
const http = spyOn(logger, "http");

/** Every metadata object the spy saw for `path`, in call order. */
const logsFor = (spy: typeof warn, path: string): Record<string, unknown>[] =>
    (spy.mock.calls as unknown[][])
        .map((call) => call[1] as Record<string, unknown> | undefined)
        .filter((meta): meta is Record<string, unknown> => meta?.["path"] === path);

beforeAll(async () => {
    const staffRole = await prisma.role.findUniqueOrThrow({ where: { slug: "staff" } });
    const password = await hashPassword("OldSecret1!");

    const member = await prisma.account.create({
        data: {
            email: `${PREFIX}-member@test.local`,
            password,
            status: "ACTIVE",
            role_id: staffRole.id,
            user: { create: { first_name: "Member", last_name: null } },
        },
        select: { id: true },
    });
    memberId = member.id;
    memberToken = await encryptAccess({
        sub: member.id, role: "staff", perms: [], is_system: false, email: `${PREFIX}-member@test.local`,
    });

    const resetTarget = await prisma.account.create({
        data: {
            email: `${PREFIX}-reset@test.local`,
            password,
            status: "ACTIVE",
            role_id: staffRole.id,
            user: { create: { first_name: "Target", last_name: null } },
        },
        select: { id: true },
    });
    resetTargetId = resetTarget.id;
});

afterEach(() => {
    warn.mockClear();
    http.mockClear();
});

afterAll(async () => {
    await prisma.loggingActivity.deleteMany({ where: { description: { contains: resetTargetId } } });
    await prisma.user.deleteMany({ where: { account_id: { in: [memberId, resetTargetId] } } });
    await prisma.account.deleteMany({ where: { email: { startsWith: PREFIX } } });
    warn.mockRestore();
    http.mockRestore();
});

const assertNoBody = (entries: Record<string, unknown>[]) => {
    expect(entries.length).toBeGreaterThan(0);
    for (const entry of entries) expect(entry).not.toHaveProperty("body");
};

describe("credential request bodies stay out of the request log (BR1)", () => {
    test("AC1: a refused password change logs no body", async () => {
        const res = await app.request("/api/app/me/password", {
            method: "PATCH",
            headers: { ...auth(memberToken), ...jsonBody(PASSWORD_BODY) },
            body: PASSWORD_BODY,
        });

        expect(res.status).toBe(401);
        const entries = logsFor(warn, "/api/app/me/password");
        assertNoBody(entries);
        expect(JSON.stringify(warn.mock.calls)).not.toContain("WrongSecret1!");
    });

    test("AC1: the same path under PUT is omitted too (the plan names both methods)", async () => {
        const res = await app.request("/api/app/me/password", {
            method: "PUT",
            headers: { ...auth(memberToken), ...jsonBody(PASSWORD_BODY) },
            body: PASSWORD_BODY,
        });

        expect(res.status).toBe(404);
        assertNoBody(logsFor(warn, "/api/app/me/password"));
    });

    test("AC2: a refused refresh whose body holds a token logs no body", async () => {
        const res = await app.request("/api/auth/refresh", {
            method: "POST",
            headers: jsonBody(REFRESH_BODY),
            body: REFRESH_BODY,
        });

        expect(res.status).toBeGreaterThanOrEqual(400);
        expect(res.status).toBeLessThan(500);
        assertNoBody(logsFor(warn, "/api/auth/refresh"));
        expect(JSON.stringify(warn.mock.calls)).not.toContain("RAHASIA-REFRESH");
    });

    test("AC3: an accepted password reset logs no body", async () => {
        const superToken = await encryptAccess({
            sub: TEST_SUPERADMIN_ID, role: "superadmin", perms: ["user:update"], is_system: true, email: "superadmin@test.local",
        });

        const res = await app.request(`/api/app/users/${resetTargetId}/reset-password`, {
            method: "POST",
            headers: { ...auth(superToken), ...jsonBody(RESET_BODY) },
            body: RESET_BODY,
        });

        expect(res.status).toBe(200);
        assertNoBody(logsFor(http, `/api/app/users/${resetTargetId}/reset-password`));
        expect(JSON.stringify(http.mock.calls)).not.toContain("Rahasia-Reset-1!");
    });

    test("a refused login logs no body (BR1)", async () => {
        const login = await app.request("/api/auth/login", {
            method: "POST",
            headers: jsonBody(LOGIN_BODY),
            body: LOGIN_BODY,
        });
        expect(login.status).toBe(401);
        assertNoBody(logsFor(warn, "/api/auth/login"));
        expect(JSON.stringify(warn.mock.calls)).not.toContain("RAHASIA-LOGIN-1!");
    });
});
