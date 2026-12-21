import { afterEach, expect, test } from "bun:test";
import { mkdir, mkdtemp, rm, symlink, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { REQUIRED, checkWorkflow } from "../check-workflow.ts";

const roots: string[] = [];
const flow = `# Flow\n\n<!-- workflow-contract:start -->\n${REQUIRED.join("\n")}\n<!-- workflow-contract:end -->\n`;
const routed = [...new Set(REQUIRED.filter((line) => !line.startsWith("Modes:")).flatMap((line) => line.match(/[a-z]+(?:-[a-z]+)+/g) ?? []))];

afterEach(async () => {
    await Promise.all(roots.splice(0).map((root) => rm(root, { recursive: true, force: true })));
});

async function put(root: string, path: string, content: string): Promise<void> {
    await mkdir(dirname(join(root, path)), { recursive: true });
    await writeFile(join(root, path), content);
}

const skill = (name: string, body = "") => `---\nname: ${name}\ndescription: Use when testing.\n---\n\n# ${name}\n${body}`;

async function fixture(): Promise<string> {
    const root = await mkdtemp(join(tmpdir(), "workflow-check-"));
    roots.push(root);
    for (const name of routed) await put(root, `.agents/skills/${name}/SKILL.md`, skill(name));
    await mkdir(join(root, ".claude"), { recursive: true });
    await symlink("../.agents/skills", join(root, ".claude/skills"));
    await put(root, "docs/ai-development-flow.md", flow);
    await put(root, "GEMINI.md", "# Gemini\n");
    await put(root, ".gemini/settings.json", JSON.stringify({ guidelines: ["GEMINI.md"] }));
    await put(root, "docs/team.md", "# Team\n\nMode: solo\n");
    await put(root, "docs/qa/README.md", "# QA\n");
    return root;
}

test("accepts a complete workflow", async () => {
    expect(await checkWorkflow(await fixture())).toEqual([]);
});

test("requires the exact contract block", async () => {
    const root = await fixture();
    await put(root, "docs/ai-development-flow.md", flow.replace("Bug: bug-fix", "Bug: debug"));
    expect(await checkWorkflow(root)).toContain("Invalid workflow contract block");
});

test("reports a routed skill that does not exist", async () => {
    const root = await fixture();
    await rm(join(root, ".agents/skills/bug-fix"), { recursive: true });
    expect(await checkWorkflow(root)).toContain("Missing routed skill: bug-fix");
});

test("requires frontmatter name equal to the directory", async () => {
    const root = await fixture();
    await put(root, ".agents/skills/bug-fix/SKILL.md", skill("bugfix"));
    expect(await checkWorkflow(root)).toContain("Frontmatter name differs: bug-fix");
});

test("requires .claude/skills to be a symlink", async () => {
    const root = await fixture();
    await rm(join(root, ".claude/skills"));
    await mkdir(join(root, ".claude/skills"));
    expect(await checkWorkflow(root)).toContain(".claude/skills must be a symlink");
});

test("reports a missing inline reference", async () => {
    const root = await fixture();
    await put(root, ".agents/skills/bug-fix/SKILL.md", skill("bug-fix", "Read `references/missing.md`.\n"));
    expect(await checkWorkflow(root)).toContain("Missing reference: bug-fix/references/missing.md");
});

test("refuses a retired skill named in an agent file", async () => {
    const root = await fixture();
    await put(root, "AGENTS.md", "Use `systematic-debugging` first.\n");
    expect(await checkWorkflow(root)).toContain("Retired skill named in AGENTS.md: systematic-debugging");
});

test("refuses a superpowers skill named in a skill", async () => {
    const root = await fixture();
    await put(root, ".agents/skills/bug-fix/SKILL.md", skill("bug-fix", "Load `superpowers:brainstorming`.\n"));
    expect(await checkWorkflow(root)).toContain("Superpowers skill named in .agents/skills/bug-fix/SKILL.md");
});

test("reports a missing Gemini guideline", async () => {
    const root = await fixture();
    await put(root, ".gemini/settings.json", JSON.stringify({ guidelines: ["MISSING.md"] }));
    expect(await checkWorkflow(root)).toContain("Missing guideline: MISSING.md");
});

test("reports a missing team file", async () => {
    const root = await fixture();
    await rm(join(root, "docs/qa"), { recursive: true });
    expect(await checkWorkflow(root)).toContain("Missing team file: docs/qa/README.md");
});

test("requires a solo or team mode line", async () => {
    const root = await fixture();
    await put(root, "docs/team.md", "# Team\n\nMode: split\n");
    expect(await checkWorkflow(root)).toContain("docs/team.md needs a line `Mode: solo` or `Mode: team`");
});

test("rejects an AGENTS.md over the Codex project doc budget", async () => {
    const root = await fixture();
    await put(root, "AGENTS.md", "a".repeat(32769));
    expect(await checkWorkflow(root)).toContain("AGENTS.md is 32769 bytes; the Codex project doc budget is 32768");
    await put(root, "AGENTS.md", "a".repeat(32768));
    expect(await checkWorkflow(root)).toEqual([]);
});
