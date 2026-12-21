import { afterEach, describe, expect, test } from "bun:test";
import { Hono } from "hono";
import type { Context } from "hono";
import { createSecretKey } from "node:crypto";
import { V3 } from "paseto";
import { authenticate } from "../../middleware/auth.js";
import { env } from "../../config/env.js";
import { redisClient } from "../../config/redis.js";
import { encryptAccess, encryptRefresh, decryptRefresh } from "../../lib/paseto.js";
import prisma from "../../config/prisma.js";
import { TEST_SUPERADMIN_ID, TEST_STAFF_ID } from "../setup.js";
import { validate, getValidated } from "../../lib/validator.js";
import { RequestRefreshSchema, type RequestRefreshDTO } from "@hris/shared/auth/auth.schema";
import { AppError } from "../../lib/errors.js";
import { rateLimiter, rateLimitBlockKey, rateLimitRequestKey } from "../../middleware/rate.limit.js";

describe("rate-limit key namespaces", () => {
    test("separates request windows by namespace", () => {
        expect(rateLimitRequestKey("global", "203.0.113.10")).toBe(
            "ratelimit:req:global:203.0.113.10",
        );
        expect(rateLimitRequestKey("auth-refresh", "203.0.113.10")).not.toBe(
            rateLimitRequestKey("global", "203.0.113.10"),
        );
    });

    test("separates temporary blocks by namespace", () => {
        expect(rateLimitBlockKey("global", "203.0.113.10")).toBe(
            "ratelimit:block:global:203.0.113.10",
        );
        expect(rateLimitBlockKey("auth-refresh", "203.0.113.10")).not.toBe(
            rateLimitBlockKey("global", "203.0.113.10"),
        );
    });
});

const namespaces: string[] = [];
afterEach(async () => {
    await prisma.refreshToken.deleteMany({ where: { jti: { startsWith: "rl-" } } });
    for (const namespace of namespaces.splice(0)) {
        const keys = await redisClient.keys(`ratelimit:*:${namespace}:*`);
        if (keys.length) await redisClient.del(...keys);
    }
});

function limitedApp() {
    const namespace = `test-limit-${crypto.randomUUID()}`;
    namespaces.push(namespace);
    const app = new Hono();
    app.onError((error, c) => c.json({ code: error instanceof AppError ? error.code : "ERROR" }, error instanceof AppError && error.statusCode === 413 ? 413 : error instanceof AppError && error.statusCode === 429 ? 429 : 500));
    app.use("*", rateLimiter({ namespace, maxRequests: 1, interval: 60, temporaryBlockDuration: 60 }));
    app.all("*", c => c.json({ ok: true }));
    return { app, namespace };
}

async function runLimiter(action: () => Promise<void>): Promise<void> {
    // Run the production middleware against isolated test Redis, without changing process env or DB targets.
    const previous = env.NODE_ENV;
    env.NODE_ENV = "production";
    try { await action(); } finally { env.NODE_ENV = previous; }
}

const accountId = (label: string) => label === "limit-a" ? TEST_SUPERADMIN_ID : TEST_STAFF_ID;
const accessToken = (label: string) => encryptAccess({ sub: accountId(label), role: "staff", perms: [], is_system: false, email: `${label}@test.local` });
async function createRefresh(label: string): Promise<string> {
    const sub = accountId(label);
    const jti = `rl-${crypto.randomUUID()}`;
    const fid = crypto.randomUUID().replaceAll("-", "");
    await prisma.refreshToken.create({ data: { jti, family_id: fid, account_id: sub, expires_at: new Date(Date.now() + 60000) } });
    return encryptRefresh({ sub, jti, fid });
}
const bearer = (token: string) => ({ Authorization: `Bearer ${token}` });

describe("account rate-limit isolation", () => {
    test("both limiter layers preserve bounded JSON for the refresh validator", async () => {
        const token = await createRefresh("limit-a");
        const app = new Hono();
        for (const namespace of [`test-limit-${crypto.randomUUID()}`, `test-limit-${crypto.randomUUID()}`]) {
            namespaces.push(namespace);
            app.use("*", rateLimiter({ namespace, maxRequests: 10, interval: 60, temporaryBlockDuration: 60 }));
        }
        app.post("/api/auth/refresh", validate("json", RequestRefreshSchema), c => c.json(getValidated<RequestRefreshDTO>(c, "json")));
        await runLimiter(async () => {
            const response = await app.request("/api/auth/refresh", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ refreshToken: token }) });
            expect(response.status).toBe(200);
            expect(await response.json()).toEqual({ refreshToken: token });
        });
    });

    test("rotated, database-expired and unknown refresh sessions use IP quota", async () => {
        for (const state of ["rotated", "expired", "unknown", "wrong-family"] as const) {
            const { app } = limitedApp();
            const token = await createRefresh("limit-a");
            const claims = await decryptRefresh(token);
            if (state === "unknown") await prisma.refreshToken.delete({ where: { jti: claims.jti } });
            else await prisma.refreshToken.update({ where: { jti: claims.jti }, data: state === "rotated" ? { replaced_by_id: "replacement" } : state === "expired" ? { expires_at: new Date(0) } : { family_id: "other-family" } });
            await runLimiter(async () => {
                expect((await app.request("/api/auth/refresh", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ refreshToken: token }) })).status).toBe(200);
                expect((await app.request("/api/app/me", { headers: bearer(await accessToken("limit-a")) })).status).toBe(200);
                expect((await app.request("/api/auth/login")).status).toBe(429);
            });
        }
    });

    test("oversized session bodies are rejected before parsing even for blocked IPs", async () => {
        const { app, namespace } = limitedApp();
        await redisClient.set(rateLimitBlockKey(namespace, "127.0.0.1"), "1", "EX", 60);
        await runLimiter(async () => {
            for (const path of ["/api/auth/refresh", "/api/auth/logout"]) {
                for (const length of [undefined, "20000", "2"]) {
                    const headers = new Headers({ "Content-Type": "application/json" });
                    if (length !== undefined) headers.set("Content-Length", length);
                    const response = await app.request(path, { method: "POST", headers, body: JSON.stringify({ refreshToken: "x".repeat(20000) }) });
                    expect(response.status).toBe(413);
                }
            }
        });
    });

    test("revoked refresh credentials use IP quota without consuming the account quota", async () => {
        const { app } = limitedApp();
        const token = await createRefresh("limit-a");
        const claims = await decryptRefresh(token);
        await prisma.refreshToken.update({ where: { jti: claims.jti }, data: { revoked_at: new Date() } });
        await runLimiter(async () => {
            expect((await app.request("/api/auth/refresh", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ refreshToken: token }) })).status).toBe(200);
            expect((await app.request("/api/app/me", { headers: bearer(await accessToken("limit-a")) })).status).toBe(200);
            expect((await app.request("/api/auth/login")).status).toBe(429);
        });
    });
    test("existing IP blocks do not affect a verified account", async () => {
        const { app, namespace } = limitedApp();
        const token = await accessToken("limit-a");
        await redisClient.set(rateLimitBlockKey(namespace, "127.0.0.1"), "1", "EX", 60);
        await runLimiter(async () => {
            expect((await app.request("/api/app/me", { headers: bearer(token) })).status).toBe(200);
            expect((await app.request("/api/auth/login")).status).toBe(429);
        });
    });

    test("expired access tokens cannot select an account quota", async () => {
        const { app } = limitedApp();
        const expired = await V3.encrypt({ type: "access", sub: "limit-a", exp: "2020-01-01T00:00:00.000Z" }, createSecretKey(Buffer.from(env.PASETO_LOCAL_KEY, "hex")));
        await runLimiter(async () => {
            expect((await app.request("/api/app/me", { headers: bearer(expired) })).status).toBe(200);
            expect((await app.request("/api/app/me")).status).toBe(429);
            expect((await app.request("/api/app/me", { headers: bearer(await accessToken("limit-a")) })).status).toBe(200);
        });
    });

    test("identity selection does not authenticate invalid requests", async () => {
        const namespace = `test-limit-${crypto.randomUUID()}`;
        namespaces.push(namespace);
        const app = new Hono();
        app.onError((error, c) => c.json({ error: error.message }, error instanceof AppError && error.statusCode === 401 ? 401 : 500));
        app.use("*", rateLimiter({ namespace, maxRequests: 10, interval: 60, temporaryBlockDuration: 60 }));
        app.use("*", authenticate);
        app.get("/api/app/me", c => c.json({ ok: true }));
        await runLimiter(async () => {
            expect((await app.request("/api/app/me", { headers: bearer("forged") })).status).toBe(401);
            expect((await app.request("/api/app/me", { headers: bearer(await accessToken("limit-a")) })).status).toBe(200);
        });
    });

    test("blocking account A does not block account B or anonymous requests from the same IP", async () => {
        const { app } = limitedApp();
        const a = await accessToken("limit-a");
        const b = await accessToken("limit-b");
        await runLimiter(async () => {
            expect((await app.request("/api/app/me", { headers: bearer(a) })).status).toBe(200);
            expect((await app.request("/api/app/me", { headers: bearer(a) })).status).toBe(429);
            expect((await app.request("/api/app/me", { headers: bearer(b) })).status).toBe(200);
            expect((await app.request("/api/auth/login")).status).toBe(200);
        });
    });

    test("rotated access tokens for the same account share their quota", async () => {
        const { app } = limitedApp();
        const tokens = await Promise.all([accessToken("limit-a"), accessToken("limit-a")]);
        await runLimiter(async () => {
            const responses = await Promise.all(tokens.map(token => app.request("/api/app/me", { headers: bearer(token) })));
            expect(responses.map(response => response.status).sort()).toEqual([200, 429]);
        });
    });

    test("forged bearer and forwarded headers cannot create separate quotas", async () => {
        const { app } = limitedApp();
        await runLimiter(async () => {
            expect((await app.request("/api/app/me", { headers: { ...bearer("forged-a"), "x-forwarded-for": "203.0.113.1" } })).status).toBe(200);
            expect((await app.request("/api/app/me", { headers: { ...bearer("forged-b"), "x-forwarded-for": "203.0.113.2" } })).status).toBe(429);
        });
    });

    test("refresh cookie quotas are isolated by verified account", async () => {
        const { app } = limitedApp();
        const a = await createRefresh("limit-a");
        const b = await createRefresh("limit-b");
        const request = (token: string) => app.request("/api/auth/refresh", { method: "POST", headers: { Cookie: `${env.REFRESH_COOKIE_NAME}=${token}`, "Content-Type": "application/json" }, body: "{}" });
        await runLimiter(async () => {
            expect((await request(a)).status).toBe(200);
            expect((await request(a)).status).toBe(429);
            expect((await request(b)).status).toBe(200);
        });
    });

    test("logout uses the same account quota as access and refresh", async () => {
        const { app } = limitedApp();
        const token = await createRefresh("limit-a");
        await runLimiter(async () => {
            expect((await app.request("/api/app/me", { headers: bearer(await accessToken("limit-a")) })).status).toBe(200);
            expect((await app.request("/api/auth/logout", { method: "POST", headers: { Cookie: `${env.REFRESH_COOKIE_NAME}=${token}`, "Content-Type": "application/json" }, body: "{}" })).status).toBe(429);
            expect((await app.request("/api/app/me", { headers: bearer(await accessToken("limit-b")) })).status).toBe(200);
        });
    });

    test("refresh body takes priority over cookie just like the auth handler", async () => {
        const { app } = limitedApp();
        const a = await createRefresh("limit-a");
        const b = await createRefresh("limit-b");
        await runLimiter(async () => {
            const request = (token: string) => app.request("/api/auth/refresh", { method: "POST", headers: { Cookie: `${env.REFRESH_COOKIE_NAME}=${a}`, "Content-Type": "application/json" }, body: JSON.stringify({ refreshToken: token }) });
            expect((await request(a)).status).toBe(200);
            expect((await request(b)).status).toBe(200);
        });
    });

    test("invalid refresh body token falls back to IP despite a valid cookie", async () => {
        const { app } = limitedApp();
        const token = await createRefresh("limit-a");
        await runLimiter(async () => {
            const options = { method: "POST", headers: { Cookie: `${env.REFRESH_COOKIE_NAME}=${token}`, "Content-Type": "application/json" }, body: JSON.stringify({ refreshToken: "forged" }) };
            expect((await app.request("/api/auth/refresh", options)).status).toBe(200);
            expect((await app.request("/api/auth/login")).status).toBe(429);
        });
    });
});

describe("rate limiter identify/skip options", () => {
    function optionApp(opts: { identify?: (c: Context) => string; skip?: (c: Context) => boolean | Promise<boolean> }) {
        const namespace = `test-limit-${crypto.randomUUID()}`;
        namespaces.push(namespace);
        const app = new Hono();
        app.onError((error, c) => c.json({ code: error instanceof AppError ? error.code : "ERROR" }, error instanceof AppError && error.statusCode === 429 ? 429 : 500));
        app.use("*", rateLimiter({ namespace, maxRequests: 1, interval: 60, temporaryBlockDuration: 60, enableBlocking: true, ...opts }));
        app.all("*", (c) => c.json({ ok: true }));
        return { app, namespace };
    }

    test("identify buckets by the returned identity and 429 carries Retry-After", async () => {
        await runLimiter(async () => {
            const { app } = optionApp({ identify: (c) => `client:${c.req.header("X-Client") ?? "none"}` });
            expect((await app.request("/", { headers: { "X-Client": "pos" } })).status).toBe(200);
            const limited = await app.request("/", { headers: { "X-Client": "pos" } });
            expect(limited.status).toBe(429);
            expect(limited.headers.get("Retry-After")).toBe("60");
            expect((await app.request("/", { headers: { "X-Client": "ecommerce" } })).status).toBe(200);
        });
    });

    test("async skip bypasses counting and an existing IP block", async () => {
        await runLimiter(async () => {
            const { app, namespace } = optionApp({ skip: async (c) => c.req.header("X-Verified") === "yes" });
            await redisClient.set(rateLimitBlockKey(namespace, "127.0.0.1"), "1", "EX", 60);
            const blocked = await app.request("/");
            expect(blocked.status).toBe(429);
            expect(await blocked.json()).toMatchObject({ code: "RATE_LIMIT_BLOCKED" });
            // Sisa TTL blok, bukan jendela limiter (review I3): consumer tahu kapan boleh mencoba lagi.
            const retryAfter = Number(blocked.headers.get("Retry-After"));
            expect(retryAfter).toBeGreaterThan(0);
            expect(retryAfter).toBeLessThanOrEqual(60);
            for (let i = 0; i < 3; i++) expect((await app.request("/", { headers: { "X-Verified": "yes" } })).status).toBe(200);
        });
    });
});
