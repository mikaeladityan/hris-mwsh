#!/usr/bin/env bun
// Fail a branch that changes a golden fixture case without a new approval (rule T13).
// Design: docs/architecture/0019-golden-fixtures.md Decision 6. branch-finish runs
//   bun run check:golden
// and sop-gate.yml runs the base copy of this script with --labels-env (Decision 7).
// Labels are parsed as JSON data and never reach a shell.

import { currentBaseRef } from "./base-branch";

export const GOLDEN_ROOT = "apps/api/internal";
export const GOLDEN_FOLDER = "testdata/golden";
/**
 * True for a path inside a `testdata/golden/` folder under `apps/api/internal/`, or for a
 * `*_golden_test.go` runner there. The runner lives in the owning package, not in `testdata`:
 * Go ignores a `testdata` folder.
 */
export function isGoldenPath(path: string): boolean {
    if (!path.startsWith(`${GOLDEN_ROOT}/`)) return false;
    return path.includes(`/${GOLDEN_FOLDER}/`) || path.endsWith("_golden_test.go");
}
export const APPROVAL_LABEL = "golden-fixture-approved";
/** A golden set above this size fails before parsing, so a PR cannot exhaust the CI runner. */
export const MAX_SET_BYTES = 1_000_000;

/** Golden JSON sets of one revision: path → parsed set, or `null` when the path is missing. */
export type GoldenSnapshot = Record<string, { cases: unknown[] } | null>;

type Case = Record<string, unknown>;

const isText = (value: unknown): value is string => typeof value === "string" && value.trim().length > 0;

const isCase = (value: unknown): value is Case =>
    typeof value === "object" && value !== null && !Array.isArray(value);

/** JSON text with sorted object keys, so a key order change is not a change. */
const canonical = (value: unknown): string =>
    JSON.stringify(value, (_key, item: unknown) =>
        isCase(item)
            ? Object.fromEntries(Object.keys(item).sort().map((key) => [key, item[key]]))
            : item,
    );

const casesById = (set: { cases: unknown[] } | null | undefined): Map<string, Case> => {
    const map = new Map<string, Case>();
    for (const item of set?.cases ?? []) {
        if (isCase(item) && typeof item.id === "string") map.set(item.id, item);
    }
    return map;
};

/**
 * BR13, BR15, BR15a, BR15b. `labels` is `null` outside CI. `changedPaths` lists every changed
 * path under a golden folder (runners and metadata included), so any change needs the label.
 */
export function checkGoldenChanges(
    base: GoldenSnapshot,
    head: GoldenSnapshot,
    labels: string[] | null,
    changedPaths: string[] = [],
): string[] {
    const errors: string[] = [];
    let changed = changedPaths.length > 0;
    const paths = [...new Set([...Object.keys(base), ...Object.keys(head)])].sort();
    for (const path of paths) {
        if (canonical(base[path] ?? null) !== canonical(head[path] ?? null)) changed = true;
        const before = casesById(base[path]);
        const after = casesById(head[path]);
        for (const id of before.keys()) {
            if (!after.has(id)) errors.push(`${path}: case ${id} was removed; retire it instead (BR15b)`);
        }
        for (const [id, item] of after) {
            const old = before.get(id);
            if (old && canonical(old) === canonical(item)) continue;
            if (!isText(item.change_reason)) {
                errors.push(`${path}: case ${id} needs a non-empty change_reason (BR15a)`);
            }
            if (!isText(item.approved_on)) {
                errors.push(`${path}: case ${id} needs an approved_on date (BR15a)`);
            }
            if (!old) continue;
            if (item.change_reason === old.change_reason) {
                errors.push(`${path}: case ${id} changed but keeps the change_reason of the base (BR13)`);
            }
            if (item.approved_on === old.approved_on) {
                errors.push(`${path}: case ${id} changed but keeps the approved_on of the base (BR13)`);
            }
        }
    }
    if (changed && labels !== null && !labels.includes(APPROVAL_LABEL)) {
        errors.push(`golden fixture files (${GOLDEN_FOLDER}/ folders and *_golden_test.go runners under ${GOLDEN_ROOT}/) changed: the PR needs the label ${APPROVAL_LABEL} (BR15)`);
    }
    return errors;
}

/** Reads a JSON array of label names. The value is data only. */
export function parseLabels(raw: string): string[] {
    const value: unknown = JSON.parse(raw);
    if (!Array.isArray(value) || !value.every((item) => typeof item === "string")) {
        throw new Error("labels must be a JSON array of strings");
    }
    return value;
}

function git(args: string[], cwd: string): string {
    const run = Bun.spawnSync(["git", ...args], { cwd, stdout: "pipe", stderr: "pipe" });
    if (run.exitCode !== 0) throw new Error(`git ${args.join(" ")} failed: ${run.stderr.toString().trim()}`);
    return run.stdout.toString();
}

function readSnapshot(rev: string, cwd: string): GoldenSnapshot {
    const snapshot: GoldenSnapshot = {};
    const paths = git(["ls-tree", "-r", "--name-only", "-z", rev, "--", `${GOLDEN_ROOT}/`], cwd)
        .split("\0")
        .filter((path) => isGoldenPath(path) && path.endsWith(".json"));
    for (const path of paths) {
        const size = Number(git(["cat-file", "-s", `${rev}:${path}`], cwd).trim());
        if (!(size <= MAX_SET_BYTES)) {
            throw new Error(`${path} at ${rev.slice(0, 9)} has ${size} bytes, above the size limit of ${MAX_SET_BYTES}`);
        }
        const parsed: unknown = JSON.parse(git(["show", `${rev}:${path}`], cwd));
        const cases = isCase(parsed) && Array.isArray(parsed.cases) ? parsed.cases : [];
        snapshot[path] = { cases };
    }
    return snapshot;
}

export function collectGoldenSets(
    base: string,
    head: string,
    cwd: string = process.cwd(),
): { base: GoldenSnapshot; head: GoldenSnapshot; changedPaths: string[] } {
    const changedPaths = git(["diff", "--name-only", "-z", "--no-renames", base, head, "--", `${GOLDEN_ROOT}/`], cwd)
        .split("\0")
        .filter(isGoldenPath);
    return { base: readSnapshot(base, cwd), head: readSnapshot(head, cwd), changedPaths };
}

function option(name: string): string | undefined {
    const index = process.argv.indexOf(name);
    return index === -1 ? undefined : process.argv[index + 1];
}

if (import.meta.main) {
    try {
        const head = option("--head") ?? "HEAD";
        const base = option("--base") ?? git(["merge-base", currentBaseRef(process.cwd()), head], process.cwd()).trim();
        const labelsEnv = option("--labels-env");
        const labels = labelsEnv === undefined ? null : parseLabels(process.env[labelsEnv] ?? "[]");
        const sets = collectGoldenSets(base, head);
        const errors = checkGoldenChanges(sets.base, sets.head, labels, sets.changedPaths);
        for (const error of errors) console.error(`✗ ${error}`);
        if (errors.length > 0) {
            console.error("golden: a golden fixture change needs a reason and a new approval (rule T13, ADR 0019).");
            process.exit(1);
        }
        console.log(`golden: ok (${base.slice(0, 9)}..${head})`);
    } catch (error) {
        console.error(`golden: ${error instanceof Error ? error.message : String(error)}`);
        console.error("Pass --base <sha> when the PR base (origin/staging or origin/main, flow §2.0.1) is not available.");
        process.exit(1);
    }
}
