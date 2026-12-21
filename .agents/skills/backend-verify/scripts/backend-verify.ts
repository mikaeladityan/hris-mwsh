#!/usr/bin/env bun
// Backend quality gate (backend-verify). Runs the steps in order from the repo root and stops at
// the first failure. Prints each command before it runs and a summary at the end.
//
//   bun .agents/skills/backend-verify/scripts/backend-verify.ts [--skip a,b] [--only a,b]
//
// Default steps: bun, prisma, migrate, conventions, arch, typecheck, shared, test, parity, web,
// security. Optional step (runs only when named in --only): migration-test.
//
// Database targets:
// - migrate: `prisma migrate status` against the development database (an exported DATABASE_URL
//   wins, else apps/api/.env) and the test database (apps/api/.env.test). Prisma CLI never reads
//   .env.test by itself, so the script passes the URL explicitly.
// - test, migration-test: an exported DATABASE_URL that is not a `_test` database is removed for
//   the step, so Bun loads apps/api/.env.test. src/test/preload.ts still refuses a non-test target.

import { existsSync, readFileSync } from "node:fs";
import { spawnSync } from "node:child_process";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { RELEASE_BRANCH, exactRefSha, fetchRefspec, prBase, remoteRef } from "../../../../scripts/base-branch";

/**
 * The diff base ref of the security scan: the full ref of the PR base of `branch` (flow §2.0.1). It fetches
 * origin/main and, for a staging-based branch, origin/staging. A failed fetch stops the step:
 * a staging-based branch never falls back to origin/main.
 */
/** `git fetch` arguments that update `origin/<name>` even when the fetch config tracks only `main`. */
export const fetchArgs = (name: string): string[] => ["fetch", "origin", fetchRefspec(name)];

export const securityBaseRef = (
    branch: string,
    fetchOk: (name: string) => boolean,
): { ref: string } | { error: string } => {
    for (const name of new Set([RELEASE_BRANCH, prBase(branch)])) {
        if (!fetchOk(name)) return { error: `could not fetch origin/${name}` };
    }
    return { ref: remoteRef(prBase(branch)) };
};

const here = dirname(fileURLToPath(import.meta.url));
const root = resolve(here, "..", "..", "..", "..");
const api = join(root, "apps", "api");

type Command = {
    argv: string[];
    /** Working directory relative to the repo root. */
    cwd?: string;
    /** Extra environment for this command. `null` removes the variable. */
    env?: Record<string, string | null>;
    /** Shown instead of argv when the argv holds a secret (a database URL). */
    label?: string;
};

type Step = {
    id: string;
    rule: string;
    /** Commands to run, built when the step starts, so env files are read only when needed.
     *  A string is an error that stops the gate before any command runs. */
    commands: () => Command[] | string;
    optional?: boolean;
};

const DEFAULT_STEPS = [
    "bun",
    "prisma",
    "migrate",
    "conventions",
    "arch",
    "typecheck",
    "shared",
    "test",
    "parity",
    "web",
    "security",
] as const;
const OPTIONAL_STEPS = ["migration-test"] as const;
const ALL_STEPS: readonly string[] = [...DEFAULT_STEPS, ...OPTIONAL_STEPS];

const fail = (message: string, code: number): never => {
    console.error(`backend-verify: ${message}`);
    process.exit(code);
};

const parse = (argv: string[]): { skip: Set<string>; only: Set<string> | null } => {
    const skip = new Set<string>();
    let only: Set<string> | null = null;
    for (let i = 0; i < argv.length; i += 1) {
        const flag = argv[i];
        const value = argv[i + 1];
        if ((flag === "--skip" || flag === "--only") && value && !value.startsWith("--")) {
            const ids = value.split(",").map((s) => s.trim()).filter((s) => s.length > 0);
            if (flag === "--skip") ids.forEach((id) => skip.add(id));
            else only = new Set(ids);
            i += 1;
        } else {
            fail(`unknown or incomplete argument ${flag ?? ""}`, 2);
        }
    }
    if (only && skip.size > 0) fail("use --only or --skip, not both", 2);
    for (const id of [...skip, ...(only ?? [])]) {
        if (!ALL_STEPS.includes(id)) fail(`unknown step ${id}; steps: ${ALL_STEPS.join(", ")}`, 2);
    }
    return { skip, only };
};

/** Reads one KEY=value line from an env file. Quotes around the value are removed. */
const envFileValue = (file: string, key: string): string | null => {
    if (!existsSync(file)) return null;
    const line = readFileSync(file, "utf8")
        .split("\n")
        .map((l) => l.trim())
        .find((l) => l.startsWith(`${key}=`));
    if (!line) return null;
    const value = line.slice(key.length + 1).trim().replace(/^["']|["']$/g, "");
    return value.length > 0 ? value : null;
};

/** True when the URL names a database whose name contains `_test` (src/test/test-environment.ts). */
const isTestDatabase = (url: string): boolean => {
    try {
        const parsed = new URL(url);
        return /^postgres(?:ql)?:$/.test(parsed.protocol) && /_test(?:$|_)/.test(parsed.pathname);
    } catch {
        return false;
    }
};

/** Database name only, so a URL with a password never reaches the output. */
const databaseName = (url: string): string => {
    try {
        return new URL(url).pathname.replace(/^\//, "") || "(none)";
    } catch {
        return "(invalid URL)";
    }
};

/**
 * The Prisma CLI must come from the workspace install. Without it, `bunx prisma` downloads the
 * newest release from the registry, which can be another major version with other commands.
 */
const prismaMissing = (): string | null =>
    [join(root, "node_modules", ".bin", "prisma"), join(api, "node_modules", ".bin", "prisma")].some((bin) => existsSync(bin))
        ? null
        : "Prisma CLI not installed in the workspace; run `bun install` first";

const developmentDatabaseUrl = (): string | null =>
    process.env.DATABASE_URL ?? envFileValue(join(api, ".env"), "DATABASE_URL");

const testDatabaseUrl = (): string | null => envFileValue(join(api, ".env.test"), "DATABASE_URL");

/** Removes an exported non-test DATABASE_URL, so Bun loads apps/api/.env.test for the step. */
const testEnv = (): Record<string, string | null> => {
    const exported = process.env.DATABASE_URL;
    return exported && !isTestDatabase(exported) ? { DATABASE_URL: null } : {};
};

const migrateCommands = (): Command[] | string => {
    const missing = prismaMissing();
    if (missing) return missing;
    const commands: Command[] = [];
    const development = developmentDatabaseUrl();
    const test = testDatabaseUrl();
    if (!development && !test) return "no DATABASE_URL (exported, apps/api/.env, or apps/api/.env.test)";
    if (test && !isTestDatabase(test)) return `apps/api/.env.test DATABASE_URL must name a _test database (found ${databaseName(test)})`;
    if (development) {
        commands.push({
            argv: ["bunx", "prisma", "migrate", "status"],
            cwd: "apps/api",
            env: { DATABASE_URL: development },
            label: `bunx prisma migrate status   # development database ${databaseName(development)}`,
        });
    }
    if (test && test !== development) {
        commands.push({
            argv: ["bunx", "prisma", "migrate", "status"],
            cwd: "apps/api",
            env: { DATABASE_URL: test },
            label: `bunx prisma migrate status   # test database ${databaseName(test)}`,
        });
    }
    return commands;
};

const steps: Step[] = [
    { id: "bun", rule: "AGENTS.md (Bun pin)", commands: () => [{ argv: ["bun", "scripts/check-bun-version.ts"] }] },
    {
        id: "prisma",
        rule: "D06",
        // validate reads the datasource URL through prisma.config.ts; any well-formed URL works.
        commands: () => {
            const missing = prismaMissing();
            if (missing) return missing;
            const url = developmentDatabaseUrl() ?? "postgresql://user:pass@localhost:5432/db";
            return [
                { argv: ["bunx", "prisma", "validate"], cwd: "apps/api", env: { DATABASE_URL: url } },
                { argv: ["bunx", "prisma", "generate"], cwd: "apps/api", env: { DATABASE_URL: url } },
            ];
        },
    },
    { id: "migrate", rule: "D01", commands: migrateCommands },
    {
        id: "conventions",
        rule: "R001–R013 → G01, G02, S02, D03, D04, D07, H01, H02, H05, A01, A05, E03, G06",
        commands: () => [{ argv: ["bun", "run", "check:conventions"], cwd: "apps/api" }],
    },
    {
        id: "arch",
        rule: "L1–L3, D1, B1, C1, C2, N1, N2, S1, Q1–Q4 → A01–A08, J07",
        commands: () => [{ argv: ["bun", "run", "check:arch"], cwd: "apps/api" }],
    },
    { id: "typecheck", rule: "G13", commands: () => [{ argv: ["bun", "run", "typecheck:heap"], cwd: "apps/api" }] },
    { id: "shared", rule: "H01, H02 (R009)", commands: () => [{ argv: ["bun", "run", "gate"], cwd: "packages/shared" }] },
    {
        id: "test",
        rule: "T01–T08, T11 (T04)",
        commands: () => {
            if (!existsSync(join(api, ".env.test")) && !(process.env.DATABASE_URL && isTestDatabase(process.env.DATABASE_URL))) {
                return "no apps/api/.env.test and no exported _test DATABASE_URL (backend-testing → Environment)";
            }
            return [{ argv: ["bun", "run", "test"], cwd: "apps/api", env: testEnv() }];
        },
    },
    { id: "parity", rule: "D06, H07", commands: () => [{ argv: ["bun", "scripts/check-parity.ts", "--strict"] }] },
    { id: "web", rule: "H06", commands: () => [{ argv: ["bunx", "turbo", "run", "typecheck", "--filter=@hris/web"], env: { NODE_OPTIONS: "--max-old-space-size=8192" } }] },
    {
        id: "security",
        rule: "S01, H02, D04, H04, J06 (BSEC001–BSEC005)",
        commands: () => {
            const head = spawnSync("git", ["symbolic-ref", "--short", "-q", "HEAD"], { cwd: root, encoding: "utf8" });
            const branch = head.status === 0 ? head.stdout.trim() : "";
            const fetchOk = (name: string): boolean => {
                console.log(`\n$ git ${fetchArgs(name).join(" ")}`);
                return spawnSync("git", fetchArgs(name), { cwd: root, stdio: "inherit" }).status === 0;
            };
            const selected = securityBaseRef(branch, fetchOk);
            if ("error" in selected) return selected.error;
            const baseRef = selected.ref;
            // Resolve the exact remote ref to a SHA; a local branch with the same name never stands in.
            const baseSha = exactRefSha(baseRef, root);
            if (!baseSha) return `${baseRef} does not exist after the fetch`;
            const base = spawnSync("git", ["merge-base", baseSha, "HEAD"], {
                cwd: root,
                encoding: "utf8",
            });
            if (base.status !== 0 || !base.stdout.trim()) {
                return `could not calculate the merge base of ${baseRef} and HEAD`;
            }
            return [{ argv: ["bun", "run", "check:security", "--", "--base", base.stdout.trim(), "--head", "HEAD"] }];
        },
    },
    {
        id: "migration-test",
        rule: "D01, D13",
        optional: true,
        commands: () => [{ argv: ["bun", "run", "test:migration"], cwd: "apps/api", env: testEnv() }],
    },
];

const runCommand = (command: Command): boolean => {
    console.log(`\n$ ${command.cwd ? `(cd ${command.cwd}) ` : ""}${command.label ?? command.argv.join(" ")}`);
    const env: Record<string, string | undefined> = { ...process.env };
    for (const [key, value] of Object.entries(command.env ?? {})) {
        if (value === null) delete env[key];
        else env[key] = value;
    }
    const [program, ...args] = command.argv;
    if (!program) return false;
    const result = spawnSync(program, args, {
        cwd: command.cwd ? join(root, command.cwd) : root,
        stdio: "inherit",
        env,
    });
    if (result.error) console.error(`backend-verify: cannot start ${program}: ${result.error.message}`);
    return result.status === 0;
};

const print = (results: string[]): void => {
    console.log("\nBackend verification:");
    for (const line of results) console.log(`- ${line}`);
};

const main = (): void => {
    const { skip, only } = parse(process.argv.slice(2));
    if (!existsSync(join(api, "package.json"))) fail("no apps/api/package.json; run from the HRIS repo", 2);

    const results: string[] = [];
    for (const step of steps) {
        const selected = only ? only.has(step.id) : !skip.has(step.id) && !step.optional;
        if (!selected) {
            if (!step.optional || only) results.push(`${step.id} ⏭️ skipped`);
            continue;
        }

        const commands = step.commands();
        if (typeof commands === "string") {
            console.error(`backend-verify: ${step.id}: ${commands}`);
            results.push(`${step.id} ❌ ${commands}`);
            print(results);
            process.exit(1);
        }
        for (const command of commands) {
            if (!runCommand(command)) {
                results.push(`${step.id} ❌ failed (${step.rule})`);
                print(results);
                process.exit(1);
            }
        }
        results.push(`${step.id} ✅`);
    }
    print(results);
};

if (import.meta.main) main();
