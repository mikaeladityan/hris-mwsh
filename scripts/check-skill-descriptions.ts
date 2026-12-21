#!/usr/bin/env bun
import { readFile, readdir, stat } from "node:fs/promises";
import { dirname, posix, relative, resolve, sep } from "node:path";

// Skill hygiene checks (AGENTS.md → Skills). The agent skill listing shows the description of
// each skill; a long description is cut, and a long total hides descriptions. A dead path in a
// skill sends the next agent to a file that does not exist. The path check reads paths in inline
// code and Markdown links only; a path in plain text is not checked. Files are read only.

/** The maximum length of one `description` (Agent Skills frontmatter limit). */
export const DESCRIPTION_LIMIT = 1024;

/** The maximum length of all descriptions together, so that the listing shows every skill. */
export const TOTAL_LIMIT = 11000;

export interface SkillCheck {
    errors: string[];
    skills: number;
    total: number;
}

const CANONICAL = ".agents/skills";
/** First segments of a path from the repository root. */
const REPO_ROOTS = new Set(["apps", "packages", "docs", "scripts", ".agents", ".github", ".claude", ".gemini"]);
/** First segments of a path from a skill folder: the citing skill first, then any other skill. */
const SKILL_ROOTS = new Set(["references", "templates", "scripts", "assets"]);
/** First segments of a path from a package folder. */
const PACKAGE_ROOTS = new Set(["src", "internal", "cmd", "migrations", "scripts"]);
const PACKAGES = ["apps/api", "apps/web", "packages/shared"];
/** Local or generated files that a fresh checkout does not have. */
const LOCAL_ONLY = /(^|\/)(\.env[^/]*|dist|node_modules|\.codegraph|\.design-board|\.turbo)(\/|$)/;
/** Placeholders and patterns. Only the literal directory before the first one is checked. */
const PLACEHOLDER = /[<>{}*?$|\\]|\.\.\.|YYYY/;
const XML_TAG = /<\/?[A-Za-z][\w.-]*(?:\s[^<>]*)?\/?>/;

async function exists(path: string): Promise<boolean> {
    try {
        await stat(path);
        return true;
    } catch {
        return false;
    }
}

async function markdownFiles(dir: string): Promise<string[]> {
    const out: string[] = [];
    for (const entry of await readdir(dir, { withFileTypes: true })) {
        const path = resolve(dir, entry.name);
        if (entry.isDirectory()) out.push(...await markdownFiles(path));
        else if (entry.name.endsWith(".md")) out.push(path);
    }
    return out.sort();
}

/** Returns the description, or undefined when it is missing, empty, or not a string. */
export function readDescription(body: string): string | undefined {
    const front = /^---\r?\n([\s\S]*?)\r?\n---/.exec(body)?.[1];
    if (front === undefined) return undefined;
    let parsed: unknown;
    try {
        parsed = Bun.YAML.parse(front);
    } catch {
        return undefined;
    }
    if (typeof parsed !== "object" || parsed === null || !("description" in parsed)) return undefined;
    const value = parsed.description;
    return typeof value === "string" && value.trim().length > 0 ? value : undefined;
}

/** Removes fenced code blocks: example code is not a citation. */
function prose(body: string): string {
    let fenced = false;
    return body.split(/\r?\n/).filter((line) => {
        if (/^\s*(```|~~~)/.test(line)) {
            fenced = !fenced;
            return false;
        }
        return !fenced;
    }).join("\n");
}

interface Citation {
    path: string;
    link: boolean;
}

function citations(body: string): Citation[] {
    const text = prose(body);
    const out: Citation[] = [];
    for (const match of text.matchAll(/`([^`\s]+)`/g)) if (match[1]) out.push({ path: match[1], link: false });
    const links = text.replace(/`[^`\n]*`/g, "");
    for (const match of links.matchAll(/\]\(([^)\s]+)\)/g)) if (match[1]) out.push({ path: match[1], link: true });
    return out;
}

/**
 * Returns the path to check: the path itself, or for a path with a placeholder or glob, its
 * literal directory up to the last `/` before the first placeholder. Empty when no such directory.
 */
function literalPath(path: string): string {
    const index = PLACEHOLDER.exec(path)?.index;
    if (index === undefined) return path;
    const cut = path.lastIndexOf("/", index);
    return cut <= 0 ? "" : path.slice(0, cut + 1);
}

/** Returns the candidate files of a cited path, or an empty list when it is not a repo path. */
function candidates(root: string, skillDirs: string[], fileDir: string, citation: Citation): string[] {
    if (/^[a-z][a-z0-9+.-]*:/i.test(citation.path) || citation.path.startsWith("#")) return [];
    const path = literalPath(citation.path.replace(/^\.\//, "").replace(/#.*$/, "").replace(/:\d.*$/, ""));
    if (path.length === 0 || LOCAL_ONLY.test(path)) return [];
    // A template is copied elsewhere; its relative links resolve at the copy, not in the skill.
    if (citation.link) return fileDir.split(sep).includes("templates") ? [] : [resolve(fileDir, path)];
    const first = path.split("/")[0] ?? "";
    if (!path.includes("/")) return [];
    const out: string[] = [];
    if (SKILL_ROOTS.has(first)) out.push(...skillDirs.map((dir) => resolve(dir, path)));
    if (REPO_ROOTS.has(first)) out.push(resolve(root, path));
    if (PACKAGE_ROOTS.has(first)) out.push(...PACKAGES.map((pkg) => resolve(root, pkg, path)));
    return out;
}

/**
 * Checks every skill in `.agents/skills/`: one description each, at most DESCRIPTION_LIMIT
 * characters and without an XML tag, all descriptions at most TOTAL_LIMIT characters, and every
 * repo path that a skill file cites in inline code or a Markdown link exists. Plain text is not read.
 */
export async function checkSkills(root: string): Promise<SkillCheck> {
    const errors: string[] = [];
    let names: string[] = [];
    try {
        names = (await readdir(resolve(root, CANONICAL), { withFileTypes: true }))
            .filter((entry) => entry.isDirectory()).map((entry) => entry.name).sort();
    } catch {
        return { errors: [`Cannot read skill directory: ${CANONICAL}`], skills: 0, total: 0 };
    }

    const allSkillDirs = names.map((name) => resolve(root, CANONICAL, name));
    let total = 0;
    for (const name of names) {
        const skillDir = resolve(root, CANONICAL, name);
        const skillDirs = [skillDir, ...allSkillDirs.filter((dir) => dir !== skillDir)];
        let body = "";
        try {
            body = await readFile(resolve(skillDir, "SKILL.md"), "utf8");
        } catch {
            // A missing SKILL.md gets its own error from check-workflow; it has no description here.
        }
        const description = readDescription(body);
        if (description === undefined) {
            errors.push(`Missing description: ${name}`);
        } else {
            const length = [...description].length;
            total += length;
            if (length > DESCRIPTION_LIMIT) {
                errors.push(`Description too long: ${name} has ${length} characters; the limit is ${DESCRIPTION_LIMIT}`);
            }
            const tag = XML_TAG.exec(description)?.[0];
            if (tag) errors.push(`Description has an XML tag: ${name} (${tag})`);
        }

        for (const file of await markdownFiles(skillDir)) {
            const shown = relative(root, file).split(sep).join(posix.sep);
            const text = await readFile(file, "utf8");
            for (const citation of citations(text)) {
                const paths = candidates(root, skillDirs, dirname(file), citation);
                if (paths.length === 0) continue;
                let found = false;
                for (const path of paths) if (await exists(path)) found = true;
                if (!found) errors.push(`Dead path in ${shown}: ${citation.path}`);
            }
        }
    }
    if (total > TOTAL_LIMIT) errors.push(`Descriptions total ${total} characters; the limit is ${TOTAL_LIMIT}`);

    return { errors: [...new Set(errors)].sort(), skills: names.length, total };
}

if (import.meta.main) {
    const result = await checkSkills(resolve(import.meta.dir, ".."));
    for (const error of result.errors) console.error(error);
    console.log(`skill-check: ${result.skills} skills, descriptions ${result.total}/${TOTAL_LIMIT} characters, ${result.errors.length} error`);
    process.exitCode = result.errors.length === 0 ? 0 : 1;
}
