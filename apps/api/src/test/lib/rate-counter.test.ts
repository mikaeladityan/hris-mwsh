import { beforeEach, describe, expect, test } from "bun:test";
import { redisClient } from "../../config/redis.js";
import { countWithinWindow } from "../../lib/rate-counter.js";
import { flushRedis } from "../setup.js";

const KEY = "test:rate-counter:key";

beforeEach(flushRedis);

describe("countWithinWindow", () => {
    test("counts from 1 and gives the key a TTL in the same step", async () => {
        const first = await countWithinWindow(KEY, 60);
        const second = await countWithinWindow(KEY, 60);

        expect([first.count, second.count]).toEqual([1, 2]);
        const ttl = await redisClient.ttl(KEY);
        expect(ttl).toBeGreaterThan(0);
        expect(ttl).toBeLessThanOrEqual(60);
        expect(first.ttl).toBeGreaterThan(0);
    });

    test("does not extend the window on a later call", async () => {
        await countWithinWindow(KEY, 60);
        await redisClient.expire(KEY, 10);

        const again = await countWithinWindow(KEY, 60);

        expect(again.ttl).toBeLessThanOrEqual(10);
    });

    test("gives a TTL to a counter that has none (a crash between INCR and EXPIRE)", async () => {
        await redisClient.set(KEY, "5");
        expect(await redisClient.ttl(KEY)).toBe(-1);

        const result = await countWithinWindow(KEY, 30);

        expect(result.count).toBe(6);
        const ttl = await redisClient.ttl(KEY);
        expect(ttl).toBeGreaterThan(0);
        expect(ttl).toBeLessThanOrEqual(30);
    });

    test("parallel calls get each count once, and the key always has a TTL", async () => {
        const results = await Promise.all(Array.from({ length: 25 }, () => countWithinWindow(KEY, 60)));

        expect(results.map((r) => r.count).sort((a, b) => a - b)).toEqual(Array.from({ length: 25 }, (_, i) => i + 1));
        expect(await redisClient.ttl(KEY)).toBeGreaterThan(0);
    });

    test("a counter expires and starts again at 1", async () => {
        await countWithinWindow(KEY, 1);
        await new Promise((resolve) => setTimeout(resolve, 1200));

        expect((await countWithinWindow(KEY, 1)).count).toBe(1);
    });
});
