#!/usr/bin/env bun
// Small GitHub REST client for the workflow skills. The repo does not install `gh`.
// Token: GH_TOKEN or GITHUB_TOKEN, else the git credential helper (`git credential fill`).
// Repo: the `origin` remote.
//
//   bun .agents/skills/github-tracking/scripts/gh.ts <command> [options]
//
// Commands:
//   labels ensure                                        create the track, job, and position labels
//   milestone create --title <t> [--description <d>]     print the milestone number (reuses one with that title)
//   milestone close --number <n>
//   issue create --title <t> --body-file <f> [--milestone <n>] [--labels a,b] [--assignees a,b]   print the number (reuses one with that title in the milestone, or among the issues without a milestone)
//   issue assign --number <n> --logins a,b               add assignees to an issue
//   issue comment --number <n> --body-file <f>           add a comment to an issue
//   issue tick --number <n> --task <T3>                  check "- [ ] T3 ..." in the body
//   issue close --number <n>
//   pr create --head <branch> --title <t> --body-file <f> [--draft] [--base <branch>]   print the PR url
//   pr checks --sha <sha>                                print check runs for a commit
//   pr view --number <n>                                 print head sha, merged, merge sha
//   branch restore --name <branch> --sha <sha>           recreate a deleted remote branch
//   setting auto-delete --value on|off                   delete_branch_on_merge
//   help                                                 print this list
//
// Every command except `help` needs the origin remote and a token. Track PRs in split mode pass
// --base <feature branch>. Without --base, a PR targets the PR base of its head branch:
// hotfix/* and staging → main, main → staging (back-merge), every other branch → staging (flow §2.0.1).

import { readFileSync } from "node:fs";
import { spawnSync } from "node:child_process";

import { validatePrBase } from "../../../../scripts/check-protected-branch";
import { INTEGRATION_BRANCH, RELEASE_BRANCH, prBase } from "../../../../scripts/base-branch";

const API = "https://api.github.com";

const fail = (message: string): never => {
    console.error(`gh.ts: ${message}`);
    process.exit(1);
};

const sh = (cmd: string, args: string[], input?: string): string => {
    // GIT_TERMINAL_PROMPT=0: never hang on a credential prompt in a non-interactive agent session.
    const result = spawnSync(cmd, args, {
        input,
        encoding: "utf8",
        env: { ...process.env, GIT_TERMINAL_PROMPT: "0" },
    });
    if (result.status !== 0) {
        fail(`${cmd} ${args.join(" ")} failed: ${result.stderr.trim()}`);
    }
    return result.stdout;
};

let cachedToken: string | null = null;
const token = (): string => {
    if (cachedToken) return cachedToken;
    const env = process.env.GH_TOKEN ?? process.env.GITHUB_TOKEN;
    if (env) {
        cachedToken = env;
        return env;
    }
    const out = sh("git", ["credential", "fill"], "protocol=https\nhost=github.com\n\n");
    const line = out.split("\n").find((l) => l.startsWith("password="));
    if (!line) fail("no token: set GH_TOKEN or store a GitHub credential in the git helper");
    cachedToken = (line as string).slice("password=".length);
    return cachedToken;
};

const repo = (): string => {
    const url = sh("git", ["remote", "get-url", "origin"]).trim();
    const match = url.match(/github\.com[:/](.+?)(?:\.git)?$/);
    if (!match) fail(`origin is not a GitHub remote: ${url}`);
    return (match as RegExpMatchArray)[1];
};

type Json = Record<string, unknown>;

const api = async (method: string, path: string, body?: unknown): Promise<unknown> => {
    const response = await fetch(`${API}${path}`, {
        method,
        headers: {
            Authorization: `Bearer ${token()}`,
            Accept: "application/vnd.github+json",
            "Content-Type": "application/json",
            "User-Agent": "hris-workflow",
        },
        body: body === undefined ? undefined : JSON.stringify(body),
        signal: AbortSignal.timeout(30_000),
    });
    const text = await response.text();
    if (!response.ok) fail(`${method} ${path} → ${response.status}: ${text.slice(0, 300)}`);
    return text ? JSON.parse(text) : null;
};

const opts = (argv: string[]): Record<string, string | true> => {
    const out: Record<string, string | true> = {};
    for (let i = 0; i < argv.length; i += 1) {
        const arg = argv[i];
        if (!arg.startsWith("--")) fail(`unexpected argument: ${arg}`);
        const key = arg.slice(2);
        const next = argv[i + 1];
        if (next === undefined || next.startsWith("--")) {
            out[key] = true;
        } else {
            out[key] = next;
            i += 1;
        }
    }
    return out;
};

const need = (o: Record<string, string | true>, key: string): string => {
    const v = o[key];
    if (typeof v !== "string") fail(`--${key} is required`);
    return v as string;
};

// Values that become URL path segments are validated before use, so an allow rule on a
// read-only subcommand cannot be turned into a request against another path.
const needNumber = (o: Record<string, string | true>, key: string): string => {
    const v = need(o, key);
    if (!/^\d{1,9}$/.test(v)) fail(`--${key} must be a positive integer`);
    return v;
};
const needSha = (o: Record<string, string | true>, key: string): string => {
    const v = need(o, key);
    if (!/^[0-9a-f]{7,40}$/i.test(v)) fail(`--${key} must be a git SHA`);
    return v;
};
const needRef = (o: Record<string, string | true>, key: string): string => {
    const v = need(o, key);
    if (!/^[A-Za-z0-9._\/-]{1,200}$/.test(v) || v.includes("..")) fail(`--${key} is not a valid branch name`);
    return v;
};

// Labels used by the issues. Colors follow docs/DESIGN.md (primary, accent foreground, warning,
// muted foreground, muted, destructive, secondary).
export const LABELS: Array<{ name: string; color: string; description: string }> = [
    { name: "track:contract", color: "253E51", description: "Contract lock: Prisma migration, @hris/shared schemas, permission keys" },
    { name: "track:be", color: "416E8B", description: "Backend track" },
    { name: "track:fe", color: "8A5900", description: "Frontend track" },
    { name: "track:docs", color: "526B7C", description: "Docs track" },
    { name: "position:SA", color: "416E8B", description: "Phase of the SA position (team mode)" },
    { name: "position:ARC", color: "253E51", description: "Phase of the ARC position (team mode)" },
    { name: "position:BE", color: "416E8B", description: "Phase of the BE position (team mode)" },
    { name: "position:FE", color: "8A5900", description: "Phase of the FE position (team mode)" },
    { name: "position:QA", color: "526B7C", description: "Phase of the QA position (team mode)" },
    { name: "job:feature", color: "E8F0F5", description: "Job type feature" },
    { name: "job:bugfix", color: "C0392B", description: "Job type bugfix" },
    { name: "job:hotfix", color: "C0392B", description: "Job type hotfix" },
    { name: "job:refactor", color: "CBDAE6", description: "Job type refactor" },
    { name: "job:chore", color: "CBDAE6", description: "Job type chore" },
    { name: "job:docs", color: "CBDAE6", description: "Job type docs" },
];

type Api = (method: string, path: string, body?: unknown) => Promise<unknown>;

/** Logins of a comma list. A GitHub login has letters, digits, and single hyphens only. */
export const parseLogins = (value: string): string[] => {
    const logins = value.split(",").map((s) => s.trim());
    if (logins.some((l) => !/^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})$/.test(l))) {
        throw new Error("--logins needs a comma list of valid GitHub logins");
    }
    return logins;
};

/**
 * The list path that `issue create` reads to find a duplicate title. Without a milestone it reads
 * only the issues without one (`milestone=none`), so a Fast or Bug issue never matches a plan issue.
 */
export const issueListPath = (r: string, milestone?: string): string =>
    `/repos/${r}/issues?milestone=${milestone ?? "none"}&state=all&per_page=100`;

/** The body of `POST /repos/{r}/issues`. Milestone and assignees are left out when absent. */
export const issueCreatePayload = (input: {
    title: string;
    body: string;
    milestone?: string;
    labels: string[];
    assignees?: string[];
}): Json => ({
    title: input.title,
    body: input.body,
    ...(input.milestone ? { milestone: Number(input.milestone) } : {}),
    labels: input.labels,
    ...(input.assignees && input.assignees.length > 0 ? { assignees: input.assignees } : {}),
});

/** Adds assignees to an issue. These calls change shared state (BR8). */
export const assignIssue = async (api: Api, r: string, number: string, logins: string[]): Promise<void> => {
    await api("POST", `/repos/${r}/issues/${number}/assignees`, { assignees: logins });
};

/** Adds a comment from a file. A missing or empty file fails before any API call. */
export const commentIssue = async (
    api: Api,
    r: string,
    number: string,
    bodyFile: string | undefined,
    read: (file: string) => string,
): Promise<void> => {
    if (!bodyFile) throw new Error("--body-file is required");
    const body = read(bodyFile);
    if (body.trim() === "") throw new Error(`--body-file ${bodyFile} is empty`);
    await api("POST", `/repos/${r}/issues/${number}/comments`, { body });
};

/** The usage text: the comment block at the top of the file, without later internal comments. */
/**
 * The base of a new PR from `head`: `base` when given, else the PR base of `head` (flow §2.0.1).
 * A head of `main` is a back-merge: its default base is `staging` (flow §2.0.1 item 3).
 */
export const prCreateBase = (head: string, base?: string): string => {
    const target = base ?? (head === RELEASE_BRANCH ? INTEGRATION_BRANCH : prBase(head));
    const errors = validatePrBase(head, target);
    if (errors.length > 0) throw new Error(errors.join("\n"));
    return target;
};

export const headerComment = (source: string): string => {
    const lines: string[] = [];
    for (const line of source.split("\n")) {
        if (line.startsWith("#!")) continue;
        if (!line.startsWith("//")) break;
        lines.push(line.replace(/^\/\/ ?/, ""));
    }
    return lines.join("\n");
};

/**
 * Number of the item with this exact title, or null. Pull requests in the issues list are
 * skipped. A create command reuses the match, so a rerun after a timeout creates no duplicate.
 */
export const findByTitle = (items: Json[], title: string): number | null => {
    const hit = items.find((i) => i.title === title && i.pull_request === undefined);
    return hit ? Number(hit.number) : null;
};

const usage = (): void => {
    console.log(headerComment(readFileSync(new URL(import.meta.url), "utf8")));
};

const parseLoginsOrFail = (value: string): string[] => {
    try {
        return parseLogins(value);
    } catch (error) {
        return fail(error instanceof Error ? error.message : String(error));
    }
};

const escapeRegExp = (s: string): string => s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");

const main = async (): Promise<void> => {
    const [group, action, ...rest] = process.argv.slice(2);
    if (!group || group === "help" || group === "--help") {
        usage();
        return;
    }
    const o = opts(rest);
    const r = repo();

    switch (`${group} ${action}`) {
        case "labels ensure": {
            const existing = (await api("GET", `/repos/${r}/labels?per_page=100`)) as Json[];
            const names = new Set(existing.map((l) => l.name as string));
            for (const label of LABELS) {
                if (names.has(label.name)) continue;
                await api("POST", `/repos/${r}/labels`, label);
                console.log(`created label ${label.name}`);
            }
            console.log("labels ok");
            return;
        }
        case "milestone create": {
            const title = need(o, "title");
            const all = (await api("GET", `/repos/${r}/milestones?state=all&per_page=100`)) as Json[];
            const existing = findByTitle(all, title);
            if (existing !== null) {
                console.log(String(existing));
                return;
            }
            const m = (await api("POST", `/repos/${r}/milestones`, {
                title,
                description: typeof o.description === "string" ? o.description : "",
            })) as Json;
            console.log(String(m.number));
            return;
        }
        case "milestone close": {
            await api("PATCH", `/repos/${r}/milestones/${needNumber(o, "number")}`, { state: "closed" });
            console.log("closed");
            return;
        }
        case "issue create": {
            const labels = typeof o.labels === "string" ? o.labels.split(",").map((s) => s.trim()) : [];
            const title = need(o, "title");
            const milestone = o.milestone === undefined ? undefined : needNumber(o, "milestone");
            const assignees = typeof o.assignees === "string" ? parseLoginsOrFail(o.assignees) : [];
            const known = (await api("GET", issueListPath(r, milestone))) as Json[];
            const existing = findByTitle(known, title);
            if (existing !== null) {
                console.log(String(existing));
                return;
            }
            const issue = (await api(
                "POST",
                `/repos/${r}/issues`,
                issueCreatePayload({ title, body: readFileSync(need(o, "body-file"), "utf8"), milestone, labels, assignees }),
            )) as Json;
            console.log(String(issue.number));
            return;
        }
        case "issue assign": {
            const number = needNumber(o, "number");
            await assignIssue(api, r, number, parseLoginsOrFail(need(o, "logins")));
            console.log(`assigned #${number}`);
            return;
        }
        case "issue comment": {
            const number = needNumber(o, "number");
            try {
                await commentIssue(api, r, number, typeof o["body-file"] === "string" ? o["body-file"] : undefined, (f) =>
                    readFileSync(f, "utf8"),
                );
            } catch (error) {
                return fail(error instanceof Error ? error.message : String(error));
            }
            console.log(`commented #${number}`);
            return;
        }
        case "issue tick": {
            const number = needNumber(o, "number");
            const task = need(o, "task");
            if (!/^[TG]\d{1,3}$/.test(task)) fail("--task must be a task or gate id such as T3 or G1");
            const issue = (await api("GET", `/repos/${r}/issues/${number}`)) as Json;
            const body = String(issue.body ?? "");
            // Accepts a task id (T3) or a gate id (G1) from templates/issue-track.md.
            const pattern = new RegExp(`^- \\[ \\] ${escapeRegExp(task)}\\b`, "m");
            if (!pattern.test(body)) {
                if (new RegExp(`^- \\[x\\] ${escapeRegExp(task)}\\b`, "mi").test(body)) {
                    console.log(`already ticked ${task} in #${number}`);
                    return;
                }
                fail(`no checkbox for ${task} in issue #${number}`);
            }
            await api("PATCH", `/repos/${r}/issues/${number}`, { body: body.replace(pattern, `- [x] ${task}`) });
            console.log(`ticked ${task} in #${number}`);
            return;
        }
        case "issue close": {
            await api("PATCH", `/repos/${r}/issues/${needNumber(o, "number")}`, { state: "closed" });
            console.log("closed");
            return;
        }
        case "pr create": {
            const head = needRef(o, "head");
            let base: string;
            try {
                base = prCreateBase(head, typeof o.base === "string" ? needRef(o, "base") : undefined);
            } catch (error) {
                return fail(error instanceof Error ? error.message : String(error));
            }
            const pr = (await api("POST", `/repos/${r}/pulls`, {
                head,
                base,
                title: need(o, "title"),
                body: readFileSync(need(o, "body-file"), "utf8"),
                draft: o.draft === true,
            })) as Json;
            console.log(String(pr.html_url));
            return;
        }
        case "pr checks": {
            const d = (await api("GET", `/repos/${r}/commits/${needSha(o, "sha")}/check-runs`)) as Json;
            const runs = (d.check_runs as Json[]) ?? [];
            if (runs.length === 0) console.log("no check runs");
            for (const c of runs) console.log(`${c.name}: ${c.status} / ${c.conclusion}`);
            return;
        }
        case "pr view": {
            const pr = (await api("GET", `/repos/${r}/pulls/${needNumber(o, "number")}`)) as Json;
            const head = pr.head as Json;
            console.log(`head=${head.sha} merged=${pr.merged} merge_sha=${pr.merge_commit_sha ?? ""}`);
            return;
        }
        case "branch restore": {
            await api("POST", `/repos/${r}/git/refs`, {
                ref: `refs/heads/${needRef(o, "name")}`,
                sha: needSha(o, "sha"),
            });
            console.log(`restored ${needRef(o, "name")}`);
            return;
        }
        case "setting auto-delete": {
            const value = need(o, "value");
            if (value !== "on" && value !== "off") fail("--value must be on or off");
            await api("PATCH", `/repos/${r}`, { delete_branch_on_merge: value === "on" });
            console.log(`delete_branch_on_merge=${value === "on"}`);
            return;
        }
        default:
            fail(`unknown command: ${group ?? ""} ${action ?? ""}`);
    }
};

if (import.meta.main) {
    main().catch((error) => fail(error instanceof Error ? error.message : String(error)));
}
