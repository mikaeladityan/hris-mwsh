import type { Context, MiddlewareHandler } from "hono";
import { getConnInfo } from "hono/bun";
import { getCookie } from "hono/cookie";
import { bodyLimit } from "hono/body-limit";
import { RequestRefreshSchema } from "@hris/shared/auth/auth.schema";
import { decryptAccess, decryptRefresh, type RefreshClaims } from "../lib/paseto.js";
import { getActiveRefreshRateLimitAccount } from "../modules/auth/auth.service.js";
import { redisClient } from "../config/redis.js";
import { env } from "../config/env.js";
import { logger } from "../lib/logger.js";
import { AppError, PayloadTooLargeError } from "../lib/errors.js";

const MAX_SESSION_BODY_BYTES = 16 * 1024;
const sessionBodyLimit = bodyLimit({ maxSize: MAX_SESSION_BODY_BYTES, onError: () => { throw new PayloadTooLargeError("Auth request body exceeds 16 KiB"); } });

interface RateLimiterOptions {
    namespace: string;
    maxRequests: number;
    interval: number; // seconds
    temporaryBlockDuration: number; // seconds
    skipPaths?: string[];
    /** Kredensial terverifikasi: lewati limiter seluruhnya, termasuk block IP (dievaluasi sebelum block check). */
    skip?: (c: Context) => boolean | Promise<boolean>;
    /** Ganti identitas bucket (default: akun/IP via rateLimitIdentity). */
    identify?: (c: Context) => string;
    enableBlocking?: boolean;
    enableLogging?: boolean;
}

export const rateLimitRequestKey = (namespace: string, identity: string): string =>
    `ratelimit:req:${namespace}:${identity}`;

export const rateLimitBlockKey = (namespace: string, identity: string): string =>
    `ratelimit:block:${namespace}:${identity}`;

async function rateLimitIdentity(c: Context, ip: string): Promise<string> {
    // Refresh/logout use their own credential, including when an access token has expired.
    // Match the handler's body-before-cookie precedence; invalid credentials stay in the IP bucket.
    if (c.req.method === "POST" && (c.req.path === "/api/auth/refresh" || c.req.path === "/api/auth/logout")) {
        if (!c.req.raw.bodyUsed) {
            // Count actual stream bytes even when a caller supplies a misleading Content-Length.
            const length = Number(c.req.header("Content-Length"));
            if (length > MAX_SESSION_BODY_BYTES) throw new PayloadTooLargeError("Auth request body exceeds 16 KiB");
            const headers = new Headers(c.req.raw.headers);
            headers.delete("Content-Length");
            c.req.raw = new Request(c.req.raw, { headers });
            await sessionBodyLimit(c, async () => {});
        }
        let claims: RefreshClaims;
        try {
            const parsed = RequestRefreshSchema.safeParse(await c.req.json<unknown>());
            if (!parsed.success) return ip;
            const token = parsed.data.refreshToken ?? getCookie(c, env.REFRESH_COOKIE_NAME);
            if (!token) return ip;
            claims = await decryptRefresh(token);
            if (typeof claims.sub !== "string" || !claims.sub || typeof claims.jti !== "string" || !claims.jti || typeof claims.fid !== "string" || !claims.fid) return ip;
        } catch { return ip; }
        const account = await getActiveRefreshRateLimitAccount(claims);
        return account ? `account:${account}` : ip;
    }

    const authorization = c.req.header("Authorization");
    if (authorization?.startsWith("Bearer ")) {
        try {
            const claims = await decryptAccess(authorization.slice(7).trim());
            if (typeof claims.sub === "string" && claims.sub.length > 0) return `account:${claims.sub}`;
        } catch { /* Invalid or expired tokens cannot choose their own quota. */ }
    }
    return ip;
}

// Lua script: atomic sliding-window check + increment.
// Returns 1 = allowed, 0 = exceeded.
const SLIDE_SCRIPT = `
local key = KEYS[1]
local now = tonumber(ARGV[1])
local window = tonumber(ARGV[2])
local max = tonumber(ARGV[3])
local member = ARGV[4]
local block_ttl = tonumber(ARGV[5])

redis.call('ZREMRANGEBYSCORE', key, 0, now - window)
local count = redis.call('ZCARD', key)

if count >= max then
  return 0
end

redis.call('ZADD', key, now, member)
redis.call('PEXPIRE', key, window)
return 1
`;

export function rateLimiter(opts: RateLimiterOptions): MiddlewareHandler {
    const {
        namespace,
        maxRequests,
        interval,
        temporaryBlockDuration,
        skipPaths = [],
        skip,
        identify,
        enableBlocking = true,
        enableLogging = false,
    } = opts;

    const windowMs = interval * 1000;

    return async (c, next) => {
        // Skip rate limiting in test environment to avoid test pollution
        if (env.NODE_ENV === "test") return next();

        // Hanya kredensial yang sudah diverifikasi pemanggil; skipPaths tetap setelah block check.
        if (skip && (await skip(c))) return next();

        // Use getConnInfo for trusted IP — x-forwarded-for can be spoofed
        let ip = "127.0.0.1";
        try {
            const connInfo = getConnInfo(c);
            if (connInfo?.remote?.address) ip = connInfo.remote.address;
        } catch {}

        const identity = identify ? identify(c) : await rateLimitIdentity(c, ip);

        // Block check runs before skipPaths so banned IPs can't bypass via /health
        if (enableBlocking) {
            const blocked = await redisClient.get(rateLimitBlockKey(namespace, identity));
            if (blocked) {
                // Sisa TTL blok (bukan jendela limiter) supaya consumer tahu kapan boleh mencoba lagi.
                const remaining = await redisClient.ttl(rateLimitBlockKey(namespace, identity));
                c.header("Retry-After", String(remaining > 0 ? remaining : temporaryBlockDuration));
                throw new AppError(
                    "Too many requests — temporarily blocked",
                    429,
                    "RATE_LIMIT_BLOCKED",
                );
            }
        }

        if (skipPaths.includes(c.req.path)) return next();

        const now = Date.now();
        const member = `${now}-${crypto.randomUUID()}`;
        const allowed = await redisClient.eval(
            SLIDE_SCRIPT,
            1,
            rateLimitRequestKey(namespace, identity),
            now,
            windowMs,
            maxRequests,
            member,
            temporaryBlockDuration,
        );

        if (allowed === 0) {
            if (enableBlocking) {
                await redisClient.set(rateLimitBlockKey(namespace, identity), "1", "EX", temporaryBlockDuration);
            }
            if (enableLogging) {
                logger.warn("Rate limit exceeded", { ip, identity, namespace, maxRequests });
            }
            c.header("Retry-After", String(interval));
            throw new AppError("Too many requests", 429, "RATE_LIMIT_EXCEEDED");
        }
        await next();
    };
}
