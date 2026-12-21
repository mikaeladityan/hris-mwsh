import { afterAll, beforeAll, expect, test } from "bun:test";
import { mkdtempSync, mkdirSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";

import {
    checkPlanGate,
    collectCommits,
    isPlanApproved,
    isPlanDocument,
    isPlanningPath,
    type GateCommit,
} from "../check-plan-gate";

const PLAN = "docs/plans/2026-11-26-topic.md";

function commit(sha: string, files: string[], plans: Record<string, boolean | null> = {}): GateCommit {
    return { sha, subject: `subject of ${sha}`, files, plans };
}

// AC1: a code commit while the plan is `PENDING` fails and names the commit.
test("a code commit while the plan is not approved fails", () => {
    const errors = checkPlanGate([
        commit("aaaaaaa1", [PLAN], { [PLAN]: false }),
        commit("bbbbbbb2", ["apps/api/src/a.ts"]),
    ]);
    expect(errors).toHaveLength(1);
    expect(errors[0]).toContain("bbbbbbb");
    expect(errors[0]).toContain("apps/api/src/a.ts");
});

// AC2: planning commits, then the approval commit, then work.
test("work after an approval commit passes", () => {
    const errors = checkPlanGate([
        commit("aaaaaaa1", [PLAN], { [PLAN]: false }),
        commit("bbbbbbb2", [PLAN, "docs/architecture/0018-x.md"], { [PLAN]: true }),
        commit("ccccccc3", ["apps/api/src/a.ts", "AGENTS.md"]),
    ]);
    expect(errors).toEqual([]);
});

// AC3: no plan file in the range.
test("a code commit with no plan file in the range fails", () => {
    expect(checkPlanGate([commit("aaaaaaa1", ["apps/web/src/a.tsx"])])).toHaveLength(1);
});

// AC4: the parent state decides, so approval and work in one commit fail.
test("a commit that approves a plan and also edits a work file fails", () => {
    const errors = checkPlanGate([
        commit("aaaaaaa1", [PLAN], { [PLAN]: false }),
        commit("bbbbbbb2", [PLAN, "AGENTS.md"], { [PLAN]: true }),
    ]);
    expect(errors).toHaveLength(1);
    expect(errors[0]).toContain("AGENTS.md");
});

// AC5 (pure part): planning paths only.
test("a lesson written before the approval passes", () => {
    expect(checkPlanGate([commit("aaaaaaa1", ["docs/lessons/L317-x.md", "docs/lessons/README.md"])])).toEqual([]);
});

test("a branch that changes only planning paths passes, also with no commit", () => {
    expect(checkPlanGate([])).toEqual([]);
    expect(
        checkPlanGate([
            commit("aaaaaaa1", [PLAN, "docs/modules/x/README.md", "docs/reviews/r.md", "docs/prd/README.md"], {
                [PLAN]: false,
            }),
        ]),
    ).toEqual([]);
});

// AC8: a revoked approval makes the next work commit fail.
test("work after an approval was reset to PENDING fails", () => {
    const errors = checkPlanGate([
        commit("aaaaaaa1", [PLAN], { [PLAN]: true }),
        commit("bbbbbbb2", [PLAN], { [PLAN]: false }),
        commit("ccccccc3", ["apps/api/src/a.ts"]),
    ]);
    expect(errors).toHaveLength(1);
    expect(errors[0]).toContain("ccccccc");
});

// AC10: every plan file of the range must be approved.
test("one unapproved plan file among two fails the work commit", () => {
    const other = "docs/plans/2026-11-26-other.md";
    const errors = checkPlanGate([
        commit("aaaaaaa1", [PLAN], { [PLAN]: true }),
        commit("bbbbbbb2", [other], { [other]: false }),
        commit("ccccccc3", ["scripts/x.ts"]),
    ]);
    expect(errors).toHaveLength(1);
});

test("a deleted plan file leaves the map", () => {
    const errors = checkPlanGate([
        commit("aaaaaaa1", [PLAN], { [PLAN]: true }),
        commit("bbbbbbb2", [PLAN], { [PLAN]: null }),
        commit("ccccccc3", ["scripts/x.ts"]),
    ]);
    expect(errors).toHaveLength(1);
});

test("only the first offending path of a commit is named", () => {
    const errors = checkPlanGate([commit("aaaaaaa1", ["apps/a.ts", "apps/b.ts"])]);
    expect(errors).toHaveLength(1);
    expect(errors[0]).toContain("apps/a.ts");
    expect(errors[0]).not.toContain("apps/b.ts");
});

test("planning paths follow flow section 5", () => {
    expect(isPlanningPath("docs/plans/a.md")).toBe(true);
    expect(isPlanningPath("docs/plans/a.ts")).toBe(false);
    expect(isPlanningPath("docs/modules/x/api.md")).toBe(true);
    expect(isPlanningPath("docs/architecture/0018-x.md")).toBe(true);
    expect(isPlanningPath("docs/reviews/r.md")).toBe(true);
    expect(isPlanningPath("docs/prd/README.md")).toBe(true);
    expect(isPlanningPath(".design-board/x.html")).toBe(true);
    expect(isPlanningPath("docs/lessons/L1.md")).toBe(true);
    expect(isPlanningPath("docs/ai-development-flow.md")).toBe(false);
    expect(isPlanningPath("AGENTS.md")).toBe(false);
});

// ADR 0018 D3.
test("plan approval follows the Plan approved line, else the Execution mode line", () => {
    expect(isPlanApproved("- Plan approved: user, 2026-11-26 (Plan stop)\n- Execution mode: 1\n")).toBe(true);
    expect(isPlanApproved("- Plan approved: PENDING\n- Execution mode: 1 (after the Plan stop)\n")).toBe(false);
    expect(isPlanApproved("- Plan approved: <PENDING | user, YYYY-MM-DD>\n")).toBe(false);
    expect(isPlanApproved("- Execution mode: `PENDING`\n")).toBe(false);
    expect(isPlanApproved("- Execution mode: `1`\n")).toBe(true);
    expect(isPlanApproved("- Execution mode: 2 (Step-by-step)\n")).toBe(true);
    expect(isPlanApproved("- Execution mode: 1.0\n")).toBe(false);
    expect(isPlanApproved("- Execution mode: 2/3\n")).toBe(false);
    expect(isPlanApproved("- Execution mode: 12\n")).toBe(false);
    expect(isPlanApproved("- Execution mode: 1\r\n")).toBe(true);
    expect(isPlanApproved("no approval lines at all\n")).toBe(false);
});

// AC5 and AC9: a real merge. Commits that arrive through the second parent are not checked.
const env = {
    ...process.env,
    GIT_AUTHOR_NAME: "t",
    GIT_AUTHOR_EMAIL: "t@example.invalid",
    GIT_COMMITTER_NAME: "t",
    GIT_COMMITTER_EMAIL: "t@example.invalid",
    GIT_CONFIG_GLOBAL: "/dev/null",
    GIT_CONFIG_SYSTEM: "/dev/null",
};
let repo = "";
let rootSha = "";

function git(...args: string[]): string {
    const run = Bun.spawnSync(["git", ...args], { cwd: repo, env, stdout: "pipe", stderr: "pipe" });
    if (run.exitCode !== 0) throw new Error(`git ${args.join(" ")}: ${run.stderr.toString()}`);
    return run.stdout.toString().trim();
}

function write(path: string, body: string): void {
    const full = join(repo, path);
    mkdirSync(dirname(full), { recursive: true });
    writeFileSync(full, body);
}

beforeAll(() => {
    repo = mkdtempSync(join(tmpdir(), "plan-gate-"));
    git("init", "-q", "-b", "main");
    write("README.md", "base\n");
    git("add", "-A");
    git("commit", "-q", "-m", "chore: base");
    rootSha = git("rev-parse", "HEAD");
});

afterAll(() => {
    if (repo) rmSync(repo, { recursive: true, force: true });
});

test("a merge from main with a non-planning change from the second parent passes", () => {
    const base = rootSha;
    git("switch", "-q", "-c", "docs/topic", base);
    write(PLAN, "- Plan approved: PENDING\n");
    git("add", "-A");
    git("commit", "-q", "-m", "docs(plan): topic");
    write(PLAN, "- Plan approved: user, 2026-11-26\n");
    git("add", "-A");
    git("commit", "-q", "-m", "docs(plan): topic approved");
    write("scripts/work.ts", "export {};\n");
    git("add", "-A");
    git("commit", "-q", "-m", "chore(scripts): work after approval");

    git("switch", "-q", "main");
    write("apps/api/src/from-main.ts", "export {};\n");
    git("add", "-A");
    git("commit", "-q", "-m", "feat(api): a change that landed on main");

    git("switch", "-q", "docs/topic");
    git("merge", "-q", "--no-ff", "-m", "Merge main into the branch", "main");

    const commits = collectCommits(base, "HEAD", repo);
    expect(commits.map((c) => c.subject)).toEqual([
        "docs(plan): topic",
        "docs(plan): topic approved",
        "chore(scripts): work after approval",
    ]);
    expect(commits[0]?.plans[PLAN]).toBe(false);
    expect(commits[1]?.plans[PLAN]).toBe(true);
    expect(checkPlanGate(commits)).toEqual([]);
});

test("the same history fails when the work commit comes before the approval", () => {
    const base = rootSha;
    git("switch", "-q", "-c", "docs/early", base);
    write("scripts/early.ts", "export {};\n");
    git("add", "-A");
    git("commit", "-q", "-m", "chore(scripts): work first");
    write(PLAN, "- Plan approved: user, 2026-11-26\n");
    git("add", "-A");
    git("commit", "-q", "-m", "docs(plan): approved late");

    const errors = checkPlanGate(collectCommits(base, "HEAD", repo));
    expect(errors).toHaveLength(1);
    expect(errors[0]).toContain("scripts/early.ts");
});

// F1: git quotes odd names in text output; the script reads NUL-delimited output.
test("a lesson file with a non-ASCII name and a work file with a tab in the name are read as written", () => {
    const base = rootSha;
    git("switch", "-q", "-c", "docs/names", base);
    write("docs/lessons/aksi-\u00e9.md", "x\n");
    git("add", "-A");
    git("commit", "-q", "-m", "docs(lessons): a lesson with a non-ASCII name");
    write("scripts/a\tb.ts", "export {};\n");
    git("add", "-A");
    git("commit", "-q", "-m", "chore(scripts): a work file with a tab in the name");

    const commits = collectCommits(base, "HEAD", repo);
    expect(commits[0]?.files).toEqual(["docs/lessons/aksi-\u00e9.md"]);
    expect(commits[1]?.files).toEqual(["scripts/a\tb.ts"]);
    const errors = checkPlanGate(commits);
    expect(errors).toHaveLength(1);
    expect(errors[0]).toContain("scripts/a\tb.ts");
});

// F5 (CODE round 2): control characters in a subject must not split a record.
test("a commit subject with the record and unit separator characters is read as written", () => {
    const base = rootSha;
    const subject = "chore: odd \u001e and \u001f subject";
    git("switch", "-q", "-c", "docs/subject", base);
    write("docs/lessons/L900-x.md", "x\n");
    git("add", "-A");
    git("commit", "-q", "-m", subject);

    const commits = collectCommits(base, "HEAD", repo);
    expect(commits).toHaveLength(1);
    expect(commits[0]?.subject).toBe(subject);
    expect(commits[0]?.files).toEqual(["docs/lessons/L900-x.md"]);
});

// L328: a docs/plans file with neither approval line is a draft, not a plan.
test("a docs/plans file is a plan only with a Plan approved or an Execution mode line", () => {
    expect(isPlanDocument("- Plan approved: PENDING\n")).toBe(true);
    expect(isPlanDocument("# Topic\n\n- Execution mode: PENDING\n")).toBe(true);
    expect(isPlanDocument("# Impact map\n\nNo approval line here.\n")).toBe(false);
});

// T25b (review F1): a Discovery section or an Execution Context heading also marks a plan.
test("a docs/plans file with a Discovery or an Execution Context heading is a plan", () => {
    expect(isPlanDocument("# Topic\n\n## Discovery\n\nBR1 ...\n")).toBe(true);
    expect(isPlanDocument("# Topic\n\n## Execution Context\n\n- Mode: 1\n")).toBe(true);
    expect(isPlanDocument("# Impact map\n\nA Discovery of facts, no heading.\n")).toBe(false);
});

test("a plan with only a Discovery section is unapproved and blocks a work commit", () => {
    const base = rootSha;
    git("switch", "-q", "-c", "docs/discovery", base);
    write(PLAN, "# Topic\n\n## Discovery\n\nBR1 ...\n");
    git("add", "-A");
    git("commit", "-q", "-m", "docs(plan): discovery only");
    write("scripts/work.ts", "export {};\n");
    git("add", "-A");
    git("commit", "-q", "-m", "chore(scripts): work before approval");

    const commits = collectCommits(base, "HEAD", repo);
    expect(commits[0]?.plans[PLAN]).toBe(false);
    const errors = checkPlanGate(commits);
    expect(errors).toHaveLength(1);
    expect(errors[0]).toContain("scripts/work.ts");
});

test("a legacy plan with an Execution Context and Mode 1 is a plan", () => {
    const base = rootSha;
    git("switch", "-q", "-c", "docs/legacy", base);
    write(PLAN, "# Topic\n\n## Execution Context\n\n- Mode: 1\n");
    git("add", "-A");
    git("commit", "-q", "-m", "docs(plan): legacy plan");

    const commits = collectCommits(base, "HEAD", repo);
    expect(commits[0]?.plans[PLAN]).toBe(false);
});

test("a branch with an approved plan and a draft without an approval line passes", () => {
    const base = rootSha;
    const draft = "docs/plans/2026-11-26-topic-impact.md";
    git("switch", "-q", "-c", "docs/draft", base);
    write(PLAN, "- Plan approved: user, 2026-11-26\n");
    write(draft, "# Impact map\n\nA draft, not a plan.\n");
    git("add", "-A");
    git("commit", "-q", "-m", "docs(plan): plan and a draft");
    write("scripts/work.ts", "export {};\n");
    git("add", "-A");
    git("commit", "-q", "-m", "chore(scripts): work after approval");

    const commits = collectCommits(base, "HEAD", repo);
    expect(commits[0]?.plans[PLAN]).toBe(true);
    expect(commits[0]?.plans[draft]).toBeNull();
    expect(checkPlanGate(commits)).toEqual([]);
});

test("a plan with Execution mode PENDING still blocks work", () => {
    const base = rootSha;
    git("switch", "-q", "-c", "docs/pending", base);
    write(PLAN, "# Topic\n\n- Execution mode: PENDING\n");
    git("add", "-A");
    git("commit", "-q", "-m", "docs(plan): pending plan");
    write("scripts/work.ts", "export {};\n");
    git("add", "-A");
    git("commit", "-q", "-m", "chore(scripts): work before approval");

    const errors = checkPlanGate(collectCommits(base, "HEAD", repo));
    expect(errors).toHaveLength(1);
    expect(errors[0]).toContain("scripts/work.ts");
});
