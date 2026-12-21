#!/usr/bin/env bun
/**
 * `bun run test` — the test entry of apps/api.
 *
 * A path argument selects one scoped serial run (`bun run test src/test/<module>/`), so two tracks
 * can check their own module at the same time: no clone, no run lock, no test Redis on 6380. It
 * runs the serial bun test command with the package timeout and the migration ignore pattern, with
 * NODE_ENV=test on the `.env.test` database and Redis index, and exits with the test exit code.
 *
 * Without a path argument it runs the parallel full suite (ADR 0011, T11). Order: guards (no
 * write) -> test Redis on 6380 -> run lock -> `prisma migrate deploy` on the `.env.test` database
 * once -> drop and clone `<name>_w1.._wN` from it -> `bun test --parallel=N`. The preload of each
 * worker then moves that worker to its own clone and its own Redis index.
 *
 * Usage: bun scripts/test-parallel.ts [--workers=<N>]        parallel full run
 *        bun scripts/test-parallel.ts <path> [<path>...]     serial run of those paths
 */
import { Client } from "pg";
import { Redis } from "ioredis";
import { fileURLToPath } from "node:url";
import {
    assertTestEnvironment, developmentTargets, isLocalTestDatabaseUrl, isLoopbackHost,
    TEST_REDIS_PORT, workerDatabaseName,
} from "../src/test/test-environment.js";

/** The start command of the dedicated test Redis (ADR 0011, AC5b). This script never starts it. */
export const TEST_REDIS_START_COMMAND = "redis-server --port 6380 --save '' --appendonly no --daemonize yes";

/**
 * The worker count that T13 measured on this machine (Bun 1.4.5, commit `f95561dfa`, full suite of
 * 7795 tests): 4 and 8 workers tie at 142-147 s, 2 workers take 208 s, serial takes 220 s, and 6
 * workers failed the load-sensitive tests. Four keeps 28 fewer connections than eight.
 */
export const DEFAULT_WORKERS = 4;

/** The machine has 10 cores; a larger count only adds connections and memory. */
export const MAX_WORKERS = 16;

const APP_DIR = fileURLToPath(new URL("..", import.meta.url));
const ENV_TEST_FILE = new URL("../.env.test", import.meta.url);
const ENV_DEVELOPMENT_FILE = new URL("../.env", import.meta.url);
const TEST_FLAGS = ["--timeout", "60000", "--path-ignore-patterns", "**/migration/**"];

export type ParallelPlan = {
    databaseUrl: string;
    databaseName: string;
    redisHost: string;
    redisPort: number;
    workers: number;
    childEnvironment: Record<string, string>;
};

/** The mode that argv selects: a path argument means one serial run of those paths (BR6). */
export type TestRunPlan = { mode: "parallel" } | { mode: "serial"; paths: string[] };

/** A refused argument combination, with the process exit code main uses for it. */
export class ScopedRunRefusal extends Error {
    readonly exitCode = 2;
}

/** An argument is a test path or file filter when it is not an option (BR6). */
function isPathArgument(argument: string): boolean {
    return !argument.startsWith("--");
}

/**
 * `--workers` belongs to the full parallel run only. A scoped run is serial, so the combination is
 * refused instead of silently running the whole suite in parallel (BR6).
 */
export function planTestRun(argv: readonly string[]): TestRunPlan {
    const paths = argv.filter(isPathArgument);
    if (paths.length === 0) return { mode: "parallel" };
    const wantsWorkers = argv.some((argument) => argument === "--workers" || argument.startsWith("--workers="));
    if (wantsWorkers) {
        throw new ScopedRunRefusal(
            "--workers applies to the full parallel run only. A scoped run is serial: drop --workers and run " +
            `\`bun run --cwd apps/api test ${paths.join(" ")}\`.`,
        );
    }
    return { mode: "serial", paths };
}

/** The serial command of a scoped run: the same flags as `test:serial`, then the paths (BR6). */
export function serialTestArguments(argv: readonly string[]): string[] {
    return [process.execPath, "test", "--serial", ...TEST_FLAGS, ...argv];
}

export function parseWorkerCount(
    argv: readonly string[],
    environment: Record<string, string | undefined>,
): number {
    const option = argv.find((argument) => argument === "--workers" || argument.startsWith("--workers="));
    if (option === "--workers") throw new Error("workers: --workers needs a value, for example --workers=4");
    const raw = option?.startsWith("--workers=") ? option.slice("--workers=".length) : environment.TEST_PARALLEL_WORKERS;
    if (raw === undefined) return DEFAULT_WORKERS;
    const workers = Number(raw);
    if (raw.trim() === "" || !Number.isInteger(workers) || workers < 1 || workers > MAX_WORKERS) {
        throw new Error(`workers: expected a whole number from 1 to ${MAX_WORKERS}, got "${raw}"`);
    }
    return workers;
}

/**
 * The guarded targets of one parallel run. Every check runs before the first connection, the first
 * lock, and the first write (AC5b, AC7, AC10, AC11).
 */
export function planParallelRun(input: {
    environment: Record<string, string | undefined>;
    development?: string;
    argv?: readonly string[];
}): ParallelPlan {
    const environment = input.environment;
    assertTestEnvironment({
        nodeEnv: "test",
        databaseUrl: environment.DATABASE_URL,
        redisDb: environment.REDIS_DB ?? "0",
        redisHost: environment.REDIS_HOST,
        ...developmentTargets(input.development),
    });
    const databaseUrl = environment.DATABASE_URL ?? "";
    // assertTestEnvironment proved the URL parses; the parallel path also needs a local server (AC11).
    const database = new URL(databaseUrl);
    if (!isLocalTestDatabaseUrl(database)) {
        throw new Error("Parallel tests require a local Postgres URL (localhost:5432, a _test name, no extra option)");
    }
    const redisHost = environment.REDIS_HOST ?? "";
    if (!isLoopbackHost(redisHost)) throw new Error("Parallel tests require a loopback Redis host");

    const childEnvironment: Record<string, string> = {};
    for (const [key, value] of Object.entries(environment)) if (value !== undefined) childEnvironment[key] = value;
    childEnvironment.NODE_ENV = "test";
    return {
        databaseUrl,
        databaseName: database.pathname.replace(/^\//, ""),
        redisHost,
        redisPort: TEST_REDIS_PORT,
        workers: parseWorkerCount(input.argv ?? [], environment),
        childEnvironment,
    };
}

export function workerDatabaseNames(databaseName: string, workers: number): string[] {
    return Array.from({ length: workers }, (_, index) => workerDatabaseName(databaseName, String(index + 1)));
}

/** Every identifier comes from the guarded database name; quoting keeps a stray quote harmless. */
function quoteIdentifier(identifier: string): string {
    return `"${identifier.replace(/"/g, '""')}"`;
}

/**
 * The three statements that replace a worker database with a fresh clone of the migrated template
 * (BR4, AC6) and cut its durability to `synchronous_commit = off` (BR7, AC9, N2).
 */
export function cloneStatements(databaseName: string, workerId: number): string[] {
    const worker = workerDatabaseName(databaseName, String(workerId));
    return [
        `DROP DATABASE IF EXISTS ${quoteIdentifier(worker)}`,
        `CREATE DATABASE ${quoteIdentifier(worker)} TEMPLATE ${quoteIdentifier(databaseName)}`,
        `ALTER DATABASE ${quoteIdentifier(worker)} SET synchronous_commit = off`,
    ];
}

/** `synchronous_commit = off` on the template; never `fsync`, `full_page_writes`, or a server setting (BR7). */
export function durabilityStatement(databaseName: string): string {
    return `ALTER DATABASE ${quoteIdentifier(databaseName)} SET synchronous_commit = off`;
}

/** The `postgres` maintenance database of the same server: the run lock and the DDL live there. */
export function maintenanceDatabaseUrl(databaseUrl: string): string {
    let url: URL;
    try { url = new URL(databaseUrl); } catch {
        throw new Error("Parallel tests need a valid test DATABASE_URL for the maintenance database connection");
    }
    url.pathname = "/postgres";
    url.search = "";
    return url.toString();
}

export function redisStartHint(host: string): string {
    return `The test Redis is not reachable on ${host}:${TEST_REDIS_PORT}.\nStart it with: ${TEST_REDIS_START_COMMAND}`;
}

export async function assertTestRedis(host: string, port: number = TEST_REDIS_PORT): Promise<void> {
    const probe = new Redis({
        host, port, lazyConnect: true, connectTimeout: 2000,
        maxRetriesPerRequest: 1, enableOfflineQueue: false, retryStrategy: () => null,
    });
    // The promise below reports the failure; this handler keeps ioredis from printing its own trace.
    probe.on("error", () => undefined);
    try {
        await probe.connect();
        if (await probe.ping() !== "PONG") throw new Error("PING did not answer PONG");
    } catch {
        throw new Error(redisStartHint(host));
    } finally {
        probe.disconnect();
    }
}

/** A session advisory lock on the maintenance database, keyed by the test database name (AC10, N5). */
export async function lockRun(client: Pick<Client, "query">, databaseName: string): Promise<boolean> {
    const result = await client.query<{ locked: boolean }>(
        "SELECT pg_try_advisory_lock(hashtext($1)::bigint) AS locked", [databaseName],
    );
    return result.rows[0]?.locked === true;
}

export async function unlockRun(client: Pick<Client, "query">, databaseName: string): Promise<void> {
    await client.query("SELECT pg_advisory_unlock(hashtext($1)::bigint)", [databaseName]);
}

/**
 * The second run lock, keyed by the shared test Redis target (AC10, BR3). Every worktree points at
 * the same 6380 server and the same indexes 1..N, so a different test database is not enough: one
 * run's `flushRedis()` would delete the keys of the other.
 */
export function testRedisLockKey(host: string, port: number = TEST_REDIS_PORT): string {
    return `erp-test-redis:${lockHostName(host)}:${port}`;
}

/**
 * One name for every spelling that reaches the same loopback address. Without it `localhost` and
 * `127.0.0.1` build two keys for one server, and two worktrees both take the lock (BR3).
 */
function lockHostName(host: string): string {
    return ["localhost", "127.0.0.1", "::1", "[::1]"].includes(host) ? "localhost" : host;
}

export type RunLockTarget = { databaseName: string; redisHost: string; redisPort?: number };

/**
 * Takes both run locks before the first write: the test database and the shared test Redis
 * (AC10, BR3). Returns the target another run holds, or `undefined` when this run owns both. A
 * refusal releases whatever this session already took, so the next run is not blocked by it.
 */
export async function lockParallelRun(
    client: Pick<Client, "query">,
    target: RunLockTarget,
): Promise<"database" | "test-redis" | undefined> {
    if (!await lockRun(client, target.databaseName)) return "database";
    if (!await lockRun(client, testRedisLockKey(target.redisHost, target.redisPort))) {
        await unlockRun(client, target.databaseName);
        return "test-redis";
    }
    return undefined;
}

/** Releases both run locks in the reverse order of `lockParallelRun`. */
export async function unlockParallelRun(client: Pick<Client, "query">, target: RunLockTarget): Promise<void> {
    await unlockRun(client, testRedisLockKey(target.redisHost, target.redisPort));
    await unlockRun(client, target.databaseName);
}

/** The refusal message: names the held target and the command that runs without the test Redis. */
export function blockedRunMessage(blocker: "database" | "test-redis", target: RunLockTarget): string {
    const serial = "`bun run --cwd apps/api test:serial` runs without the test Redis and the worker databases.";
    if (blocker === "test-redis") {
        return `Another parallel test run uses the test Redis ${target.redisHost}:${target.redisPort ?? TEST_REDIS_PORT} ` +
            `with the test database ${target.databaseName}. Stop it first. ${serial}`;
    }
    return `Another parallel test run holds the lock of ${target.databaseName}. Stop it first. ${serial}`;
}

/** Minimal `KEY=value` reader: quotes stripped, comments and blank lines skipped. */
export function parseEnvironmentFile(text: string): Record<string, string> {
    const values: Record<string, string> = {};
    for (const line of text.split("\n")) {
        const match = line.match(/^\s*([A-Za-z0-9_]+)\s*=\s*(.*)$/);
        if (!match) continue;
        values[match[1]!] = match[2]!.trim().replace(/^(["'])(.*)\1$/, "$2");
    }
    return values;
}

async function readEnvironmentFile(url: URL): Promise<string | undefined> {
    const file = Bun.file(url);
    return await file.exists() ? await file.text() : undefined;
}

async function run(command: string[], environment: Record<string, string | undefined>): Promise<number> {
    const child = Bun.spawn(command, {
        cwd: APP_DIR, env: environment, stdout: "inherit", stderr: "inherit", stdin: "inherit",
    });
    return await child.exited;
}

async function main(argv: readonly string[]): Promise<number> {
    let runPlan: TestRunPlan;
    try {
        runPlan = planTestRun(argv);
    } catch (error) {
        if (error instanceof ScopedRunRefusal) {
            console.error(error.message);
            return error.exitCode;
        }
        throw error;
    }
    const envTest = await readEnvironmentFile(ENV_TEST_FILE);
    if (envTest === undefined) {
        console.error("apps/api/.env.test is missing. Create it from .env.example with a _test database.");
        return 1;
    }
    const testEnvironment = parseEnvironmentFile(envTest);
    // BR6: a scoped run takes no test Redis, no lock, and no clone. The preload applies the same
    // guards as the serial run. The parsed `.env.test` values override the `.env` values that Bun
    // loaded for this wrapper, because an inherited variable would shadow `.env.test` in the child.
    if (runPlan.mode === "serial") {
        return await run(serialTestArguments(argv), { ...process.env, ...testEnvironment, NODE_ENV: "test" });
    }
    const plan = planParallelRun({
        environment: testEnvironment,
        development: await readEnvironmentFile(ENV_DEVELOPMENT_FILE),
        argv,
    });
    await assertTestRedis(plan.redisHost);

    const client = new Client({ connectionString: maintenanceDatabaseUrl(plan.databaseUrl) });
    await client.connect();
    const lockTarget = { databaseName: plan.databaseName, redisHost: plan.redisHost, redisPort: plan.redisPort };
    let locked = false;
    try {
        const blocker = await lockParallelRun(client, lockTarget);
        if (blocker !== undefined) {
            console.error(blockedRunMessage(blocker, lockTarget));
            return 1;
        }
        locked = true;
        // AC6, BR4: the template is migrated once per run, before any clone exists.
        const migrate = await run([process.execPath, "x", "prisma", "migrate", "deploy"], {
            ...process.env, ...plan.childEnvironment, DATABASE_URL: plan.databaseUrl,
        });
        if (migrate !== 0) return migrate;

        console.log(`Parallel API tests: ${plan.workers} workers, ${plan.databaseName}_w1.._w${plan.workers}, ` +
            `Redis ${plan.redisHost}:${plan.redisPort} index 1..${plan.workers}`);
        for (let worker = 1; worker <= plan.workers; worker++) {
            for (const statement of cloneStatements(plan.databaseName, worker)) await client.query(statement);
        }
        await client.query(durabilityStatement(plan.databaseName));

        return await run([process.execPath, "test", `--parallel=${plan.workers}`, ...TEST_FLAGS], {
            ...process.env, ...plan.childEnvironment,
        });
    } finally {
        if (locked) await unlockParallelRun(client, lockTarget);
        await client.end();
    }
}

if (import.meta.main) {
    try {
        process.exit(await main(process.argv.slice(2)));
    } catch (error) {
        console.error(error instanceof Error ? error.message : String(error));
        process.exit(1);
    }
}
