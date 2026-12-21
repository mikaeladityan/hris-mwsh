import { expect, test } from "bun:test";

import { fetchArgs, securityBaseRef } from "./backend-verify";

// fetchOk stands in for `git fetch origin <branch>`; the set holds the branches that fail.
const fetchFails = (...failing: string[]) => (branch: string) => !failing.includes(branch);

test("a staging-based branch scans from origin/staging", () => {
    expect(securityBaseRef("feature/x", fetchFails())).toEqual({ ref: "refs/remotes/origin/staging" });
});

test("a staging-based branch stops when the staging fetch fails (flow §2.0.1)", () => {
    const result = securityBaseRef("feature/x", fetchFails("staging"));
    expect(result).toEqual({ error: "could not fetch origin/staging" });
});

test("a hotfix branch scans from origin/main and needs no staging fetch", () => {
    expect(securityBaseRef("hotfix/x", fetchFails("staging"))).toEqual({ ref: "refs/remotes/origin/main" });
});

test("every branch stops when the main fetch fails", () => {
    expect(securityBaseRef("feature/x", fetchFails("main"))).toEqual({ error: "could not fetch origin/main" });
});

test("the fetch refspec updates origin/<branch> when the fetch config tracks only main", () => {
    const { mkdtempSync, rmSync } = require("node:fs") as typeof import("node:fs");
    const { tmpdir } = require("node:os") as typeof import("node:os");
    const { join } = require("node:path") as typeof import("node:path");
    const dir = mkdtempSync(join(tmpdir(), "bv-refspec-"));
    try {
        const env = { ...process.env, GIT_AUTHOR_NAME: "t", GIT_AUTHOR_EMAIL: "t@t", GIT_COMMITTER_NAME: "t", GIT_COMMITTER_EMAIL: "t@t" };
        const git = (cwd: string, ...args: string[]) => {
            const r = Bun.spawnSync(["git", ...args], { cwd, env, stdout: "pipe", stderr: "pipe" });
            if (r.exitCode !== 0) throw new Error(`git ${args.join(" ")}: ${r.stderr.toString()}`);
            return r.stdout.toString().trim();
        };
        const remote = join(dir, "remote");
        const clone = join(dir, "clone");
        git(dir, "init", "-q", "-b", "main", remote);
        git(remote, "commit", "-q", "--allow-empty", "-m", "main");
        git(remote, "branch", "staging");
        git(dir, "clone", "-q", "--single-branch", "--branch", "main", remote, clone);
        git(remote, "checkout", "-q", "staging");
        git(remote, "commit", "-q", "--allow-empty", "-m", "staging");
        const stagingSha = git(remote, "rev-parse", "HEAD");
        git(clone, ...fetchArgs("staging"));
        expect(git(clone, "rev-parse", "refs/remotes/origin/staging")).toBe(stagingSha);
    } finally {
        rmSync(dir, { recursive: true, force: true });
    }
});
