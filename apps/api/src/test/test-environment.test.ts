import { describe, expect, test } from "bun:test";
import {
    assertTestEnvironment, developmentTargets, isLocalTestDatabaseUrl, isLoopbackHost,
    TEST_REDIS_PORT, workerDatabaseName, workerDatabaseUrl,
} from "./test-environment.js";

const isolated = {
    nodeEnv: "test", databaseUrl: "postgresql://local@localhost/flamboyan_test",
    redisDb: "1", developmentDatabaseUrl: "postgresql://local@localhost/erp_v1", developmentRedisDb: "0",
};

describe("destructive test environment guard", () => {
    test("accepts isolated local and CI test targets", () => {
        expect(() => assertTestEnvironment(isolated)).not.toThrow();
        expect(() => assertTestEnvironment({ nodeEnv: "test", databaseUrl: isolated.databaseUrl, redisDb: "0" })).not.toThrow();
    });
    test("rejects a child test process inheriting development targets", () => {
        expect(() => assertTestEnvironment({ ...isolated, databaseUrl: isolated.developmentDatabaseUrl, redisDb: "0" })).toThrow("database");
    });
    test("rejects the development database even if its name ends in test", () => {
        expect(() => assertTestEnvironment({ ...isolated, developmentDatabaseUrl: isolated.databaseUrl })).toThrow("development");
    });
    test("rejects shared development Redis before FLUSHDB", () => {
        expect(() => assertTestEnvironment({ ...isolated, redisDb: "0" })).toThrow("Redis");
    });
    test("uses development Redis default 0 when .env omits its index", () => {
        const development = developmentTargets('DATABASE_URL="postgresql://local@localhost/erp_v1"');
        expect(() => assertTestEnvironment({ ...isolated, redisDb: "0", ...development })).toThrow("Redis");
        expect(developmentTargets(undefined).developmentRedisDb).toBeUndefined();
    });
    test("database-only migration guard still rejects dev and needs no Redis", () => {
        expect(() => assertTestEnvironment({ nodeEnv: "test", databaseUrl: isolated.databaseUrl }, true)).not.toThrow();
        expect(() => assertTestEnvironment({ ...isolated, databaseUrl: isolated.developmentDatabaseUrl }, true)).toThrow("database");
    });
    test("rejects missing or malformed settings without exposing credentials", () => {
        for (const databaseUrl of [undefined, "not-a-url", "postgresql://sensitive:password@localhost/erp_v1"]) {
            expect(() => assertTestEnvironment({ ...isolated, databaseUrl })).toThrow("database");
            try { assertTestEnvironment({ ...isolated, databaseUrl }); } catch (error) {
                expect(error instanceof Error ? error.message : "").not.toContain("password");
            }
        }
        expect(() => assertTestEnvironment({ ...isolated, nodeEnv: "development" })).toThrow("NODE_ENV");
        expect(() => assertTestEnvironment({ ...isolated, redisDb: "bad" })).toThrow("Redis");
    });
});

describe("local migration test database", () => {
    const local = (name: string, extra = "") => new URL(`postgresql://local@localhost:5432/${name}${extra}`);
    test("accepts any local database whose name follows the _test rule", () => {
        expect(isLocalTestDatabaseUrl(local("flamboyan_test"))).toBe(true);
        expect(isLocalTestDatabaseUrl(local("flamboyan_rbac_test"))).toBe(true);
        expect(isLocalTestDatabaseUrl(local("flamboyan_baseline_test", "?schema=public"))).toBe(true);
        expect(isLocalTestDatabaseUrl(new URL("postgresql://local@127.0.0.1/flamboyan_test_2"))).toBe(true);
    });
    test("rejects a non-test name, a remote host, another port, extra options, or no user", () => {
        expect(isLocalTestDatabaseUrl(local("flamboyan"))).toBe(false);
        expect(isLocalTestDatabaseUrl(local("contest"))).toBe(false);
        expect(isLocalTestDatabaseUrl(new URL("postgresql://local@db.example.com/flamboyan_test"))).toBe(false);
        expect(isLocalTestDatabaseUrl(new URL("postgresql://local@localhost:6543/flamboyan_test"))).toBe(false);
        expect(isLocalTestDatabaseUrl(local("flamboyan_test", "?sslmode=disable"))).toBe(false);
        expect(isLocalTestDatabaseUrl(new URL("postgresql://localhost/flamboyan_test"))).toBe(false);
        expect(isLocalTestDatabaseUrl(new URL("mysql://local@localhost/flamboyan_test"))).toBe(false);
    });
});

describe("parallel worker guard", () => {
    const workerTarget = {
        nodeEnv: "test",
        databaseUrl: "postgresql://local@localhost:5432/flamboyan_test_w2?schema=public",
        redisHost: "127.0.0.1", redisPort: String(TEST_REDIS_PORT), redisDb: "2", workerId: "2",
        developmentDatabaseUrl: "postgresql://local@localhost/erp_v1", developmentRedisDb: "1",
    };

    test("accepts worker K on its own clone and its own index of the test Redis", () => {
        expect(() => assertTestEnvironment(workerTarget)).not.toThrow();
    });
    test("rejects a database name without the worker suffix or with another worker's id", () => {
        const noSuffix = { ...workerTarget, databaseUrl: "postgresql://local@localhost:5432/flamboyan_test?schema=public" };
        const otherWorker = { ...workerTarget, databaseUrl: "postgresql://local@localhost:5432/flamboyan_test_w1?schema=public" };
        expect(() => assertTestEnvironment(noSuffix)).toThrow("_w2");
        expect(() => assertTestEnvironment(otherWorker)).toThrow("_w2");
    });
    test("rejects the shared Redis server and an index that is not the worker id", () => {
        expect(() => assertTestEnvironment({ ...workerTarget, redisPort: "6379" })).toThrow("6380");
        expect(() => assertTestEnvironment({ ...workerTarget, redisDb: "3" })).toThrow("Redis index");
    });
    test("rejects a remote Postgres URL and a non-loopback Redis host", () => {
        const remoteDatabase = { ...workerTarget, databaseUrl: "postgresql://local@db.example.com:5432/flamboyan_test_w2?schema=public" };
        expect(() => assertTestEnvironment(remoteDatabase)).toThrow("local Postgres");
        expect(() => assertTestEnvironment({ ...workerTarget, redisHost: "redis.example.com" })).toThrow("loopback");
    });
    test("accepts the worker index even when the development .env uses the same index number", () => {
        const workerOne = {
            ...workerTarget, workerId: "1", redisDb: "1",
            databaseUrl: "postgresql://local@localhost:5432/flamboyan_test_w1?schema=public",
            developmentRedisDb: "1",
        };
        expect(() => assertTestEnvironment(workerOne)).not.toThrow();
    });
    test("keeps the database rule without the Redis rules for a migration-only run", () => {
        expect(() => assertTestEnvironment({
            nodeEnv: "test", workerId: "2",
            databaseUrl: "postgresql://local@localhost:5432/flamboyan_test_w2?schema=public",
        }, true)).not.toThrow();
        expect(() => assertTestEnvironment({
            nodeEnv: "test", workerId: "2",
            databaseUrl: "postgresql://local@localhost:5432/flamboyan_test?schema=public",
        }, true)).toThrow("_w2");
    });
    test("rejects a worker id without a Redis index", () => {
        expect(() => assertTestEnvironment({ ...workerTarget, redisDb: undefined })).toThrow("Redis index");
    });
});

describe("parallel worker database name", () => {
    const base = "postgresql://local@localhost:5432/flamboyan_test?schema=public";
    test("appends the worker suffix and keeps the rest of the URL", () => {
        expect(workerDatabaseUrl(base, "3")).toBe("postgresql://local@localhost:5432/flamboyan_test_w3?schema=public");
        expect(workerDatabaseName("flamboyan_test", "3")).toBe("flamboyan_test_w3");
    });
    test("is idempotent for a name that already carries a worker suffix", () => {
        const once = workerDatabaseUrl(base, "1") ?? "";
        expect(workerDatabaseUrl(once, "1")).toBe(once);
        expect(workerDatabaseUrl(once, "2")).toBe("postgresql://local@localhost:5432/flamboyan_test_w2?schema=public");
    });
    test("returns no URL for input that is not a URL, so the guard reports it", () => {
        expect(workerDatabaseUrl("not-a-url", "1")).toBeUndefined();
        expect(workerDatabaseUrl("postgresql://local@localhost:5432/", "1")).toBeUndefined();
    });
});

describe("loopback host", () => {
    test("accepts localhost, 127.0.0.1, and ::1 only", () => {
        for (const host of ["localhost", "127.0.0.1", "::1"]) expect(isLoopbackHost(host)).toBe(true);
        for (const host of ["redis.example.com", "10.0.0.5", "", undefined]) expect(isLoopbackHost(host)).toBe(false);
    });
});
