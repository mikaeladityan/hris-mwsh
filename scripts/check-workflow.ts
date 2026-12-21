#!/usr/bin/env bun
import { lstat, readFile, readdir, readlink } from "node:fs/promises";
import { posix, resolve } from "node:path";

// Regression checks for the workflow owned by docs/ai-development-flow.md.
// The repo installs no Git hooks (flow §8.2): CI and branch-finish run this check.

/** The exact block in docs/ai-development-flow.md. */
export const REQUIRED = [
    "Phases: start-feature -> feature-discovery -> feature-design -> feature-plan -> feature-context-load -> feature-execute -> branch-finish",
    "Bug: bug-fix",
    "BE entry: feature-context-load -> backend-dev-flow",
    "FE entry: feature-context-load -> frontend-dev-flow",
    "Gates: backend-security-review, backend-code-review, frontend-security-review, frontend-code-review",
    "Verify: backend-verify, frontend-verify",
    "Modes: 1 = Full execution, 2 = Step-by-step",
    "Team: solo | team; positions SA, ARC, BE, FE, QA; QA report docs/qa/<date>-<topic>.md",
];

/** Contract lines that name no skill. */
const NOT_ROUTED = ["Modes:", "Team:"];

/** Files that the Team line of the contract depends on. */
export const TEAM_FILES = ["docs/team.md", "docs/qa/README.md"];

/** Skills removed when the repo moved to this flow. No agent file may route to them. */
export const RETIRED = [
    "backend-controller-routes", "backend-export-csv", "backend-import-pipeline", "backend-schema-dto",
    "backend-service", "backend-sheet-sync", "backend-type-safety", "brainstorming", "component-refactoring",
    "compress", "dispatching-parallel-agents", "executing-plans", "finishing-a-development-branch",
    "frontend-query-hooks", "frontend-schema-dto", "frontend-service", "frontend-type-safety",
    "frontend-ui-design", "orchestrated-pipeline", "rbac-permissions", "receiving-code-review",
    "requesting-code-review", "subagent-driven-development", "systematic-debugging", "test-driven-development",
    "using-git-worktrees", "using-superpowers", "verification-before-completion", "webapp-testing",
    "writing-plans", "writing-skills",
];

/** Codex loads at most this many bytes of AGENTS.md (`project_doc_max_bytes` default) and drops the rest. */
export const AGENTS_MD_BUDGET = 32768;

/** Agent-facing files outside .agents/ that route work. */
const AGENT_DOCS = ["AGENTS.md", "CLAUDE.md", "GEMINI.md", ".claude/CLAUDE.md", "POLICY.md", "docs/ai-development-flow.md"];

function localPath(value: unknown): value is string {
    return typeof value === "string" && value.trim().length > 0 &&
        !value.startsWith("/") && !/[\\:\u0000-\u001f]/.test(value) &&
        !value.split("/").includes("..");
}

async function text(path: string): Promise<string | undefined> {
    try {
        return await readFile(path, "utf8");
    } catch {
        return undefined;
    }
}

async function markdownFiles(dir: string): Promise<string[]> {
    const out: string[] = [];
    let entries;
    try {
        entries = await readdir(dir, { withFileTypes: true });
    } catch {
        return out;
    }
    for (const entry of entries) {
        const path = resolve(dir, entry.name);
        if (entry.isDirectory()) out.push(...await markdownFiles(path));
        else if (entry.name.endsWith(".md")) out.push(path);
    }
    return out;
}

/**
 * Checks the workflow-contract block, the skill frontmatter, the `.claude/skills` symlink,
 * the Gemini guidelines, inline `references/...` and `templates/...` paths, and that no
 * agent file routes to a retired skill. Files are read only; their contents never run.
 */
export async function checkWorkflow(root: string): Promise<string[]> {
    const errors: string[] = [];
    const canonical = ".agents/skills";

    let skills: string[] = [];
    try {
        skills = (await readdir(resolve(root, canonical), { withFileTypes: true }))
            .filter((entry) => entry.isDirectory()).map((entry) => entry.name).sort();
    } catch {
        errors.push(`Cannot read skill directory: ${canonical}`);
    }

    const bodies = new Map<string, string>();
    for (const name of skills) {
        const body = await text(resolve(root, canonical, name, "SKILL.md"));
        if (body === undefined) {
            errors.push(`Missing SKILL.md: ${name}`);
            continue;
        }
        bodies.set(name, body);
        const front = /^---\r?\n([\s\S]*?)\r?\n---/.exec(body)?.[1];
        const declared = front && /^name:\s*(.+)$/m.exec(front)?.[1]?.trim();
        if (!front || !/^description:\s*\S/m.test(front)) errors.push(`Missing frontmatter: ${name}`);
        else if (declared !== name) errors.push(`Frontmatter name differs: ${name}`);
        if (RETIRED.includes(name)) errors.push(`Retired skill present: ${name}`);
    }

    try {
        const mirror = resolve(root, ".claude/skills");
        if (!(await lstat(mirror)).isSymbolicLink()) errors.push(".claude/skills must be a symlink");
        else if (posix.normalize(await readlink(mirror)) !== "../.agents/skills") {
            errors.push(".claude/skills must point to ../.agents/skills");
        }
    } catch {
        errors.push("Missing .claude/skills symlink");
    }

    const flow = await text(resolve(root, "docs/ai-development-flow.md")) ?? "";
    const start = "<!-- workflow-contract:start -->";
    const end = "<!-- workflow-contract:end -->";
    const startIndex = flow.indexOf(start);
    const endIndex = flow.indexOf(end);
    const markersValid = flow.split(start).length === 2 && flow.split(end).length === 2 && startIndex < endIndex;
    const lines = markersValid ? flow.slice(startIndex + start.length, endIndex).trim().split(/\r?\n/) : [];
    if (!markersValid || lines.length !== REQUIRED.length || lines.some((line, i) => line !== REQUIRED[i])) {
        errors.push("Invalid workflow contract block");
    }
    const routed = new Set(REQUIRED.filter((line) => !NOT_ROUTED.some((prefix) => line.startsWith(prefix)))
        .flatMap((line) => line.match(/[a-z]+(?:-[a-z]+)+/g) ?? []));
    for (const name of routed) {
        if (!bodies.has(name)) errors.push(`Missing routed skill: ${name}`);
    }

    for (const path of TEAM_FILES) {
        if (await text(resolve(root, path)) === undefined) errors.push(`Missing team file: ${path}`);
    }
    const team = await text(resolve(root, "docs/team.md")) ?? "";
    if (!/^Mode: (solo|team)$/m.test(team)) errors.push("docs/team.md needs a line `Mode: solo` or `Mode: team`");

    try {
        const parsed: unknown = JSON.parse(await readFile(resolve(root, ".gemini/settings.json"), "utf8"));
        if (typeof parsed !== "object" || parsed === null || !("guidelines" in parsed) || !Array.isArray(parsed.guidelines)) {
            errors.push("Invalid Gemini guidelines");
        } else {
            for (const item of parsed.guidelines) {
                if (!localPath(item)) errors.push("Invalid local guideline path");
                else if (await text(resolve(root, item)) === undefined) errors.push(`Missing guideline: ${item}`);
            }
        }
    } catch {
        errors.push("Cannot parse Gemini settings");
    }

    for (const [name, body] of bodies) {
        for (const match of body.matchAll(/`((?:references|templates)\/[^`\s]+)`/g)) {
            const reference = match[1];
            if (reference === undefined) continue;
            if (!localPath(reference)) errors.push(`Invalid reference in ${name}: ${reference}`);
            else if (/[<>{}*?]/.test(reference)) continue;
            else if (await text(resolve(root, canonical, name, reference)) === undefined) {
                errors.push(`Missing reference: ${name}/${reference}`);
            }
        }
    }

    const routingFiles = [
        ...await markdownFiles(resolve(root, ".agents")),
        ...AGENT_DOCS.map((path) => resolve(root, path)),
    ];
    const retired = new RegExp("`(?:superpowers:)?(" + RETIRED.join("|") + ")`", "g");
    for (const path of routingFiles) {
        const body = await text(path);
        if (body === undefined) continue;
        const shown = posix.relative(root, path);
        for (const match of body.matchAll(retired)) errors.push(`Retired skill named in ${shown}: ${match[1]}`);
        if (/`superpowers:[a-z-]+`/.test(body)) errors.push(`Superpowers skill named in ${shown}`);
    }

    const agents = await text(resolve(root, "AGENTS.md"));
    const size = agents === undefined ? 0 : Buffer.byteLength(agents, "utf8");
    if (size > AGENTS_MD_BUDGET) {
        errors.push(`AGENTS.md is ${size} bytes; the Codex project doc budget is ${AGENTS_MD_BUDGET}`);
    }

    return [...new Set(errors)].sort();
}

if (import.meta.main) {
    const errors = await checkWorkflow(resolve(import.meta.dir, ".."));
    for (const error of errors) console.error(error);
    console.log(`workflow-check: ${errors.length} error`);
    process.exitCode = errors.length === 0 ? 0 : 1;
}
