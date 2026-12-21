#!/usr/bin/env bun
// Checks branch names against the job-type prefixes, and the PR base of a branch
// (docs/ai-development-flow.md §2.0 and §2.0.1). The repo installs no Git hooks (§8.2):
// branch-finish runs `--branch <name> --base <pr-base>` before a push, and CI runs the same
// check on every PR. validatePush also reads `git push --porcelain`-style rows on stdin.

import { INTEGRATION_BRANCH, RELEASE_BRANCH, prBase } from "./base-branch";

/** Branch prefixes per job type (docs/ai-development-flow.md §2.0). */
export const JOB_PREFIXES = ["feature", "bugfix", "hotfix", "refactor", "chore", "docs"] as const;
/** Long-lived branches: they change only through a pull request (flow §2.0.1). */
export const PROTECTED_BRANCHES = [RELEASE_BRANCH, INTEGRATION_BRANCH] as const;
const BRANCH = new RegExp(`^refs/heads/(?:${JOB_PREFIXES.join("|")})/[a-z0-9]+(?:-[a-z0-9]+)*$`);
const ZERO_OID = /^0+$/;

const isProtected = (name: string): boolean => (PROTECTED_BRANCHES as readonly string[]).includes(name);

export function validateBranch(name: string): string[] {
    if (isProtected(name)) return [`Direct push to ${name} is prohibited; use a PR.`];
    if (BRANCH.test(`refs/heads/${name}`)) return [];
    const prefixes = JOB_PREFIXES.map((p) => `${p}/`).join(", ");
    return [`${name}: use <prefix>/<kebab-name>, prefix one of ${prefixes}.`];
}

/**
 * Checks the base of a PR from `head` (flow §2.0.1). `main` accepts only the `staging` release
 * PR and `hotfix/*`. `staging` accepts every other branch and the `main` back-merge. A protected
 * head targets only the other protected branch. A PR from a job branch into another job branch
 * (a track PR) is not checked.
 */
export function validatePrBase(head: string, base: string): string[] {
    if (head === RELEASE_BRANCH && base === INTEGRATION_BRANCH) return [];
    if (head === INTEGRATION_BRANCH && base === RELEASE_BRANCH) return [];
    if (isProtected(head)) {
        return [`${head} → ${base}: ${INTEGRATION_BRANCH} targets only ${RELEASE_BRANCH} (release), and ${RELEASE_BRANCH} targets only ${INTEGRATION_BRANCH} (back-merge).`];
    }
    if (!isProtected(base)) return [];
    const expected = prBase(head);
    if (expected === base) return [];
    return [`${head} → ${base}: this branch targets ${expected}. Only ${INTEGRATION_BRANCH} (release) and hotfix/* target ${RELEASE_BRANCH}; every other branch targets ${INTEGRATION_BRANCH}.`];
}

export function validatePush(input: string): string[] {
    const errors: string[] = [];
    const protectedRefs = new Set(PROTECTED_BRANCHES.map((name) => `refs/heads/${name}`));
    for (const [index, row] of input.split(/\r?\n/).entries()) {
        if (!row.trim()) continue;
        const fields = row.trim().split(/\s+/);
        const [localRef, localOid, remoteRef, remoteOid] = fields;
        if (fields.length !== 4 || !localRef || !remoteRef || !localOid || !remoteOid ||
            !/^(?:[a-f0-9]{40}|[a-f0-9]{64})$/i.test(localOid) ||
            !/^(?:[a-f0-9]{40}|[a-f0-9]{64})$/i.test(remoteOid) ||
            !remoteRef.startsWith("refs/")) {
            errors.push(`Malformed push update at line ${index + 1}`);
            continue;
        }
        if (protectedRefs.has(remoteRef)) {
            errors.push(`Direct push to ${remoteRef} is prohibited; use a PR.`);
            continue;
        }
        // A deletion (local oid all zeros) and a tag need no job-type prefix.
        if (ZERO_OID.test(localOid) || !remoteRef.startsWith("refs/heads/")) continue;
        if (!BRANCH.test(remoteRef)) {
            const prefixes = JOB_PREFIXES.map((p) => `${p}/`).join(", ");
            errors.push(`${remoteRef}: use <prefix>/<kebab-name>, prefix one of ${prefixes}.`);
        }
    }
    return errors;
}

function option(name: string): string | undefined {
    const i = process.argv.indexOf(name);
    if (i === -1) return undefined;
    const value = process.argv[i + 1];
    if (!value) throw new Error(`${name} needs a value`);
    return value;
}

if (import.meta.main) {
    try {
        const name = option("--branch");
        const base = option("--base");
        if (base && !name) throw new Error("--base needs --branch");
        // A protected head skips the name check. validatePrBase then allows only the release PR
        // (`staging` → `main`) and the back-merge (`main` → `staging`).
        const nameErrors = name && !(base && isProtected(name)) ? validateBranch(name) : [];
        const errors = name
            ? [...nameErrors, ...(base ? validatePrBase(name, base) : [])]
            : validatePush(await Bun.stdin.text());
        for (const error of errors) console.error(error);
        process.exitCode = errors.length ? 1 : 0;
    } catch {
        console.error("Cannot read the branch name, the PR base, or the push updates; refusing.");
        process.exitCode = 1;
    }
}
