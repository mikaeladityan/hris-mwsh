type TestEnvironment = {
    nodeEnv?: string;
    databaseUrl?: string;
    redisDb?: string;
    redisHost?: string;
    redisPort?: string;
    // Set under `bun test --parallel=<N>` (Bun exposes BUN_TEST_WORKER_ID, 1-based). ADR 0011.
    workerId?: string;
    developmentDatabaseUrl?: string;
    developmentRedisDb?: string;
};

/**
 * The dedicated test Redis of a parallel run (ADR 0011, BR3). It holds no persistence, so a flush of
 * one worker index never touches the shared Redis on 6379 or the development cache.
 */
export const TEST_REDIS_PORT = 6380;

export function assertTestEnvironment(target: TestEnvironment, databaseOnly = false): void {
    if (target.nodeEnv !== "test") throw new Error("Destructive tests require NODE_ENV=test");
    let database: URL;
    try { database = new URL(target.databaseUrl ?? ""); } catch {
        throw new Error("Destructive tests require a valid test database");
    }
    if (!/^postgres(?:ql)?:$/.test(database.protocol) || !TEST_DATABASE_NAME.test(database.pathname)) {
        throw new Error("Destructive tests require a database named with _test");
    }
    if (target.developmentDatabaseUrl) {
        const development = new URL(target.developmentDatabaseUrl);
        if (database.hostname === development.hostname &&
            (database.port || "5432") === (development.port || "5432") &&
            database.pathname === development.pathname) {
            throw new Error("Destructive tests cannot target the development database");
        }
    }
    if (target.workerId !== undefined) assertWorkerDatabase(target.workerId, database);
    if (databaseOnly) return;
    if (target.workerId !== undefined) {
        assertWorkerRedis(target.workerId, target);
        return;
    }
    const redisDb = Number(target.redisDb);
    if (target.redisDb === undefined || !Number.isInteger(redisDb) || redisDb < 0 ||
        (target.developmentRedisDb !== undefined && redisDb === Number(target.developmentRedisDb))) {
        throw new Error("Destructive tests require an isolated Redis database");
    }
}

/**
 * Worker K owns the clone `<name>_w<K>` of the `.env.test` database on the local server (BR3, AC4).
 * A remote URL or another server fails before the first write (AC11).
 */
function assertWorkerDatabase(workerId: string, database: URL): void {
    if (!database.pathname.replace(/^\//, "").endsWith(`_w${workerId}`)) {
        throw new Error(`Parallel tests require the worker database to end with _w${workerId}`);
    }
    if (!isLocalTestDatabaseUrl(database)) {
        throw new Error("Parallel tests require a local Postgres URL");
    }
}

/**
 * Worker K uses index K of the test Redis on port 6380 (BR3, AC5). The development Redis rule on the
 * index number does not apply: worker K writes to a different server, so the number may repeat.
 */
function assertWorkerRedis(workerId: string, target: TestEnvironment): void {
    if (target.redisPort !== String(TEST_REDIS_PORT)) {
        throw new Error(`Parallel tests require the test Redis on port ${TEST_REDIS_PORT}`);
    }
    const redisDb = Number(target.redisDb ?? "");
    if (target.redisDb === undefined || !Number.isInteger(redisDb) || redisDb !== Number(workerId)) {
        throw new Error(`Parallel tests require the worker Redis index ${workerId}`);
    }
    if (!isLoopbackHost(target.redisHost)) throw new Error("Parallel tests require a loopback Redis host");
}

/** The `_test` name rule shared by every destructive test target. */
const TEST_DATABASE_NAME = /_test(?:$|_)/;

/** A worker suffix this module wrote. Stripped before it writes the current worker id. */
const WORKER_SUFFIX = /_w\d+$/;

/**
 * A local Postgres database that a migration test may use: localhost on the default port, a named
 * user, a `_test` name, and no option other than `?schema=public`. Callers still run
 * `assertCurrentTestEnvironment`, which also refuses the development database.
 */
export function isLocalTestDatabaseUrl(url: URL): boolean {
    return ["postgres:", "postgresql:"].includes(url.protocol)
        && ["localhost", "127.0.0.1"].includes(url.hostname) && (url.port || "5432") === "5432"
        && TEST_DATABASE_NAME.test(url.pathname) && url.username.length > 0
        && (!url.search || url.search === "?schema=public") && !url.hash;
}

/** A loopback host only: the test Redis of a parallel run never leaves this machine (AC11). */
export function isLoopbackHost(host: string | undefined): boolean {
    return host !== undefined && ["localhost", "127.0.0.1", "::1"].includes(host);
}

/** The per-worker database name: `<name>_w<K>`, with any earlier worker suffix replaced. */
export function workerDatabaseName(databaseName: string, workerId: string): string {
    return `${databaseName.replace(WORKER_SUFFIX, "")}_w${workerId}`;
}

/**
 * The `DATABASE_URL` of worker K. Returns `undefined` when the URL does not parse, so the guard
 * reports that instead of this function.
 */
export function workerDatabaseUrl(databaseUrl: string, workerId: string): string | undefined {
    let url: URL;
    try { url = new URL(databaseUrl); } catch { return undefined; }
    const name = url.pathname.replace(/^\//, "");
    if (!name) return undefined;
    url.pathname = `/${workerDatabaseName(name, workerId)}`;
    return url.toString();
}

/**
 * The disposable database of the CI `backend-migration` job (`.github/workflows/sop-gate.yml`), or a
 * local `_test` database. Every migration test accepts both.
 */
export function isMigrationTestDatabaseUrl(url: URL): boolean {
    const ciDatabase = ["postgres:", "postgresql:"].includes(url.protocol)
        && url.hostname === "127.0.0.1" && url.port === "55439" && url.pathname === "/hris_ci_test"
        && url.username === "hris_ci" && !url.search && !url.hash;
    return ciDatabase || isLocalTestDatabaseUrl(url);
}

export function developmentTargets(development?: string): Pick<TestEnvironment, "developmentDatabaseUrl" | "developmentRedisDb"> {
    const value = (key: string): string | undefined => {
        const raw = development?.match(new RegExp(`^\\s*${key}\\s*=\\s*(.*)$`, "m"))?.[1]?.trim();
        return raw?.replace(/^(["'])(.*)\1$/, "$2");
    };
    return {
        developmentDatabaseUrl: value("DATABASE_URL"),
        developmentRedisDb: development === undefined ? undefined : value("REDIS_DB") ?? "0",
    };
}

export async function assertCurrentTestEnvironment(databaseOnly = false): Promise<void> {
    const developmentFile = Bun.file(new URL("../../.env", import.meta.url));
    const development = await developmentFile.exists() ? await developmentFile.text() : undefined;
    assertTestEnvironment({
        nodeEnv: process.env.NODE_ENV, databaseUrl: process.env.DATABASE_URL,
        redisDb: process.env.REDIS_DB ?? "0", redisHost: process.env.REDIS_HOST,
        redisPort: process.env.REDIS_PORT, workerId: process.env.BUN_TEST_WORKER_ID,
        ...developmentTargets(development),
    }, databaseOnly);
}
