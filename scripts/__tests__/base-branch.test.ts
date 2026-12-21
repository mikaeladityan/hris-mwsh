import { describe, expect, test } from "bun:test";

import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { baseRef, fetchRefspec, policyRef, prBase, remoteRef, requiredBaseRef } from "../base-branch";

const SCRIPT = `${import.meta.dir}/../base-branch.ts`;
const GIT_ENV = { ...process.env, GIT_AUTHOR_NAME: "t", GIT_AUTHOR_EMAIL: "t@t", GIT_COMMITTER_NAME: "t", GIT_COMMITTER_EMAIL: "t@t" };

function git(cwd: string, ...args: string[]): string {
    const result = Bun.spawnSync(["git", ...args], { cwd, env: GIT_ENV, stdout: "pipe", stderr: "pipe" });
    if (result.exitCode !== 0) throw new Error(`git ${args.join(" ")}: ${result.stderr.toString()}`);
    return result.stdout.toString().trim();
}

function cli(cwd: string, ...args: string[]) {
    const result = Bun.spawnSync(["bun", SCRIPT, ...args], { cwd, env: GIT_ENV, stdout: "pipe", stderr: "pipe" });
    return { code: result.exitCode, out: result.stdout.toString().trim(), err: result.stderr.toString() };
}

/** A remote with main and staging, and a clone whose fetch config tracks only main. */
function singleBranchClone(dir: string): { remote: string; clone: string } {
    const remote = join(dir, "remote");
    const clone = join(dir, "clone");
    git(dir, "init", "-q", "-b", "main", remote);
    git(remote, "commit", "-q", "--allow-empty", "-m", "main");
    git(remote, "branch", "staging");
    git(dir, "clone", "-q", "--single-branch", "--branch", "main", remote, clone);
    git(clone, "checkout", "-q", "-b", "chore/x");
    git(remote, "checkout", "-q", "staging");
    git(remote, "commit", "-q", "--allow-empty", "-m", "staging");
    return { remote, clone };
}

describe("prBase (flow §2.0.1)", () => {
    test("hotfix branches and the staging release PR target main", () => {
        expect(prBase("hotfix/auth-token-null")).toBe("main");
        expect(prBase("staging")).toBe("main");
        expect(prBase("main")).toBe("main");
    });

    test("every other job branch targets staging", () => {
        for (const branch of ["feature/item-issuance", "bugfix/x", "refactor/a", "chore/b", "docs/c", "detached"]) {
            expect(prBase(branch)).toBe("staging");
        }
    });
});

describe("baseRef", () => {
    test("returns the remote ref of the PR base", () => {
        expect(baseRef("feature/x", () => true)).toBe("origin/staging");
        expect(baseRef("hotfix/x", () => true)).toBe("origin/main");
    });

    test("falls back to origin/main when origin/staging does not exist", () => {
        expect(baseRef("feature/x", (ref) => ref !== "origin/staging")).toBe("origin/main");
    });
});

describe("requiredBaseRef (--require, no fallback)", () => {
    test("returns the full remote-tracking ref of the PR base when it exists", () => {
        expect(requiredBaseRef("feature/x", () => true)).toBe("refs/remotes/origin/staging");
        expect(requiredBaseRef("hotfix/x", () => true)).toBe("refs/remotes/origin/main");
    });

    test("checks the full ref, so a local branch named origin/staging never passes", () => {
        const seen: string[] = [];
        requiredBaseRef("feature/x", (ref) => (seen.push(ref), true));
        expect(seen).toEqual(["refs/remotes/origin/staging"]);
    });

    test("throws when origin/staging is missing for a staging-based branch", () => {
        expect(() => requiredBaseRef("feature/x", (ref) => ref !== "refs/remotes/origin/staging")).toThrow(/refs\/remotes\/origin\/staging/);
    });

    test("the CLI with --require exits 1 and prints nothing on stdout when the ref is missing", () => {
        const result = Bun.spawnSync(["bun", `${import.meta.dir}/../base-branch.ts`, "--require", "--branch", "feature/x"], {
            cwd: "/tmp",
            stdout: "pipe",
            stderr: "pipe",
        });
        expect(result.exitCode).toBe(1);
        expect(result.stdout.toString()).toBe("");
        expect(result.stderr.toString()).toMatch(/--fetch --require/);
    });
});

describe("fetch mode (--fetch --require)", () => {
    test("remoteRef and fetchRefspec name the remote-tracking ref explicitly", () => {
        expect(remoteRef("staging")).toBe("refs/remotes/origin/staging");
        expect(fetchRefspec("staging")).toBe("+refs/heads/staging:refs/remotes/origin/staging");
    });

    test("--require refuses a local branch named origin/staging", () => {
        const dir = mkdtempSync(join(tmpdir(), "bb-local-"));
        try {
            git(dir, "init", "-q", "-b", "chore/x");
            git(dir, "commit", "-q", "--allow-empty", "-m", "c");
            git(dir, "branch", "origin/staging");
            const result = cli(dir, "--require");
            expect(result.code).toBe(1);
            expect(result.out).toBe("");
        } finally {
            rmSync(dir, { recursive: true, force: true });
        }
    });

    test("--require refuses a local branch named refs/remotes/origin/staging", () => {
        const dir = mkdtempSync(join(tmpdir(), "bb-dwim-"));
        try {
            git(dir, "init", "-q", "-b", "chore/x");
            git(dir, "commit", "-q", "--allow-empty", "-m", "c");
            git(dir, "branch", "refs/remotes/origin/staging");
            const result = cli(dir, "--require");
            expect(result.code).toBe(1);
            expect(result.out).toBe("");
        } finally {
            rmSync(dir, { recursive: true, force: true });
        }
    });

    test("--require refuses a remote ref that points to a tree, not a commit", () => {
        const dir = mkdtempSync(join(tmpdir(), "bb-tree-"));
        try {
            git(dir, "init", "-q", "-b", "chore/x");
            git(dir, "commit", "-q", "--allow-empty", "-m", "c");
            const tree = git(dir, "rev-parse", "HEAD^{tree}");
            git(dir, "update-ref", "refs/remotes/origin/staging", tree);
            const result = cli(dir, "--require");
            expect(result.code).toBe(1);
            expect(result.out).toBe("");
            expect(result.err).toContain("does not resolve to a commit");
        } finally {
            rmSync(dir, { recursive: true, force: true });
        }
    });

    test("--fetch without --require exits 1 with a usage message", () => {
        const dir = mkdtempSync(join(tmpdir(), "bb-usage-"));
        try {
            git(dir, "init", "-q", "-b", "chore/x");
            git(dir, "commit", "-q", "--allow-empty", "-m", "c");
            const result = cli(dir, "--fetch");
            expect(result.code).toBe(1);
            expect(result.out).toBe("");
            expect(result.err).toContain("--fetch needs --require");
        } finally {
            rmSync(dir, { recursive: true, force: true });
        }
    });

    test("--fetch exits 1 when only staging is gone from the remote, with a stale origin/staging", () => {
        const dir = mkdtempSync(join(tmpdir(), "bb-gone-"));
        try {
            const { remote, clone } = singleBranchClone(dir);
            git(clone, "fetch", "-q", "origin", fetchRefspec("staging"));
            git(remote, "checkout", "-q", "main");
            git(remote, "branch", "-D", "staging");
            const result = cli(clone, "--fetch", "--require");
            expect(result.code).toBe(1);
            expect(result.out).toBe("");
            expect(result.err).toContain("could not fetch origin/staging");
        } finally {
            rmSync(dir, { recursive: true, force: true });
        }
    });

    test("--fetch updates origin/staging when the fetch config tracks only main", () => {
        const dir = mkdtempSync(join(tmpdir(), "bb-fetch-"));
        try {
            const { remote, clone } = singleBranchClone(dir);
            const result = cli(clone, "--fetch", "--require");
            expect(result.code).toBe(0);
            expect(result.out).toBe("refs/remotes/origin/staging");
            expect(git(clone, "rev-parse", "refs/remotes/origin/staging")).toBe(git(remote, "rev-parse", "staging"));
        } finally {
            rmSync(dir, { recursive: true, force: true });
        }
    });

    test("--fetch exits 1 with no stdout when the fetch fails, even with a stale ref", () => {
        const dir = mkdtempSync(join(tmpdir(), "bb-fail-"));
        try {
            const { remote, clone } = singleBranchClone(dir);
            git(clone, "fetch", "-q", "origin", fetchRefspec("staging"));
            rmSync(remote, { recursive: true, force: true });
            const result = cli(clone, "--fetch", "--require");
            expect(result.code).toBe(1);
            expect(result.out).toBe("");
            expect(result.err).toMatch(/could not fetch origin\/(main|staging)/);
        } finally {
            rmSync(dir, { recursive: true, force: true });
        }
    });
});

describe("policyRef (team policy ref of a session)", () => {
    test("a hotfix branch reads the policy at origin/main", () => {
        expect(policyRef("hotfix/auth-token-null", () => true)).toBe("origin/main");
    });

    test("every other job branch reads the policy at origin/staging", () => {
        for (const branch of ["feature/x", "bugfix/x", "refactor/a", "chore/b", "docs/c"]) {
            expect(policyRef(branch, () => true)).toBe("origin/staging");
        }
    });

    test("the staging, the main, and a detached HEAD read the policy at origin/staging", () => {
        for (const branch of ["staging", "main", ""]) {
            expect(policyRef(branch, () => true)).toBe("origin/staging");
        }
    });

    test("falls back to origin/main when origin/staging does not exist", () => {
        const noStaging = (ref: string) => ref !== "origin/staging";
        expect(policyRef("feature/x", noStaging)).toBe("origin/main");
        expect(policyRef("staging", noStaging)).toBe("origin/main");
    });
});
