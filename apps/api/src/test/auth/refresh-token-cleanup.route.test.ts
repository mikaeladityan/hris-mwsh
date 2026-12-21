import { afterAll, describe, expect, test } from "bun:test";
import app from "../../app.js";
import prisma from "../../config/prisma.js";
import { hashPassword } from "../../lib/password.js";
import { decryptRefresh } from "../../lib/paseto.js";
import { processRefreshTokenCleanupJob } from "../../modules/auth/cleanup/cleanup.worker.js";

// Refresh token retention (issue #341): AC6, AB1, AB2 (BR1, BR2, BR8). The job adds no endpoint, so
// these tests send real tokens to POST /api/auth/refresh before and after a cleanup run.
const BASE = "/api/auth";
const PASSWORD = "Password1!";
const PREFIX = `rtr${Date.now().toString(36)}`;
const DAY_MS = 86_400_000;

async function post(path: string, body: unknown) {
    return app.request(`${BASE}${path}`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(body),
    });
}

async function loginAs(name: string): Promise<{ accountId: string; refreshToken: string; family: string }> {
    const role = await prisma.role.findUnique({ where: { slug: "staff" } });
    if (!role) throw new Error("Role staff not found — check src/test/setup.ts");
    const email = `${PREFIX}-${name}@example.com`;
    const account = await prisma.account.create({
        data: { email, password: await hashPassword(PASSWORD), status: "ACTIVE", role_id: role.id },
    });
    const res = await post("/login", { email, password: PASSWORD });
    expect(res.status).toBe(200);
    const { refreshToken } = (await res.json()).data as { refreshToken: string };
    return { accountId: account.id, refreshToken, family: (await decryptRefresh(refreshToken)).fid };
}

async function runCleanup(): Promise<void> {
    const result = await processRefreshTokenCleanupJob({ id: "route-test", data: {} });
    expect(result.skipped).toBe(false);
}

afterAll(async () => {
    // Deleting the accounts cascades to their refresh_tokens rows.
    await prisma.account.deleteMany({ where: { email: { startsWith: PREFIX } } });
});

describe("POST /api/auth/refresh after a cleanup run", () => {
    test("AC6, AB2: a rotated token inside the retention window still triggers reuse detection and revokes the family", async () => {
        const session = await loginAs("rotated");
        const rotate = await post("/refresh", { refreshToken: session.refreshToken });
        expect(rotate.status).toBe(200);
        const rotatedRows = await prisma.refreshToken.findMany({ where: { family_id: session.family } });
        expect(rotatedRows).toHaveLength(2);

        await runCleanup();
        const replay = await post("/refresh", { refreshToken: session.refreshToken });

        expect(replay.status).toBe(401);
        expect((await replay.json()).message).toBe("Refresh token reuse detected");
        const family = await prisma.refreshToken.findMany({ where: { family_id: session.family } });
        expect(family).toHaveLength(2);
        expect(family.every((row) => row.revoked_at !== null)).toBe(true);
    });

    test("AB1: a token whose row the job deleted gets 401 and no new token", async () => {
        const session = await loginAs("deleted");
        // The PASETO exp is still in the future, so only the row decides. Move the row past the retention period.
        await prisma.refreshToken.updateMany({
            where: { family_id: session.family },
            data: { expires_at: new Date(Date.now() - 45 * DAY_MS) },
        });

        await runCleanup();
        expect(await prisma.refreshToken.count({ where: { family_id: session.family } })).toBe(0);
        const replay = await post("/refresh", { refreshToken: session.refreshToken });

        expect(replay.status).toBe(401);
        const body = await replay.json();
        expect(body.message).toBe("Refresh token not recognized");
        expect(body.data?.refreshToken).toBeUndefined();
        expect(await prisma.refreshToken.count({ where: { account_id: session.accountId } })).toBe(0);
    });

    test("BR8: a live token still rotates after a cleanup run", async () => {
        const session = await loginAs("live");

        await runCleanup();
        const res = await post("/refresh", { refreshToken: session.refreshToken });

        expect(res.status).toBe(200);
        expect((await res.json()).data.refreshToken).toMatch(/^v3\.local\./);
    });

    test("BR2: a revoked token inside the retention window is still refused as reuse, not as unknown", async () => {
        const session = await loginAs("logout");
        const logout = await post("/logout", { refreshToken: session.refreshToken });
        expect(logout.status).toBe(200);

        await runCleanup();
        const replay = await post("/refresh", { refreshToken: session.refreshToken });

        expect(replay.status).toBe(401);
        expect((await replay.json()).message).toBe("Refresh token reuse detected");
    });
});
