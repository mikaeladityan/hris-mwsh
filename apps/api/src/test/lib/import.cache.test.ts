import { describe, expect, test, beforeEach } from "bun:test";
import { ImportCacheService } from "../../lib/utils/import.cache.js";
import { redisClient } from "../../config/redis.js";

const PREFIX = "test:import-cache";

describe("ImportCacheService — owner-aware save/get", () => {
    beforeEach(async () => {
        const keys = await redisClient.keys(`${PREFIX}:*`);
        if (keys.length > 0) await redisClient.del(...keys);
    });

    test("get returns the data when requester matches the owner", async () => {
        await ImportCacheService.save(PREFIX, "id-1", { total: 5 }, "owner@test.local");
        const result = await ImportCacheService.get<{ total: number }>(PREFIX, "id-1", "owner@test.local");
        expect(result).toEqual({ total: 5 });
    });

    test("get returns null when requester is not the owner", async () => {
        await ImportCacheService.save(PREFIX, "id-2", { total: 7 }, "owner@test.local");
        const result = await ImportCacheService.get<{ total: number }>(PREFIX, "id-2", "attacker@test.local");
        expect(result).toBeNull();
    });

    test("get returns null when the key does not exist, same as owner mismatch", async () => {
        const result = await ImportCacheService.get<{ total: number }>(PREFIX, "does-not-exist", "anyone@test.local");
        expect(result).toBeNull();
    });

    test("extendTTL and remove stay owner-agnostic", async () => {
        await ImportCacheService.save(PREFIX, "id-3", { total: 1 }, "owner@test.local");
        await ImportCacheService.extendTTL(PREFIX, "id-3", 60);
        const stillThere = await ImportCacheService.get<{ total: number }>(PREFIX, "id-3", "owner@test.local");
        expect(stillThere).toEqual({ total: 1 });

        await ImportCacheService.remove(PREFIX, "id-3");
        const afterRemove = await ImportCacheService.get<{ total: number }>(PREFIX, "id-3", "owner@test.local");
        expect(afterRemove).toBeNull();
    });
});
