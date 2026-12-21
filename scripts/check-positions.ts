#!/usr/bin/env bun
// Position guard (docs/team.md → Position guard).
//   bun scripts/check-positions.ts --base <sha> --head <sha> --head-ref <branch> --pr-author <login>
//       CI, the authority. CI runs this file from the BASE checkout, never from the PR. With
//       GITHUB_TOKEN and GITHUB_REPOSITORY the pusher of the head SHA comes from the GitHub
//       activity API (resolvePusher), never from the event that started the run.
//   bun scripts/check-positions.ts --base <sha> [--head <sha>]   local advisory per commit email
//   bun scripts/check-positions.ts --whoami                      positions of this session
// The policy (Mode, holders, path ownership) never comes from the working tree. With --base it is
// docs/team.md at the BASE revision, so a change cannot grant itself a position in the same change.
// --whoami reads docs/team.md at the policy ref of the job branch: origin/staging, or origin/main
// for a hotfix (scripts/base-branch.ts). The docs/team.md guard runs in both modes.
import {
    type BasePolicy,
    type Position,
    type TeamConfig,
    currentEmail,
    git,
    holderOf,
    ownersOf,
    parseTeam,
    policyFromBase,
    positionsOf,
    positionsOfLogin,
    splitNul,
} from "./team-config.ts";

export interface CommitChange {
    sha: string;
    email: string;
    files: string[];
    /** A merge commit: `files` is its diff against the first parent. */
    merge?: boolean;
}

/** How a commit is tied to an authenticated GitHub login. */
export interface Attributed {
    login: string;
    /** `track PR`: the author of the merged PR into the integration branch that brought the commit.
     *  `signed commit`: a GitHub-verified signature whose author and committer are this login. */
    via: "track PR" | "signed commit";
}

/**
 * The login that brought each commit in. `undefined` means no merged track PR into the
 * integration branch and no verified signature ties the commit to a login. Examples are a
 * direct unsigned push and a local merge. CI builds it from the GitHub API (`attributeByApi`).
 */
export type Attribution = Map<string, Attributed | undefined>;

export interface PrCheck {
    /** The authenticated PR author login (`github.event.pull_request.user.login`). */
    prAuthor: string;
    /** The pusher of the head SHA (`resolvePusher`). A metadata event never replaces it. */
    actor: string;
    /** Changed paths of the PR, `base...head`. */
    files: string[];
    commits: CommitChange[];
    /** Commit attribution by authenticated login. Without it the integration check is advisory. */
    attribution?: Attribution;
}

const TEAM_FILE = "docs/team.md";

function notOwned(config: TeamConfig, file: string, held: Position[]): string | undefined {
    const owners = ownersOf(config, file);
    if (owners === "all" || owners.some((o) => held.includes(o))) return undefined;
    return owners.map((o) => `${o} (${holderOf(config, o)})`).join(", ");
}

/** Logins registered for ARC at the base. They alone may change docs/team.md, in both modes. */
function arcLogins(config: TeamConfig): string[] {
    return config.positions.find((p) => p.code === "ARC")?.logins ?? [];
}

/**
 * docs/team.md guard, in both modes. A PR that changes docs/team.md passes only when the PR
 * author and the actor are a login registered for ARC at the base. Bootstrap: when the base
 * has no ARC login and the base mode is solo, the change passes with a note. In team mode a
 * base without an ARC login fails closed.
 */
export function checkTeamFile(config: TeamConfig, check: Pick<PrCheck, "prAuthor" | "actor" | "files">): {
    errors: string[];
    notes: string[];
} {
    if (!check.files.includes(TEAM_FILE)) return { errors: [], notes: [] };
    const logins = arcLogins(config);
    if (logins.length === 0) {
        if (config.mode === "solo") {
            return { errors: [], notes: [`bootstrap: no ARC login at the base; ${TEAM_FILE} change accepted once`] };
        }
        return { errors: [`${TEAM_FILE}: no ARC login at the base; the check fails closed`], notes: [] };
    }
    const errors: string[] = [];
    const roles: [string, string][] = [["PR author", check.prAuthor]];
    if (check.actor.trim().toLowerCase() !== check.prAuthor.trim().toLowerCase()) roles.push(["actor", check.actor]);
    for (const [role, login] of roles) {
        const key = login.trim().replace(/^@/, "").toLowerCase();
        if (!logins.includes(key)) {
            errors.push(`${TEAM_FILE} belongs to ARC (${logins.join(", ")}); ${role} ${login || "(none)"} is not ARC at the base`);
        }
    }
    return { errors, notes: [] };
}

/**
 * CI authority. The docs/team.md guard runs in both modes. In team mode:
 * - A single-position PR passes when every changed path belongs to a position that the PR
 *   author holds, and the actor holds it too.
 * - Otherwise, a PR author who holds QA opens an integration PR (checkIntegration).
 */
export function checkPr(config: TeamConfig, check: PrCheck): { errors: string[]; notes: string[] } {
    const team = checkTeamFile(config, check);
    if (config.mode === "solo") return team;
    const errors = [...team.errors];
    const author = positionsOfLogin(config, check.prAuthor);
    const actor = positionsOfLogin(config, check.actor);
    if (author.length === 0) {
        errors.push(`PR author ${check.prAuthor || "(none)"} holds no position in docs/team.md → Positions (GitHub login)`);
        return { errors, notes: team.notes };
    }
    if (actor.length === 0) {
        errors.push(`actor ${check.actor || "(none)"} holds no position in docs/team.md → Positions (GitHub login)`);
        return { errors, notes: team.notes };
    }
    const single: string[] = [];
    for (const file of check.files) {
        if (file === TEAM_FILE) continue;
        const ownerForAuthor = notOwned(config, file, author);
        if (ownerForAuthor) single.push(`${file} belongs to ${ownerForAuthor}; PR author ${check.prAuthor} holds ${author.join(", ")}`);
        const sameLogin = check.actor.trim().toLowerCase() === check.prAuthor.trim().toLowerCase();
        const ownerForActor = sameLogin ? undefined : notOwned(config, file, actor);
        if (ownerForActor) single.push(`${file} belongs to ${ownerForActor}; actor ${check.actor} holds ${actor.join(", ")}`);
    }
    if (single.length === 0) return { errors, notes: team.notes };
    if (!author.includes("QA")) return { errors: [...errors, ...single], notes: team.notes };
    const integration = checkIntegration(config, check);
    return {
        errors: [...errors, ...integration.errors.map((e) => `integration PR: ${e}`)],
        notes: [...team.notes, ...integration.notes],
    };
}

/**
 * Integration PR opened by QA. Only paths of the PR diff count. Each commit is checked on its
 * own; another commit never covers a path for it.
 * - A merged track PR into the integration branch ties a commit to that PR author login.
 * - Otherwise a GitHub-verified signature ties it to the signer (for example ARC contract work).
 * - Otherwise the PR author and the pusher must both own each path of the commit.
 * - A merge commit counts only the paths where it differs from the automatic merge of its
 *   parents (mergeResolutionFiles). A clean merge from main adds no path; an evil merge does.
 * - A changed path that no commit changed fails.
 * Without an attribution map the check falls back to the commit email, as an advisory.
 */
export function checkIntegration(config: TeamConfig, check: PrCheck): { errors: string[]; notes: string[] } {
    const inDiff = new Set(check.files);
    const errors: string[] = [];
    const notes: string[] = [];
    const touched = new Set<string>();
    if (!check.attribution) notes.push("advisory: no GitHub attribution; commit emails used (git commit --author can set them)");
    for (const commit of check.commits) {
        const short = commit.sha.slice(0, 9);
        const files = commit.files.filter((f) => inDiff.has(f) && f !== TEAM_FILE);
        for (const f of files) touched.add(f);
        const owners: { who: string; held: Position[] }[] = [];
        if (check.attribution) {
            const attributed = check.attribution.get(commit.sha);
            if (attributed) {
                const who = attributed.via === "track PR" ? `track PR author ${attributed.login}` : `signed commit by ${attributed.login}`;
                owners.push({ who, held: positionsOfLogin(config, attributed.login) });
            } else {
                owners.push({ who: `PR author ${check.prAuthor}`, held: positionsOfLogin(config, check.prAuthor) });
                if (check.actor.trim().toLowerCase() !== check.prAuthor.trim().toLowerCase()) {
                    owners.push({ who: `actor ${check.actor}`, held: positionsOfLogin(config, check.actor) });
                }
            }
        } else {
            owners.push({ who: `author ${commit.email || "(no email)"}`, held: positionsOf(config, commit.email) });
        }
        const kind = commit.merge ? "merge commit" : "commit";
        for (const file of files) {
            for (const { who, held } of owners) {
                const owner = notOwned(config, file, held);
                if (owner) errors.push(`${short}: ${kind} changes ${file} (owned by ${owner}); ${who} holds ${held.join(", ") || "nothing"}`);
            }
        }
    }
    for (const file of check.files) {
        if (file === TEAM_FILE || ownersOf(config, file) === "all") continue;
        if (!touched.has(file)) errors.push(`${file}: not attributable to any commit`);
    }
    return { errors, notes };
}

type Get = (url: string, token: string) => Promise<unknown>;

interface PullSummary {
    merged_at: string;
    user: { login: string };
    base: { ref: string };
}

interface CommitSummary {
    author?: { login?: string } | null;
    committer?: { login?: string } | null;
    commit?: { verification?: { verified?: boolean } };
}

/**
 * Ties each commit to an authenticated login (Attributed). First a merged PR into `headRef`
 * (the integration branch); PRs into other branches do not count. Then a verified signature
 * whose author and committer logins agree. GitHub's own `web-flow` signer is not a person.
 */
export async function attributeByApi(
    commits: CommitChange[],
    repo: string,
    token: string,
    headRef: string,
    get: Get = githubGet,
): Promise<Attribution> {
    const attribution: Attribution = new Map();
    for (const commit of commits) {
        const pulls = await getAllPages(get, `https://api.github.com/repos/${repo}/commits/${commit.sha}/pulls`, token);
        const merged = (pulls as Array<Partial<PullSummary> | null>)
            .filter(
                (p): p is PullSummary =>
                    typeof p === "object" &&
                    p !== null &&
                    typeof p.merged_at === "string" &&
                    typeof p.user?.login === "string" &&
                    p.base?.ref === headRef,
            )
            .sort((a, b) => a.merged_at.localeCompare(b.merged_at));
        const track = merged[0]?.user.login.toLowerCase();
        if (track) {
            attribution.set(commit.sha, { login: track, via: "track PR" });
            continue;
        }
        const detail = (await get(`https://api.github.com/repos/${repo}/commits/${commit.sha}`, token)) as CommitSummary;
        const author = detail?.author?.login?.toLowerCase();
        const committer = detail?.committer?.login?.toLowerCase();
        const verified = detail?.commit?.verification?.verified === true;
        if (verified && author && author === committer && author !== "web-flow") {
            attribution.set(commit.sha, { login: author, via: "signed commit" });
        } else {
            attribution.set(commit.sha, undefined);
        }
    }
    return attribution;
}

interface ActivityItem {
    after?: string;
    activity_type?: string;
    actor?: { login?: string } | null;
}

/**
 * The login that pushed `headSha` to `headRef`, from the repository activity API. An `edited`
 * or `ready_for_review` run reuses this pusher, so a metadata event cannot replace it. No
 * push record for the head SHA fails closed (for example a PR from a fork).
 */
export async function resolvePusher(repo: string, headRef: string, headSha: string, token: string, get: Get = githubGet): Promise<string> {
    const ref = encodeURIComponent(`refs/heads/${headRef}`);
    const isHeadPush = (a: ActivityItem) =>
        a.after === headSha && ["push", "force_push", "branch_creation"].includes(a.activity_type ?? "") && typeof a.actor?.login === "string";
    const items = await getAllPages(get, `https://api.github.com/repos/${repo}/activity?ref=${ref}`, token, {
        stopWhen: (page) => (page as ActivityItem[]).some(isHeadPush),
    });
    const push = (items as ActivityItem[]).find(isHeadPush);
    if (!push?.actor?.login) throw new Error(`no push record for ${headSha.slice(0, 9)} on ${headRef}; the check fails closed`);
    return push.actor.login.toLowerCase();
}

/**
 * Paths where a merge commit differs from the automatic merge of its parents: the conflict
 * resolution and any extra change. A clean merge returns no path. More than two parents
 * fall back to the diff against the first parent (fail safe).
 */
export function mergeResolutionFiles(sha: string, cwd?: string): string[] {
    const parents = git(["rev-list", "--parents", "-n", "1", sha], cwd).trim().split(" ").slice(1);
    if (parents.length !== 2) {
        const files = splitNul(git(["diff-tree", "-m", "--first-parent", "--no-commit-id", "--name-only", "-z", "-r", "--no-renames", sha], cwd));
        return [...new Set(files)];
    }
    const result = Bun.spawnSync(["git", "merge-tree", "--write-tree", "--no-messages", parents[0] ?? "", parents[1] ?? ""], { cwd });
    // Exit 1 means conflicts; the tree is still written, with conflict markers.
    if (result.exitCode !== 0 && result.exitCode !== 1) throw new Error(`git merge-tree failed for ${sha}`);
    const auto = result.stdout.toString().split("\n")[0]?.trim() ?? "";
    if (!/^[0-9a-f]{40,64}$/.test(auto)) throw new Error(`git merge-tree gave no tree for ${sha}`);
    return splitNul(git(["diff-tree", "-r", "--name-only", "-z", "--no-renames", auto, `${sha}^{tree}`], cwd));
}

/** One page of a list: `githubGet` returns this when the `Link` header has `rel="next"`. */
export interface ListPage {
    items: unknown[];
    next?: string;
}

/**
 * Every page of a GitHub list endpoint. It follows the `rel="next"` URL of the `Link` header,
 * so page-number lists and cursor lists (`/activity`) both work. A plain array is the last page.
 * `stopWhen` ends early once a page holds what the caller needs. Past `maxPages` it fails closed.
 */
export async function getAllPages(
    get: Get,
    url: string,
    token: string,
    options: { maxPages?: number; stopWhen?: (page: unknown[]) => boolean } = {},
): Promise<unknown[]> {
    const maxPages = options.maxPages ?? 20;
    const all: unknown[] = [];
    let next: string | undefined = `${url}${url.includes("?") ? "&" : "?"}per_page=100`;
    for (let page = 1; next !== undefined; page++) {
        if (page > maxPages) throw new Error(`GitHub API: more than ${maxPages} pages for ${url}; the check fails closed`);
        const answer = await get(next, token);
        const items = Array.isArray(answer) ? answer : (answer as Partial<ListPage> | null)?.items;
        if (!Array.isArray(items)) throw new Error(`GitHub API: no list for ${url}`);
        all.push(...items);
        if (options.stopWhen?.(items)) return all;
        next = Array.isArray(answer) ? undefined : (answer as ListPage).next;
    }
    return all;
}

/** The `rel="next"` URL of a GitHub `Link` header, if any. */
export function nextLink(header: string | null): string | undefined {
    if (!header) return undefined;
    const match = header.split(",").map((part) => /<([^>]+)>;\s*rel="next"/.exec(part.trim())).find(Boolean);
    return match?.[1];
}

async function githubGet(url: string, token: string): Promise<unknown> {
    const response = await fetch(url, {
        headers: { Accept: "application/vnd.github+json", Authorization: `Bearer ${token}`, "X-GitHub-Api-Version": "2022-11-28" },
    });
    if (!response.ok) throw new Error(`GitHub API ${response.status} for ${url}`);
    const body: unknown = await response.json();
    const next = nextLink(response.headers.get("link"));
    return Array.isArray(body) && next ? ({ items: body, next } satisfies ListPage) : body;
}

/** Local advisory: the commit author email is not proof (git commit --author can set it). */
export function checkCommits(config: TeamConfig, commits: CommitChange[]): string[] {
    if (config.mode === "solo") return [];
    const errors: string[] = [];
    for (const commit of commits.filter((c) => !c.merge)) {
        const held = positionsOf(config, commit.email);
        const short = commit.sha.slice(0, 9);
        if (held.length === 0) {
            errors.push(`${short}: author ${commit.email || "(no email)"} holds no position in docs/team.md → Positions`);
            continue;
        }
        for (const file of commit.files) {
            const owner = notOwned(config, file, held);
            if (owner) errors.push(`${short}: ${file} belongs to ${owner}; author ${commit.email} holds ${held.join(", ")}`);
        }
    }
    return errors;
}

/** The policy at the base revision. A base without docs/team.md fails closed. */
export function policyAt(base: string, show: (spec: string) => string = (spec) => git(["show", spec])): TeamConfig {
    let text: string;
    try {
        text = show(`${base}:docs/team.md`);
    } catch {
        throw new Error(`cannot read docs/team.md at ${base}; the check fails closed`);
    }
    return parseTeam(text);
}

export interface Whoami {
    ok: boolean;
    message: string;
    positions: Position[];
}

/** Positions of this session, from the policy at the job base ref (never the working tree). */
export function whoami(policy: BasePolicy, email: string): Whoami {
    const config = policy.config;
    if (!config) {
        return {
            ok: false,
            positions: [],
            message: `docs/team.md di ${policy.ref} tidak bisa dibaca (${policy.error ?? "unknown"}) — hanya membaca`,
        };
    }
    if (config.mode === "team" && !policy.fetched) {
        return {
            ok: false,
            positions: [],
            message: `${policy.ref} tidak terjangkau — Mode: team tidak bisa dicek; hanya membaca sampai git fetch berhasil`,
        };
    }
    const stale = policy.fetched ? "" : ` (${policy.ref} tidak terjangkau; salinan terakhir)`;
    if (config.mode === "solo") {
        return { ok: true, positions: [], message: `Mode: solo di ${policy.ref}${stale} — semua posisi` };
    }
    if (!email) {
        return {
            ok: false,
            positions: [],
            message: "user.email belum diatur — jalankan: git config user.email <email-anda>",
        };
    }
    const held = positionsOf(config, email);
    if (held.length === 0) {
        return {
            ok: false,
            positions: [],
            message: `Mode: team di ${policy.ref} — ${email}: posisi belum terdaftar — jalankan start-feature`,
        };
    }
    return { ok: true, positions: held, message: `Mode: team di ${policy.ref} — ${email} memegang: ${held.join(", ")}` };
}

// -z everywhere: raw paths, never quoted (a quoted path would match no ownership row).
// Merge commits are included with their resolution paths only (mergeResolutionFiles).
function commitsInRange(base: string, head: string): CommitChange[] {
    const log = git(["log", "--format=%H%x00%ae%x00%P", `${base}..${head}`]).trim();
    if (!log) return [];
    return log.split("\n").map((line) => {
        const [sha = "", email = "", parents = ""] = line.split("\0");
        const merge = parents.trim().split(" ").length > 1;
        const files = merge
            ? mergeResolutionFiles(sha)
            : splitNul(git(["diff-tree", "--no-commit-id", "--name-only", "-z", "-r", "--no-renames", "--root", sha]));
        return { sha, email: email.toLowerCase(), files, merge };
    });
}

function changedFiles(base: string, head: string): string[] {
    return splitNul(git(["diff", "--name-only", "-z", "--no-renames", `${base}...${head}`]));
}

/** The value after `name`. A flag without a value is a usage error, never "not given". */
export function argValue(argv: string[], name: string): string | undefined | Error {
    const i = argv.indexOf(name);
    if (i < 0) return undefined;
    const value = argv[i + 1];
    if (value === undefined || value.startsWith("--") || value.trim() === "") return new Error(`${name} needs a value`);
    return value;
}

const USAGE =
    "usage: check-positions.ts --base <sha> [--head <sha>] [--pr-author <login> [--head-ref <branch>] [--actor <login>]] | --whoami";

function arg(name: string): string | undefined {
    const value = argValue(process.argv, name);
    if (value instanceof Error) {
        console.error(`${value.message}\n${USAGE}`);
        process.exit(2);
    }
    return value;
}

if (import.meta.main) {
    if (process.argv.includes("--whoami")) {
        const result = whoami(policyFromBase(), currentEmail());
        console.log(result.message);
        process.exit(result.ok ? 0 : 1);
    }
    const base = arg("--base");
    const head = arg("--head") ?? "HEAD";
    const prAuthor = arg("--pr-author");
    const headRef = arg("--head-ref");
    let actor = arg("--actor") ?? prAuthor;
    if (!base) {
        console.error(USAGE);
        process.exit(2);
    }
    let config: TeamConfig;
    try {
        config = policyAt(base);
    } catch (error) {
        console.error(`✗ ${(error as Error).message}`);
        process.exit(1);
    }
    const files = changedFiles(base, head);
    if (prAuthor !== undefined) {
        const commits = commitsInRange(base, head);
        const token = process.env.GITHUB_TOKEN;
        const repo = process.env.GITHUB_REPOSITORY;
        let attribution: Attribution | undefined;
        const needsIdentity = config.mode === "team" || files.includes("docs/team.md");
        if (token && repo && needsIdentity) {
            if (!headRef) {
                console.error(`✗ --head-ref is required with GITHUB_TOKEN\n${USAGE}`);
                process.exit(2);
            }
            try {
                // The pusher of the head SHA, never the login of the event that started the run.
                actor = await resolvePusher(repo, headRef, head, token);
                if (config.mode === "team") attribution = await attributeByApi(commits, repo, token, headRef);
            } catch (error) {
                console.error(`✗ cannot read the GitHub identity: ${(error as Error).message}; the check fails closed`);
                process.exit(1);
            }
        }
        const result = checkPr(config, { prAuthor, actor: actor ?? prAuthor, files, commits, attribution });
        for (const note of result.notes) console.log(`note: ${note}`);
        for (const error of result.errors) console.error(`✗ ${error}`);
        console.log(
            `check-positions: Mode: ${config.mode} at ${base}; PR author ${prAuthor}, actor ${actor}; ` +
                `${files.length} file(s), ${result.errors.length} error(s)`,
        );
        process.exit(result.errors.length === 0 ? 0 : 1);
    }
    if (config.mode === "solo") {
        console.log(`check-positions: Mode: solo at ${base} — no position check (CI still guards docs/team.md)`);
        process.exit(0);
    }
    const inDiff = new Set(files);
    const commits = commitsInRange(base, head).map((c) => ({ ...c, files: c.files.filter((f) => inDiff.has(f)) }));
    const errors = checkCommits(config, commits);
    for (const error of errors) console.error(`✗ ${error}`);
    console.log(
        `check-positions (advisory, by commit email): ${commits.length} commit(s), ${errors.length} error(s). ` +
            "CI decides with --pr-author and --actor.",
    );
    process.exit(errors.length === 0 ? 0 : 1);
}
