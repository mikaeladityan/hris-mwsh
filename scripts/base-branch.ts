#!/usr/bin/env bun
// The PR base of a branch (docs/ai-development-flow.md §2.0.1). `hotfix/*` and the `staging`
// release PR target `main`; every other branch targets `staging`. Scripts use the printed ref
// as the default diff base: `git merge-base "$(bun scripts/base-branch.ts)" HEAD`.
// `--require` prints the full remote-tracking ref of the PR base (`refs/remotes/origin/<b>`), with no
// fallback; it exits 1 when that ref does not exist. `--fetch` first fetches `main` and the PR base
// with an explicit refspec, so a fetch config that tracks only `main` still updates the ref. A failed
// fetch exits 1. `--fetch` needs `--require`; alone it exits 1. Use both in a diff base:
// `base=$(bun scripts/base-branch.ts --fetch --require) && …`. The ref check is exact (`git show-ref
// --verify`), so a local branch named `refs/remotes/origin/<b>` never stands in for the remote ref.
// The team policy (docs/team.md) is read at `policyRef`: the PR base of the job branch, so a
// session and the CI `positions` job read the same revision. The released state stays at `origin/main`.

import { spawnSync } from "node:child_process";

export const RELEASE_BRANCH = "main";
export const INTEGRATION_BRANCH = "staging";

/** The branch a PR from `branch` targets. */
export function prBase(branch: string): typeof RELEASE_BRANCH | typeof INTEGRATION_BRANCH {
    if (branch === RELEASE_BRANCH || branch === INTEGRATION_BRANCH || branch.startsWith("hotfix/")) {
        return RELEASE_BRANCH;
    }
    return INTEGRATION_BRANCH;
}

/** The remote ref of the PR base; `origin/main` when `origin/staging` does not exist. */
export function baseRef(branch: string, hasRef: (ref: string) => boolean): string {
    const ref = `origin/${prBase(branch)}`;
    return hasRef(ref) ? ref : `origin/${RELEASE_BRANCH}`;
}

/** The full remote-tracking ref of `name`. A short `origin/<name>` can resolve to a tag or a local branch first. */
export const remoteRef = (name: string): string => `refs/remotes/origin/${name}`;

/** The refspec that updates `remoteRef(name)` even when the fetch config tracks only `main`. */
export const fetchRefspec = (name: string): string => `+refs/heads/${name}:${remoteRef(name)}`;

/** The full remote-tracking ref of the PR base, with no fallback. Throws when that ref does not resolve to a commit. */
export function requiredBaseRef(branch: string, hasRef: (ref: string) => boolean): string {
    const ref = remoteRef(prBase(branch));
    if (!hasRef(ref)) {
        throw new Error(`${ref} is missing or does not resolve to a commit. Run bun scripts/base-branch.ts --fetch --require.`);
    }
    return ref;
}

/**
 * The remote ref of the team policy for a session on `branch`: `origin/main` for `hotfix/*`,
 * else `origin/staging`, also on `staging`, `main`, and a detached HEAD (sessions branch from
 * `staging`, flow §2.0.1). Falls back to `origin/main` when `origin/staging` does not exist.
 */
export function policyRef(branch: string, hasRef: (ref: string) => boolean): string {
    const jobBranch = branch === RELEASE_BRANCH || branch === INTEGRATION_BRANCH ? "" : branch;
    return baseRef(jobBranch, hasRef);
}

function git(args: string[], cwd: string): { ok: boolean; out: string } {
    const result = spawnSync("git", args, { cwd, encoding: "utf8" });
    return { ok: result.status === 0, out: result.stdout.trim() };
}

/** The SHA of the exact ref `ref` (for example `refs/remotes/origin/staging`), or undefined. No DWIM prefixes. */
export function exactRefSha(ref: string, cwd: string): string | undefined {
    const result = git(["show-ref", "--verify", "--hash", ref], cwd);
    if (!result.ok || !result.out) return undefined;
    // The ref must point to a commit: git merge-base refuses a tree or a blob.
    return git(["rev-parse", "--verify", "-q", `${result.out}^{commit}`], cwd).ok ? result.out : undefined;
}

/** The base ref of `branch` (default: the checked-out branch). A detached HEAD targets `staging`. */
export function currentBaseRef(cwd: string, branch?: string): string {
    const head = git(["symbolic-ref", "--short", "-q", "HEAD"], cwd);
    const name = branch ?? (head.ok ? head.out : "");
    return baseRef(name, (ref) => git(["rev-parse", "--verify", "-q", `${ref}^{commit}`], cwd).ok);
}

/** The team policy ref of `branch` (default: the checked-out branch). A detached HEAD reads `origin/staging`. */
export function currentPolicyRef(cwd: string, branch?: string): string {
    const head = git(["symbolic-ref", "--short", "-q", "HEAD"], cwd);
    const name = branch ?? (head.ok ? head.out : "");
    return policyRef(name, (ref) => git(["rev-parse", "--verify", "-q", `${ref}^{commit}`], cwd).ok);
}

/** The merge base of the current base ref and `head`, or undefined when git cannot find it. */
export function defaultDiffBase(head: string, cwd: string): string | undefined {
    const ref = currentBaseRef(cwd);
    const base = git(["merge-base", ref, head], cwd);
    return base.ok && base.out ? base.out : undefined;
}

if (import.meta.main) {
    const index = process.argv.indexOf("--branch");
    const branch = index === -1 ? undefined : process.argv[index + 1];
    if (index !== -1 && !branch) {
        console.error("--branch needs a value");
        process.exit(1);
    }
    if (process.argv.includes("--fetch") && !process.argv.includes("--require")) {
        console.error("--fetch needs --require: bun scripts/base-branch.ts --fetch --require");
        process.exit(1);
    }
    if (process.argv.includes("--require")) {
        // Strict mode: no fallback to origin/main; a missing PR base ref stops the caller.
        const head = git(["symbolic-ref", "--short", "-q", "HEAD"], process.cwd());
        const name = branch ?? (head.ok ? head.out : "");
        if (process.argv.includes("--fetch")) {
            // A failed fetch stops the caller: a stale local ref is never a diff base.
            for (const target of new Set([RELEASE_BRANCH, prBase(name)])) {
                const fetched = spawnSync("git", ["fetch", "-q", "origin", fetchRefspec(target)], { cwd: process.cwd(), stdio: ["ignore", "ignore", "inherit"] });
                if (fetched.status !== 0) {
                    console.error(`could not fetch origin/${target}`);
                    process.exit(1);
                }
            }
        }
        try {
            console.log(requiredBaseRef(name, (ref) => exactRefSha(ref, process.cwd()) !== undefined));
        } catch (error) {
            console.error(error instanceof Error ? error.message : String(error));
            process.exit(1);
        }
    } else {
        console.log(currentBaseRef(process.cwd(), branch));
    }
}
