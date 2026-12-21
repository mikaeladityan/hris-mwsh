#!/usr/bin/env bun
// Fail a branch that changes a path outside the planning paths while its plan is not approved.
// Flow §5 → Plan gate. The repo installs no Git hooks (docs/ai-development-flow.md §8.2):
// branch-finish runs
//   bun run check:plan-gate
// Design: docs/architecture/0018-agent-plan-gate-check.md.

import { currentBaseRef } from "./base-branch";

/** One non-merge commit of the first-parent line, oldest first. */
export interface GateCommit {
    sha: string;
    subject: string;
    /** Paths the commit changes (added, modified, or deleted). */
    files: string[];
    /** Plan files the commit changes: path → approved after the commit, `null` when deleted. */
    plans: Record<string, boolean | null>;
}

const PLAN_FILE = /^docs\/plans\/[^/]+\.md$/;

/** Planning paths of flow §5 → Plan gate. */
const PLANNING_PATHS = [
    PLAN_FILE,
    /^docs\/modules\//,
    /^docs\/architecture\//,
    /^docs\/reviews\//,
    /^docs\/lessons\//,
    /^docs\/prd\/README\.md$/,
    /^\.design-board\//,
];

export function isPlanFile(path: string): boolean {
    return PLAN_FILE.test(path);
}

export function isPlanningPath(path: string): boolean {
    return PLANNING_PATHS.some((pattern) => pattern.test(path));
}

/**
 * ADR 0018 D3. A plan with a `- Plan approved:` line (plan mini) is approved when the value is
 * not `PENDING`. A plan without that line (Standard, Full) is approved when `- Execution mode:`
 * is `1` or `2`.
 */
export function isPlanApproved(content: string): boolean {
    const approved = content.match(/^- Plan approved:[ \t]*(.*)$/m);
    if (approved) {
        const value = (approved[1] ?? "").replace(/[`<]/g, "").trim();
        return value.length > 0 && !value.startsWith("PENDING");
    }
    return /^- Execution mode:[ \t]*`?(1|2)(?=[\s`]|$)/m.test(content);
}

/**
 * ADR 0018 D3 (L328). A docs/plans file is a plan when it has a `- Plan approved:` line, a
 * `- Execution mode:` line, a `## Execution Context` heading, or a `## Discovery` heading.
 * A draft with none of the four (an impact map, a task-order draft) is not a plan.
 */
export function isPlanDocument(content: string): boolean {
    return /^(?:- (?:Plan approved|Execution mode):|## (?:Execution Context|Discovery)[ \t]*$)/m.test(content);
}

/**
 * ADR 0018 D5. Walk the commits oldest first with a map of plan file → approved. Before a commit
 * applies its own plan changes, a path outside the planning paths fails when the plan is not
 * approved: the map is empty or holds an unapproved file.
 */
export function checkPlanGate(commits: GateCommit[]): string[] {
    const errors: string[] = [];
    const plans = new Map<string, boolean>();
    for (const commit of commits) {
        const approved = plans.size > 0 && [...plans.values()].every(Boolean);
        const work = commit.files.find((file) => !isPlanningPath(file));
        if (work !== undefined && !approved) {
            errors.push(`${commit.sha.slice(0, 7)} ${commit.subject}: ${work} changed before the plan is approved`);
        }
        for (const [path, state] of Object.entries(commit.plans)) {
            if (state === null) plans.delete(path);
            else plans.set(path, state);
        }
    }
    return errors;
}

function git(args: string[], cwd: string): string {
    const run = Bun.spawnSync(["git", ...args], { cwd, stdout: "pipe", stderr: "pipe" });
    if (run.exitCode !== 0) throw new Error(`git ${args.join(" ")} failed: ${run.stderr.toString().trim()}`);
    return run.stdout.toString();
}

/** Non-merge commits of the first-parent line of `<base>..<head>`, oldest first. */
export function collectCommits(base: string, head: string, cwd: string = process.cwd()): GateCommit[] {
    // The shas come from `git rev-list`, so a subject never has to be split off a shared stream.
    // The files come from `git diff-tree -z`: NUL-delimited output never quotes a name, so a tab
    // or a non-ASCII character reads as written.
    const shas = git(["rev-list", "--first-parent", "--no-merges", "--reverse", `${base}..${head}`], cwd)
        .split("\n")
        .filter((line) => line !== "");
    const commits: GateCommit[] = [];
    for (const sha of shas) {
        const subject = git(["log", "-1", "--format=%s", sha], cwd).replace(/\n$/, "");
        const tree = git(["diff-tree", "--root", "--no-commit-id", "--name-status", "-r", "-z", "--no-renames", sha], cwd);
        // `<status>\0<path>\0` repeated.
        const parts = tree.split("\0");
        const files: string[] = [];
        const plans: Record<string, boolean | null> = {};
        for (let i = 0; i + 1 < parts.length; i += 2) {
            const status = parts[i] ?? "";
            const path = parts[i + 1] ?? "";
            files.push(path);
            if (!isPlanFile(path)) continue;
            if (status === "D") {
                plans[path] = null;
                continue;
            }
            const content = git(["show", `${sha}:${path}`], cwd);
            plans[path] = isPlanDocument(content) ? isPlanApproved(content) : null;
        }
        commits.push({ sha, subject, files, plans });
    }
    return commits;
}

function option(name: string): string | undefined {
    const index = process.argv.indexOf(name);
    return index === -1 ? undefined : process.argv[index + 1];
}

if (import.meta.main) {
    try {
        const head = option("--head") ?? "HEAD";
        const base = option("--base") ?? git(["merge-base", currentBaseRef(process.cwd()), head], process.cwd()).trim();
        const errors = checkPlanGate(collectCommits(base, head));
        for (const error of errors) console.error(`✗ ${error}`);
        if (errors.length > 0) {
            console.error("plan-gate: a plan must be approved before a commit changes a path outside the planning paths (flow §5).");
            console.error("This check proves the order of the commits, not the consent of the user.");
            process.exit(1);
        }
        console.log(`plan-gate: ok (${base.slice(0, 9)}..${head})`);
    } catch (error) {
        console.error(`plan-gate: ${error instanceof Error ? error.message : String(error)}`);
        console.error("Pass --base <sha> when the PR base (origin/staging or origin/main, flow §2.0.1) is not available.");
        process.exit(1);
    }
}
