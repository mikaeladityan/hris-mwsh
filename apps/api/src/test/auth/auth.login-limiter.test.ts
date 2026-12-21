import { afterEach, describe, expect, spyOn, test } from "bun:test";
import { createHash } from "node:crypto";
import { redisClient } from "../../config/redis.js";
import { login } from "../../modules/auth/auth.service.js";

// Issue #340: every login counter must carry a TTL after each attempt, so a lockout always ends.
const WINDOW_SEC = 900;
const PASSWORD = "Password1!";
const sha256 = (value: string): string => createHash("sha256").update(value).digest("hex");
const pairKey = (email: string, ip: string): string => `login_attempts:${sha256(`${email}\0${ip}`)}`;
const ipKey = (ip: string): string => `login_attempts:ip:${sha256(ip)}`;

let seq = 0;
// One IP and email per test, so no test shares a counter with another.
function attempt() {
    seq += 1;
    const ip = `10.34.0.${seq}`;
    const email = `limiter-${Date.now()}-${seq}@example.com`;
    return { ip, email, run: () => login({ email, password: PASSWORD }, { ip, userAgent: "bun-test/1.0" }) };
}

const used: string[] = [];
afterEach(async () => {
    if (used.length > 0) await redisClient.del(...used.splice(0));
});

async function expectWindowTtl(key: string): Promise<void> {
    const ttl = await redisClient.ttl(key);
    expect(ttl).toBeGreaterThan(0);
    expect(ttl).toBeLessThanOrEqual(WINDOW_SEC);
}

describe("login rate limiter TTL (#340)", () => {
    test("a new attempt gives both counters a TTL", async () => {
        const a = attempt();
        used.push(pairKey(a.email, a.ip), ipKey(a.ip));
        await expect(a.run()).rejects.toThrow("Invalid credentials");
        await expectWindowTtl(pairKey(a.email, a.ip));
        await expectWindowTtl(ipKey(a.ip));
    });

    test("an account and IP counter that exists without a TTL gets one on the next attempt", async () => {
        const a = attempt();
        const key = pairKey(a.email, a.ip);
        used.push(key, ipKey(a.ip));
        await redisClient.set(key, "3");
        expect(await redisClient.ttl(key)).toBe(-1);
        await expect(a.run()).rejects.toThrow("Invalid credentials");
        expect(await redisClient.get(key)).toBe("4");
        await expectWindowTtl(key);
    });

    test("an IP counter that exists without a TTL gets one on the next attempt", async () => {
        const a = attempt();
        const key = ipKey(a.ip);
        used.push(pairKey(a.email, a.ip), key);
        await redisClient.set(key, "5");
        await expect(a.run()).rejects.toThrow("Invalid credentials");
        expect(await redisClient.get(key)).toBe("6");
        await expectWindowTtl(key);
    });

    test("a counter over the limit without a TTL still answers 429 and now expires", async () => {
        const a = attempt();
        const key = pairKey(a.email, a.ip);
        used.push(key, ipKey(a.ip));
        await redisClient.set(key, "10");
        await expect(a.run()).rejects.toThrow("Too many login attempts. Try again later.");
        await expectWindowTtl(key);
    });

    test("a failed EXPIRE call never leaves a counter without a TTL", async () => {
        const a = attempt();
        const key = pairKey(a.email, a.ip);
        used.push(key, ipKey(a.ip));
        const expire = spyOn(redisClient, "expire").mockImplementation(() => Promise.reject(new Error("redis down")));
        try {
            await a.run().catch(() => undefined);
        } finally {
            expire.mockRestore();
        }
        // INCR ran before the failing EXPIRE, so the counter exists; it must still expire.
        await expectWindowTtl(key);
    });
});
