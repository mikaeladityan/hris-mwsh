import { afterEach, expect, test } from "bun:test";
import { mkdir, mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { DESCRIPTION_LIMIT, TOTAL_LIMIT, checkSkills } from "../check-skill-descriptions.ts";

const roots: string[] = [];

afterEach(async () => {
    await Promise.all(roots.splice(0).map((root) => rm(root, { recursive: true, force: true })));
});

async function put(root: string, path: string, content: string): Promise<void> {
    await mkdir(dirname(join(root, path)), { recursive: true });
    await writeFile(join(root, path), content);
}

const skill = (name: string, description = "Use when testing.", body = "") =>
    `---\nname: ${name}\ndescription: ${JSON.stringify(description)}\n---\n\n# ${name}\n${body}`;

async function fixture(): Promise<string> {
    const root = await mkdtemp(join(tmpdir(), "skill-check-"));
    roots.push(root);
    await put(root, ".agents/skills/alpha/SKILL.md", skill("alpha"));
    await put(root, ".agents/skills/alpha/references/guide.md", "# Guide\n");
    await put(root, "docs/team.md", "# Team\n");
    await put(root, "apps/api/src/lib/errors.ts", "export {};\n");
    await put(root, "apps/web/src/lib/api.ts", "export {};\n");
    await put(root, "scripts/base-branch.ts", "export {};\n");
    return root;
}

test("accepts a valid skill", async () => {
    const result = await checkSkills(await fixture());
    expect(result.errors).toEqual([]);
    expect(result.skills).toBe(1);
    expect(result.total).toBe("Use when testing.".length);
});

test("reports a description over the per-skill limit", async () => {
    const root = await fixture();
    await put(root, ".agents/skills/alpha/SKILL.md", skill("alpha", "x".repeat(DESCRIPTION_LIMIT + 1)));
    expect((await checkSkills(root)).errors).toContain(`Description too long: alpha has ${DESCRIPTION_LIMIT + 1} characters; the limit is ${DESCRIPTION_LIMIT}`);
});

test("accepts a description at the per-skill limit", async () => {
    const root = await fixture();
    await put(root, ".agents/skills/alpha/SKILL.md", skill("alpha", "x".repeat(DESCRIPTION_LIMIT)));
    expect((await checkSkills(root)).errors).toEqual([]);
});

test("reports a total over the listing budget", async () => {
    const root = await fixture();
    const count = Math.ceil((TOTAL_LIMIT + 1) / 1000);
    for (let i = 0; i < count; i++) await put(root, `.agents/skills/s${i}/SKILL.md`, skill(`s${i}`, "y".repeat(1000)));
    const result = await checkSkills(root);
    expect(result.errors.some((error) => error.startsWith("Descriptions total ") && error.endsWith(`the limit is ${TOTAL_LIMIT}`))).toBe(true);
});

test("reports a missing, empty, or invalid description", async () => {
    const root = await fixture();
    await put(root, ".agents/skills/alpha/SKILL.md", "---\nname: alpha\n---\n\n# alpha\n");
    await put(root, ".agents/skills/beta/SKILL.md", skill("beta", "  "));
    await put(root, ".agents/skills/gamma/SKILL.md", "---\nname: gamma\ndescription: [a, b]\n---\n");
    await put(root, ".agents/skills/delta/SKILL.md", "# no frontmatter\n");
    const { errors } = await checkSkills(root);
    for (const name of ["alpha", "beta", "gamma", "delta"]) expect(errors).toContain(`Missing description: ${name}`);
});

test("reports an XML tag in a description", async () => {
    const root = await fixture();
    await put(root, ".agents/skills/alpha/SKILL.md", skill("alpha", "Gate buttons with <Can> in the UI."));
    expect((await checkSkills(root)).errors).toContain("Description has an XML tag: alpha (<Can>)");
});

test("accepts comparison signs that are not tags", async () => {
    const root = await fixture();
    await put(root, ".agents/skills/alpha/SKILL.md", skill("alpha", "Use when a list has > 50 rows or a < b."));
    expect((await checkSkills(root)).errors).toEqual([]);
});

test("reports a dead repo path in SKILL.md and in a reference file", async () => {
    const root = await fixture();
    await put(root, ".agents/skills/alpha/SKILL.md", skill("alpha", undefined, "Read `docs/App/purchase/PRD.md` first.\n"));
    await put(root, ".agents/skills/alpha/references/guide.md", "See `apps/api/src/modules/application/suppliers/`.\n");
    const { errors } = await checkSkills(root);
    expect(errors).toContain("Dead path in .agents/skills/alpha/SKILL.md: docs/App/purchase/PRD.md");
    expect(errors).toContain("Dead path in .agents/skills/alpha/references/guide.md: apps/api/src/modules/application/suppliers/");
});

test("accepts existing paths, line suffixes, and package-relative paths", async () => {
    const root = await fixture();
    const body = [
        "`docs/team.md` and `docs/team.md:12` and `./docs/team.md#roster`.",
        "`apps/api/src/lib/errors.ts` and `src/lib/errors.ts` and `src/lib/api.ts`.",
        "`references/guide.md` and [guide](references/guide.md) and `scripts/base-branch.ts`.",
    ].join("\n");
    await put(root, ".agents/skills/alpha/SKILL.md", skill("alpha", undefined, body));
    expect((await checkSkills(root)).errors).toEqual([]);
});

test("resolves a package script and a reference of another skill", async () => {
    const root = await fixture();
    await put(root, "apps/api/scripts/check-conventions.ts", "export {};\n");
    await put(root, ".agents/skills/beta/SKILL.md", skill("beta", undefined, "`alpha` → `references/guide.md`; `scripts/check-conventions.ts`\n"));
    expect((await checkSkills(root)).errors).toEqual([]);
});

test("checks only inline code and links, not a path in plain text", async () => {
    const root = await fixture();
    await put(root, ".agents/skills/alpha/SKILL.md", skill("alpha", undefined, "Read docs/missing.md before editing.\n"));
    expect((await checkSkills(root)).errors).toEqual([]);
});

test("reads no link inside inline code", async () => {
    const root = await fixture();
    await put(root, ".agents/skills/alpha/SKILL.md", skill("alpha", undefined, "Call `OWNER_KEYS[type](slug)` here.\n"));
    expect((await checkSkills(root)).errors).toEqual([]);
});

test("reports a dead package-relative path and a dead relative link", async () => {
    const root = await fixture();
    await put(root, ".agents/skills/alpha/SKILL.md", skill("alpha", undefined, "`src/lib/stock-ledger.ts` and [x](references/missing.md)\n"));
    const { errors } = await checkSkills(root);
    expect(errors).toContain("Dead path in .agents/skills/alpha/SKILL.md: src/lib/stock-ledger.ts");
    expect(errors).toContain("Dead path in .agents/skills/alpha/SKILL.md: references/missing.md");
});

test("resolves a relative link from the file that cites it", async () => {
    const root = await fixture();
    await put(root, ".agents/skills/beta/SKILL.md", skill("beta"));
    await put(root, ".agents/skills/beta/references/a.md", "[guide](../../alpha/references/guide.md) and [gone](../../alpha/references/gone.md)\n");
    const { errors } = await checkSkills(root);
    expect(errors).toEqual(["Dead path in .agents/skills/beta/references/a.md: ../../alpha/references/gone.md"]);
});

test("reports a placeholder or brace path under a missing directory", async () => {
    const root = await fixture();
    await put(root, ".agents/skills/alpha/SKILL.md", skill("alpha", undefined, "`docs/missing/<topic>.md` and `apps/api/src/old/{a,b}.ts`\n"));
    const { errors } = await checkSkills(root);
    expect(errors).toContain("Dead path in .agents/skills/alpha/SKILL.md: docs/missing/<topic>.md");
    expect(errors).toContain("Dead path in .agents/skills/alpha/SKILL.md: apps/api/src/old/{a,b}.ts");
});

test("accepts a placeholder path under an existing directory", async () => {
    const root = await fixture();
    const body = "`docs/<topic>.md` `src/lib/<name>.ts` `references/*.md` `apps/api/src/lib/{a,b}.ts` `<module>/README.md`\n";
    await put(root, ".agents/skills/alpha/SKILL.md", skill("alpha", undefined, body));
    expect((await checkSkills(root)).errors).toEqual([]);
});

test("skips relative links in a template, but checks its repo paths", async () => {
    const root = await fixture();
    await put(root, ".agents/skills/alpha/templates/plan.md", "[readme](../modules/<module>/README.md) [x](../gone.md) `docs/gone/<topic>.md`\n");
    const { errors } = await checkSkills(root);
    expect(errors).toEqual(["Dead path in .agents/skills/alpha/templates/plan.md: docs/gone/<topic>.md"]);
});

test("skips placeholders, local-only files, URLs, and fenced code", async () => {
    const root = await fixture();
    await mkdir(join(root, "docs/plans"), { recursive: true });
    await mkdir(join(root, "docs/modules"), { recursive: true });
    await mkdir(join(root, "apps/api/src/modules/application"), { recursive: true });
    await mkdir(join(root, "apps/web/src/features"), { recursive: true });
    const body = [
        "`docs/plans/YYYY-MM-DD-<topic>.md` `apps/api/src/modules/application/<module>/` `apps/api/.../x.ts`",
        "`apps/web/src/features/*/` `docs/modules/{a,b}/` `apps/api/.env.test` `apps/api/dist/rpc.d.ts`",
        "[site](https://example.com/docs/x.md) `apps/web/node_modules/x/`",
        "```ts",
        "// apps/api/src/modules/application/suppliers/supplier.route.ts",
        "const path = `docs/missing.md`;",
        "```",
    ].join("\n");
    await put(root, ".agents/skills/alpha/SKILL.md", skill("alpha", undefined, body));
    expect((await checkSkills(root)).errors).toEqual([]);
});

test("resolves a Go package-relative path under internal and reports a missing one", async () => {
    const root = await fixture();
    await put(root, "apps/api/internal/platform/db/db.go", "package db\n");
    await put(root, ".agents/skills/alpha/SKILL.md", skill("alpha", undefined, "`internal/platform/db/db.go` and `internal/missing/x.go`.\n"));
    const { errors } = await checkSkills(root);
    expect(errors).toEqual(["Dead path in .agents/skills/alpha/SKILL.md: internal/missing/x.go"]);
});
