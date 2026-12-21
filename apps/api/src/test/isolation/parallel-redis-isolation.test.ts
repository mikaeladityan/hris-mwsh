import { describe, expect, test } from "bun:test";
import { Redis } from "ioredis";
import { redisClient } from "../../config/redis.js";
import { TEST_REDIS_PORT } from "../test-environment.js";

// AC5 (BR3): a worker flushes only its own index of the dedicated test Redis on port 6380, and no
// key of the run reaches the shared Redis on 6379. Without a worker id the file proves the serial
// contract instead (AC8): the shared Redis and the index named by .env.test.
const PREFIX = "iso-redis-";
const workerId = process.env.BUN_TEST_WORKER_ID;
const redisHost = process.env.REDIS_HOST ?? "127.0.0.1";
const redisPassword = process.env.REDIS_PASSWORD || undefined;
const configuredPort = Number(process.env.REDIS_PORT);
const configuredDb = Number(process.env.REDIS_DB);

describe("parallel Redis isolation", () => {
    test("pins the worker to its own index of the test Redis", () => {
        if (workerId !== undefined) {
            expect(redisClient.options.port).toBe(TEST_REDIS_PORT);
            expect(redisClient.options.db).toBe(Number(workerId));
            return;
        }

        expect(redisClient.options.port).toBe(configuredPort);
        expect(redisClient.options.db).toBe(configuredDb);
    });

    test("keeps the keys of another index of the test Redis after its own flush (AC5)", async () => {
        const ownKey = `${PREFIX}${workerId ?? "serial"}`;
        if (workerId === undefined) {
            // The serial run shares the Redis on 6379 and writes nothing to it: no write and no flush
            // to prove (AC8). Only the configuration and the absence of a key of this file are checked.
            expect(redisClient.options.port).toBe(configuredPort);
            expect(redisClient.options.port).not.toBe(TEST_REDIS_PORT);
            expect(redisClient.options.db).toBe(configuredDb);
            expect(await redisClient.keys(`${PREFIX}*`)).toEqual([]);
            return;
        }

        // Index 0 of the test Redis belongs to no worker, so a sentinel there proves the flush scope.
        const sentinelKey = `${PREFIX}sentinel`;
        const otherIndex = new Redis({
            host: redisHost, port: TEST_REDIS_PORT, password: redisPassword, db: 0,
            lazyConnect: true, maxRetriesPerRequest: 1, enableOfflineQueue: false,
        });
        otherIndex.on("error", () => undefined);
        await otherIndex.connect();
        try {
            await otherIndex.set(sentinelKey, "keep");
            await redisClient.set(ownKey, "1");

            await redisClient.flushdb();

            expect(await otherIndex.get(sentinelKey)).toBe("keep");
            expect(await redisClient.exists(ownKey)).toBe(0);
        } finally {
            await otherIndex.del(sentinelKey);
            otherIndex.disconnect();
        }
    });

    test("writes no key to the shared Redis on 6379 (AC5)", async () => {
        const ownKey = `${PREFIX}${workerId ?? "serial"}`;
        if (workerId === undefined) {
            // The serial command runs on the configured Redis (6379 in CI, .env.test elsewhere), so its key belongs to that Redis.
            expect(redisClient.options.port).toBe(configuredPort);
            expect(await redisClient.exists(ownKey)).toBe(0);
            return;
        }

        const shared = new Redis({
            host: redisHost, port: 6379, password: redisPassword, lazyConnect: true,
            maxRetriesPerRequest: 1, enableOfflineQueue: false,
        });
        shared.on("error", () => undefined);
        await shared.connect();
        try {
            expect(await shared.exists(ownKey)).toBe(0);
        } finally {
            shared.disconnect();
        }
    });
});
