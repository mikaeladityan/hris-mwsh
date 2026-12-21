// Decides which heavy SOP Gate jobs a change needs (docs/testing/ci.md → Path filter).
// Every filter is a denylist: a path runs a job unless a rule below names it as docs or as the
// other app only. A new path anywhere else runs every job, so no change skips CI by mistake.
import { appendFileSync } from "node:fs";

export type CiJobs = {
    gate: boolean; // sop-gate: turbo gate, parity, canonical greps
    api: boolean; // backend-integration
    web: boolean; // frontend-ui
    migration: boolean; // backend-migration
};

const ALL: CiJobs = { gate: true, api: true, web: true, migration: true };
const NONE: CiJobs = { gate: false, api: false, web: false, migration: false };

// Any of these runs every job: they change the toolchain, the install, or the shared contract.
const FAIL_SAFE: RegExp[] = [
    /^\.github\/workflows\//,
    /^package\.json$/,
    /^bun\.lock$/,
    /^tsconfig\.base\.json$/,
    /^turbo\.json$/,
    /^packages\/shared\//,
    /^scripts\/ci-changes\.ts$/,
];

// Docs, skills, and agent config. The always-on `workflow` job checks them
// (check:workflow, the skill script tests); they start no heavy job.
// Only Markdown under docs/ is exempt: code and tests read other docs/ files
// (for example docs/integration/openapi.v1.json). Markdown under apps/ or
// packages/ is not exempt.
const DOCS_ONLY: RegExp[] = [
    /^docs\/.*\.md$/,
    /^\.agents\//,
    /^\.claude\//,
    /^\.gemini\//,
    /^(?!apps\/|packages\/)[^/]+\.md$/,
];

// The migration job runs for every apps/api change: the migration tests also read and import
// service source (for example the query-plan tests of purchase services).
const MIGRATION: RegExp[] = [/^apps\/api\//];

const matches = (path: string, rules: RegExp[]) => rules.some((rule) => rule.test(path));

export function decideJobs(changedFiles: string[]): CiJobs {
    // No trim: a path with leading or trailing spaces is a different path (git -z keeps it raw).
    const files = changedFiles.filter((file) => file.length > 0);
    if (files.some((file) => matches(file, FAIL_SAFE))) return { ...ALL };

    const jobs: CiJobs = { ...NONE };
    for (const file of files) {
        if (matches(file, DOCS_ONLY)) continue;
        jobs.gate = true;
        if (!file.startsWith("apps/web/")) jobs.api = true;
        if (!file.startsWith("apps/api/")) jobs.web = true;
        if (matches(file, MIGRATION)) jobs.migration = true;
    }
    return jobs;
}

/** A push to main, or a missing base, checks everything. */
export function decideForEvent(eventName: string, base: string | undefined, changedFiles: () => string[]): CiJobs {
    if (eventName !== "pull_request") return { ...ALL };
    if (!base || /^0+$/.test(base)) return { ...ALL };
    return decideJobs(changedFiles());
}

/** Splits `git diff --name-only -z` output into paths. */
export function parseNameList(output: string): string[] {
    return output.split("\0").filter(Boolean);
}

function gitChangedFiles(base: string, head: string): string[] {
    // -z: raw NUL-separated paths. Without it git quotes a path with special characters,
    // and a quoted path would match no rule.
    const result = Bun.spawnSync(["git", "diff", "--name-only", "--no-renames", "-z", `${base}...${head}`]);
    if (result.exitCode !== 0) {
        throw new Error(`git diff ${base}...${head} failed: ${result.stderr.toString()}`);
    }
    return parseNameList(result.stdout.toString());
}

if (import.meta.main) {
    const eventName = process.env.GITHUB_EVENT_NAME ?? "";
    const base = process.env.CI_BASE_SHA;
    const head = process.env.CI_HEAD_SHA ?? "HEAD";
    const jobs = decideForEvent(eventName, base, () => gitChangedFiles(base ?? "", head));
    const lines = Object.entries(jobs).map(([job, needed]) => `${job}=${needed}`);
    console.log(lines.join("\n"));
    const output = process.env.GITHUB_OUTPUT;
    if (output) appendFileSync(output, `${lines.join("\n")}\n`);
}
