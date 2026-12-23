import { afterEach, beforeEach, expect, setSystemTime, test } from "bun:test";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, unlinkSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import {
    auditLessons,
    checkIdOrder,
    checkLessons,
    checkSummary,
    citesId,
    createLesson,
    FOLD_THRESHOLD,
    findRows,
    lostLessons,
    nextId,
    renderEntry,
} from "./lessons";

let dir: string;

beforeEach(() => {
    dir = mkdtempSync(join(tmpdir(), "lessons-"));
    writeFileSync(join(dir, "README.md"), "# Lessons\n\n## Index\n\n| ID | Date | Area | Rule | Keywords | Status |\n|---|---|---|---|---|---|\n");
});

afterEach(() => rmSync(dir, { recursive: true, force: true }));

const input = {
    slug: "quote-heredocs",
    title: "Quote the heredoc delimiter",
    area: "shell",
    source: "execution",
    keywords: ["heredoc", "backtick"],
    date: "2026-10-20",
    rule: "Quote the heredoc delimiter when the text holds backticks.",
};

test("nextId starts at L001 and follows the highest id", () => {
    expect(nextId([])).toBe("L001");
    expect(nextId(["L001", "L007", "L003"])).toBe("L008");
});

test("createLesson writes the file and one index row", () => {
    const id = createLesson(dir, input);

    expect(id).toBe("L001");
    const entry = readFileSync(join(dir, "L001-quote-heredocs.md"), "utf8");
    expect(entry).toContain("# L001 — Quote the heredoc delimiter");
    expect(entry).toContain("Area: shell");
    expect(entry).toContain("## Symptom");
    const index = readFileSync(join(dir, "README.md"), "utf8");
    expect(index).toContain("| L001 | 2026-10-20 | shell | Quote the heredoc delimiter when the text holds backticks. | heredoc, backtick | active |");
});

test("createLesson without a date stamps the local date, not the UTC date", () => {
    // 2026-12-23 17:49 UTC is 2026-12-24 00:49 in Asia/Jakarta (UTC+7): the dates differ.
    const savedTz = process.env.TZ;
    process.env.TZ = "Asia/Jakarta";
    setSystemTime(new Date("2026-12-23T17:49:00Z"));
    try {
        createLesson(dir, { ...input, date: undefined });

        const entry = readFileSync(join(dir, "L001-quote-heredocs.md"), "utf8");
        expect(entry).toContain("Date: 2026-12-24 ·");
        const index = readFileSync(join(dir, "README.md"), "utf8");
        expect(index).toContain("| L001 | 2026-12-24 | shell |");
    } finally {
        setSystemTime();
        // An unset TZ must stay unset: assigning undefined stores the string "undefined".
        if (savedTz === undefined) delete process.env.TZ;
        else process.env.TZ = savedTz;
    }
    expect(process.env.TZ).toBe(savedTz);
});

test("createLesson refuses an unknown area and a slug that is not kebab-case", () => {
    expect(() => createLesson(dir, { ...input, area: "misc" })).toThrow(/area/);
    expect(() => createLesson(dir, { ...input, slug: "Bad Slug" })).toThrow(/slug/);
});

test("a fresh entry fails the check until the TODO text is replaced", () => {
    createLesson(dir, input);

    const problems = checkLessons(dir).errors;

    expect(problems.some((p) => p.includes("TODO"))).toBe(true);
});

test("a completed entry passes the check", () => {
    createLesson(dir, input);
    const file = join(dir, "L001-quote-heredocs.md");
    writeFileSync(file, readFileSync(file, "utf8").replaceAll("TODO", "Done"));

    expect(checkLessons(dir).errors).toEqual([]);
});

test("the check finds an entry without an index row and a row without an entry", () => {
    createLesson(dir, input);
    const file = join(dir, "L001-quote-heredocs.md");
    writeFileSync(file, readFileSync(file, "utf8").replaceAll("TODO", "Done"));
    writeFileSync(join(dir, "L002-orphan.md"), readFileSync(file, "utf8").replace("L001", "L002"));
    const readme = join(dir, "README.md");
    writeFileSync(readme, readFileSync(readme, "utf8") + "| L009 | 2026-10-20 | shell | Ghost. | x | active |\n");

    const errors = checkLessons(dir).errors.join("\n");

    expect(errors).toContain("L002");
    expect(errors).toContain("L009");
});

test("a long sentence fails the check; a private path only warns", () => {
    createLesson(dir, input);
    const file = join(dir, "L001-quote-heredocs.md");
    const long = "word ".repeat(30).trim() + ".";
    writeFileSync(file, readFileSync(file, "utf8").replaceAll("TODO", `See /Users/someone/x. ${long}`));

    const result = checkLessons(dir);

    expect(result.errors.join("\n")).toContain("long sentence");
    expect(result.warnings.join("\n")).toContain("private path");
});

test("a rule over 20 words fails the check", () => {
    createLesson(dir, { ...input, rule: ("word ".repeat(21)).trim() + "." });
    const file = join(dir, "L001-quote-heredocs.md");
    writeFileSync(file, readFileSync(file, "utf8").replaceAll("TODO", "Done"));

    expect(checkLessons(dir).errors.join("\n")).toContain("rule has 21 words");
});

test("an index rule that differs from the entry rule fails the check", () => {
    createLesson(dir, input);
    const file = join(dir, "L001-quote-heredocs.md");
    writeFileSync(file, readFileSync(file, "utf8").replaceAll("TODO", "Done").replace(input.rule, "Another rule."));

    expect(checkLessons(dir).errors.join("\n")).toContain("index rule differs");
});

test("findRows matches any keyword in the row, ignoring case", () => {
    createLesson(dir, input);
    createLesson(dir, { ...input, slug: "second", title: "Second", keywords: ["prisma"], rule: "Run prisma generate after a schema change." });

    expect(findRows(dir, ["HEREDOC"]).map((r) => r.id)).toEqual(["L001"]);
    expect(findRows(dir, ["prisma", "backtick"]).map((r) => r.id)).toEqual(["L001", "L002"]);
    expect(findRows(dir, ["nothing"])).toEqual([]);
});

test("renderEntry keeps the five sections in order", () => {
    const text = renderEntry("L001", input);
    const heads = [...text.matchAll(/^## (.+)$/gm)].map((m) => m[1]);

    expect(heads).toEqual(["Symptom", "Cause", "Rule", "Guard", "Evidence"]);
});

function completed(id = "L001", slug = "quote-heredocs"): string {
    const file = join(dir, `${id}-${slug}.md`);
    writeFileSync(file, readFileSync(file, "utf8").replaceAll("TODO", "Done"));
    return file;
}

function foldL001(target: string): void {
    unlinkSync(join(dir, "L001-quote-heredocs.md"));
    const readme = join(dir, "README.md");
    writeFileSync(readme, readFileSync(readme, "utf8").replace("| active |", `| folded → ${target} |`));
}

test("a folded row needs no entry file and an existing destination", () => {
    createLesson(dir, input);
    completed();
    writeFileSync(join(dir, "SKILL.md"), "Quote the heredoc delimiter (L001).\n");
    foldL001("SKILL.md");

    expect(checkLessons(dir, dir).errors).toEqual([]);
});

test("the check summary counts index rows, so a fold keeps the lesson count (review r1 F1)", () => {
    createLesson(dir, input);
    completed();
    createLesson(dir, { ...input, slug: "second", title: "Second" });
    completed("L002", "second");
    writeFileSync(join(dir, "SKILL.md"), "Quote the heredoc delimiter (L001).\n");
    foldL001("SKILL.md");

    expect(checkSummary(dir)).toBe("lessons: ok (2 lessons: 1 active, 1 folded, 0 retired)");
});

test("citesId accepts the id as a whole token only", () => {
    for (const text of ["(L001)", "see L001, then", "rule L001.", "L001"]) expect(citesId(text, "L001")).toBe(true);
    for (const text of ["L0010", "L001a", "xL001", "L00"]) expect(citesId(text, "L001")).toBe(false);
});

test("a folded row fails when its destination does not cite the lesson id", () => {
    // An edit that drops the folded line leaves the index pointing at a file without the rule.
    createLesson(dir, input);
    completed();
    writeFileSync(join(dir, "SKILL.md"), "Quote the heredoc delimiter. See L0010.\n");
    foldL001("SKILL.md");

    expect(checkLessons(dir, dir).errors.join("\n")).toContain("L001: folded destination SKILL.md does not cite L001");
});

test("a folded row fails when its destination is gone or its entry file is left", () => {
    createLesson(dir, input);
    completed();
    foldL001("missing/SKILL.md");
    writeFileSync(join(dir, "L001-quote-heredocs.md"), "left over\n");

    const errors = checkLessons(dir, dir).errors.join("\n");

    expect(errors).toContain("folded destination missing/SKILL.md does not exist");
    expect(errors).toContain("folded, so delete its entry file");
});

test("a folded id is never given out again", () => {
    createLesson(dir, input);
    completed();
    writeFileSync(join(dir, "SKILL.md"), "x (L001)\n");
    foldL001("SKILL.md");

    expect(createLesson(dir, { ...input, slug: "next" })).toBe("L002");
});

test("find points a folded lesson to its destination row", () => {
    createLesson(dir, input);
    completed();
    writeFileSync(join(dir, "SKILL.md"), "x (L001)\n");
    foldL001("SKILL.md");

    expect(findRows(dir, ["heredoc"]).map((r) => r.status)).toEqual(["folded → SKILL.md"]);
});

test("the check does not warn at the threshold, and counts only active rows", () => {
    for (let i = 0; i < FOLD_THRESHOLD + 2; i++) {
        const id = createLesson(dir, { ...input, slug: `lesson-${i}` });
        completed(id, `lesson-${i}`);
    }
    writeFileSync(join(dir, "SKILL.md"), "x (L001)\n");
    const readme = join(dir, "README.md");
    unlinkSync(join(dir, "L001-lesson-0.md"));
    writeFileSync(
        readme,
        readFileSync(readme, "utf8")
            .replace(/(\| L001 \|.*)\| active \|/, "$1| folded → SKILL.md |")
            .replace(/(\| L002 \|.*)\| active \|/, "$1| retired |"),
    );

    const result = checkLessons(dir, dir);

    expect(result.errors).toEqual([]);
    expect(result.warnings).toEqual([]);
});

test("the check warns when active lessons pass the fold threshold", () => {
    for (let i = 0; i <= FOLD_THRESHOLD; i++) {
        const id = createLesson(dir, { ...input, slug: `lesson-${i}` });
        completed(id, `lesson-${i}`);
    }

    const result = checkLessons(dir, dir);

    expect(result.errors).toEqual([]);
    expect(result.warnings.join("\n")).toContain(`${FOLD_THRESHOLD + 1} active lessons`);
});

test("audit lists the guard and the skill files that cite each active lesson", () => {
    createLesson(dir, input);
    const file = completed();
    writeFileSync(file, readFileSync(file, "utf8").replace(/## Guard\n\n[^\n]*/, "## Guard\n\nA line in the shell skill."));
    mkdirSync(join(dir, ".agents", "skills", "shell"), { recursive: true });
    writeFileSync(join(dir, ".agents", "skills", "shell", "SKILL.md"), "Quote it (L001).\n");
    writeFileSync(join(dir, "AGENTS.md"), "No citation here, only L0010 and XL001.\n");

    const rows = auditLessons(dir, dir);

    expect(rows).toEqual([
        {
            id: "L001",
            area: "shell",
            rule: input.rule,
            guard: "A line in the shell skill.",
            citedIn: [join(".agents", "skills", "shell", "SKILL.md")],
        },
    ]);
});

test("checkIdOrder: a repeat or a row out of order fails; a missing id only warns", () => {
    expect(checkIdOrder(["L001", "L002", "L003"])).toEqual({ errors: [], warnings: [] });
    // Two branches both took L002: a merge keeps both rows.
    expect(checkIdOrder(["L001", "L002", "L002"]).errors[0]).toMatch(/L002: id appears 2 times/);
    // A row merged in out of order.
    expect(checkIdOrder(["L001", "L003", "L002"]).errors[0]).toMatch(/row 3 \(L002\) comes after L003/);
    // A lost row leaves a gap.
    const gap = checkIdOrder(["L001", "L003"]);
    expect(gap.errors).toEqual([]);
    expect(gap.warnings[0]).toMatch(/^L002: id missing from the index/);
});

test("createLesson refuses a slug that an entry already uses", () => {
    createLesson(dir, input);
    expect(() => createLesson(dir, { ...input, title: "Other" })).toThrow(/slug already used/);
});

test("the check fails when two entry files share one slug", () => {
    createLesson(dir, input);
    const first = readFileSync(join(dir, "L001-quote-heredocs.md"), "utf8");
    writeFileSync(join(dir, "L002-quote-heredocs.md"), first.replaceAll("L001", "L002"));
    const { errors } = checkLessons(dir);
    expect(errors.some((e) => e.includes('slug "quote-heredocs" is used by'))).toBe(true);
});

const row = (id: string, rule: string, status = "active", date = "2026-11-01") =>
    `| ${id} | ${date} | process | ${rule} | k | ${status} |\n`;

test("lostLessons finds a dropped lesson, also the last one; a renumbered lesson is kept", () => {
    const base = { index: row("L001", "Base rule."), files: ["L001-base.md"] };
    const ours = { index: base.index + row("L002", "Ours rule."), files: ["L001-base.md", "L002-ours.md"] };
    const theirs = {
        index: base.index + row("L002", "Theirs rule.") + row("L003", "Last rule."),
        files: ["L001-base.md", "L002-theirs.md", "L003-last.md"],
    };
    // Ours merged first; theirs renumbered to L003 and L004.
    const keptAll = {
        index: ours.index + row("L003", "Theirs rule.") + row("L004", "Last rule."),
        files: ["L001-base.md", "L002-ours.md", "L003-theirs.md", "L004-last.md"],
    };
    const droppedLast = { index: ours.index + row("L003", "Theirs rule."), files: ["L001-base.md", "L002-ours.md", "L003-theirs.md"] };
    expect(lostLessons(keptAll, ours, theirs, base)).toEqual([]);
    expect(lostLessons(droppedLast, ours, theirs, base)).toEqual(["theirs L003 is missing from the merge: L003-last.md"]);
    expect(lostLessons(ours, ours, theirs, base)).toEqual([
        "theirs L002 is missing from the merge: L002-theirs.md",
        "theirs L003 is missing from the merge: L003-last.md",
    ]);
});

test("lostLessons keys a folded lesson (no entry file) by its rule text, and keeps a one-side reword", () => {
    const folded = "folded → AGENTS.md";
    const base = { index: row("L001", "Old rule.", folded), files: [] };
    const reworded = { index: row("L001", "New rule.", folded), files: [] };
    expect(lostLessons(reworded, base, reworded, base)).toEqual([]);
    expect(lostLessons({ index: "", files: [] }, base, reworded, base)).toEqual([
        "ours L001 is missing from the merge: Old rule.",
        "theirs L001 is missing from the merge: New rule.",
    ]);
    // An id reused for another lesson (another date) is not a reword.
    const reused = { index: row("L001", "Other lesson.", folded, "2026-11-09"), files: [] };
    expect(lostLessons(reused, base, reused, base)).toEqual(["ours L001 is missing from the merge: Old rule."]);
});

test("lostLessons: one slug added on both sides is one lesson with one rule, two lessons with two rules", () => {
    const base = { index: "", files: [] };
    const ours = { index: row("L001", "Same rule."), files: ["L001-shared.md"] };
    const theirsSame = { index: row("L001", "Same rule."), files: ["L001-shared.md"] };
    // Identical lesson on both sides: the merge keeps one entry.
    expect(lostLessons(ours, ours, theirsSame, base)).toEqual([]);
    const theirsOther = { index: row("L001", "Other rule."), files: ["L001-shared.md"] };
    // Two lessons: the second one is renumbered and gets a new slug.
    const renamed = { index: row("L001", "Same rule.") + row("L002", "Other rule."), files: ["L001-shared.md", "L002-shared-other.md"] };
    expect(lostLessons(renamed, ours, theirsOther, base)).toEqual([]);
    expect(lostLessons(ours, ours, theirsOther, base)).toEqual(["theirs L001 is missing from the merge: L001-shared.md"]);
});

test("lostLessons keeps a lesson that the other side folded (entry file deleted, row kept)", () => {
    const base = { index: row("L001", "A rule."), files: ["L001-a.md"] };
    const folded = { index: row("L001", "A rule.", "folded → AGENTS.md"), files: [] };
    expect(lostLessons(folded, base, folded, base)).toEqual([]);
    expect(lostLessons({ index: "", files: [] }, base, folded, base)).toEqual([
        "ours L001 is missing from the merge: L001-a.md",
        "theirs L001 is missing from the merge: A rule.",
    ]);
});

test("merge-check fails closed when a parent cannot be read", () => {
    const script = join(import.meta.dir, "lessons.ts");
    const repoRoot = join(import.meta.dir, "..", "..", "..", "..");
    const run = Bun.spawnSync(["bun", script, "merge-check", "no-such-ref-for-merge-check"], {
        cwd: repoRoot,
        stdout: "pipe",
        stderr: "pipe",
    });
    expect(run.exitCode).not.toBe(0);
    expect(run.stderr.toString()).toMatch(/cannot read docs\/lessons at|no merge base of HEAD/);
});
