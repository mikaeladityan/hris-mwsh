import { afterAll, describe, expect, test } from "bun:test";
import { existsSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";

import {
    APPROVAL_LABEL,
    GOLDEN_DIR,
    MAX_SET_BYTES,
    checkGoldenChanges,
    collectGoldenSets,
    parseLabels,
    type GoldenSnapshot,
} from "../check-golden-fixtures";

const SET = `${GOLDEN_DIR}/model-safety-stock.json`;

const goldenCase = (id: string, overrides: Record<string, unknown> = {}) => ({
    id,
    expected: { safetyStockQuantity: { value: 20.63, precision: 2 } },
    approved_by: "Business owner",
    approved_on: "2026-11-26",
    change_reason: "First approval",
    ...overrides,
});

const snapshot = (cases: unknown[] | null): GoldenSnapshot => ({ [SET]: cases === null ? null : { cases } });

describe("checkGoldenChanges", () => {
    test("a new case with a reason and a date passes", () => {
        const errors = checkGoldenChanges({}, snapshot([goldenCase("MSS-AC5")]), null);

        expect(errors).toEqual([]);
    });

    test("a new case with an empty change reason fails (BR15a)", () => {
        const errors = checkGoldenChanges({}, snapshot([goldenCase("MSS-AC5", { change_reason: "" })]), null);

        expect(errors.join("\n")).toContain("MSS-AC5");
        expect(errors.join("\n")).toContain("change_reason");
    });

    test("a changed value that keeps the old approval fails and names the case (AC20)", () => {
        const base = snapshot([goldenCase("MSS-AC5")]);
        const head = snapshot([goldenCase("MSS-AC5", { expected: { safetyStockQuantity: { value: 20.62, precision: 2 } } })]);

        const errors = checkGoldenChanges(base, head, null);

        expect(errors.join("\n")).toContain("MSS-AC5");
        expect(errors.join("\n")).toContain("approved_on");
    });

    test("a changed value with a new reason and a new date passes (AC20)", () => {
        const base = snapshot([goldenCase("MSS-AC5")]);
        const head = snapshot([goldenCase("MSS-AC5", {
            expected: { safetyStockQuantity: { value: 20.62, precision: 2 } },
            change_reason: "BR8 changed by the business owner",
            approved_on: "2026-12-01",
        })]);

        expect(checkGoldenChanges(base, head, null)).toEqual([]);
    });

    test("a changed case with a new date but the same reason fails", () => {
        const base = snapshot([goldenCase("MSS-AC5")]);
        const head = snapshot([goldenCase("MSS-AC5", { approved_on: "2026-12-01", expected: {} })]);

        expect(checkGoldenChanges(base, head, null).join("\n")).toContain("change_reason");
    });

    test("an unchanged case passes even when its key order differs", () => {
        const base = snapshot([goldenCase("MSS-AC5")]);
        const { id, ...rest } = goldenCase("MSS-AC5");
        const head = snapshot([{ ...rest, id }]);

        expect(checkGoldenChanges(base, head, null)).toEqual([]);
    });

    test("a removed case fails and names it (AC23)", () => {
        const base = snapshot([goldenCase("MSS-AC4"), goldenCase("MSS-AC5")]);
        const head = snapshot([goldenCase("MSS-AC4")]);

        const errors = checkGoldenChanges(base, head, null);

        expect(errors.join("\n")).toContain("MSS-AC5");
        expect(errors.join("\n")).toContain("removed");
    });

    test("a removed set fails for each of its cases", () => {
        const errors = checkGoldenChanges(snapshot([goldenCase("MSS-AC5")]), snapshot(null), null);

        expect(errors.join("\n")).toContain("MSS-AC5");
    });

    test("a retired case with a reason and a new date passes (AC23)", () => {
        const base = snapshot([goldenCase("MSS-AC5")]);
        const head = snapshot([goldenCase("MSS-AC5", {
            retired: { reason: "BR8 replaced", approved_on: "2026-12-01" },
            change_reason: "Retired with BR8",
            approved_on: "2026-12-01",
        })]);

        expect(checkGoldenChanges(base, head, null)).toEqual([]);
    });

    test("a golden change without the approval label fails when labels are given (AC16)", () => {
        const errors = checkGoldenChanges({}, snapshot([goldenCase("MSS-AC5")]), ["bug"]);

        expect(errors.join("\n")).toContain(APPROVAL_LABEL);
    });

    test("a golden change with the approval label passes (AC16)", () => {
        expect(checkGoldenChanges({}, snapshot([goldenCase("MSS-AC5")]), [APPROVAL_LABEL])).toEqual([]);
    });

    test("a changed runner or set metadata without a case change still needs the label (review F1)", () => {
        const same = snapshot([goldenCase("MSS-AC5")]);

        const errors = checkGoldenChanges(same, same, ["bug"], [`${GOLDEN_DIR}/model-safety-stock.golden.test.ts`]);

        expect(errors.join("\n")).toContain(APPROVAL_LABEL);
    });

    test("no golden change needs no label (AC16)", () => {
        const same = snapshot([goldenCase("MSS-AC5")]);

        expect(checkGoldenChanges(same, same, [])).toEqual([]);
    });
});

describe("parseLabels", () => {
    test("reads a JSON array of names as data", () => {
        expect(parseLabels(`["${APPROVAL_LABEL}", "x'; touch /tmp/pwn; '"]`)).toEqual([APPROVAL_LABEL, "x'; touch /tmp/pwn; '"]);
    });

    test("refuses a value that is not a JSON array of strings", () => {
        expect(() => parseLabels("golden-fixture-approved")).toThrow();
        expect(() => parseLabels("[1]")).toThrow();
    });
});

describe("git integration", () => {
    const repo = mkdtempSync(join(tmpdir(), "check-golden-"));
    const script = join(import.meta.dir, "..", "check-golden-fixtures.ts");
    afterAll(() => rmSync(repo, { recursive: true, force: true }));

    const git = (...args: string[]) => {
        const run = Bun.spawnSync(["git", ...args], { cwd: repo, stdout: "pipe", stderr: "pipe" });
        if (run.exitCode !== 0) throw new Error(run.stderr.toString());
        return run.stdout.toString().trim();
    };
    const write = (path: string, content: string) => {
        mkdirSync(dirname(join(repo, path)), { recursive: true });
        writeFileSync(join(repo, path), content);
    };

    git("init", "-q");
    git("config", "user.email", "test@example.com");
    git("config", "user.name", "Test");
    write("README.md", "x\n");
    git("add", ".");
    git("commit", "-q", "-m", "base");
    const base = git("rev-parse", "HEAD");
    write(SET, JSON.stringify({ cases: [goldenCase("MSS-AC5")] }));
    write(`${GOLDEN_DIR}/model-safety-stock.golden.test.ts`, "// runner\n");
    git("add", ".");
    git("commit", "-q", "-m", "add golden");
    const head = git("rev-parse", "HEAD");

    test("collects the golden sets and the changed golden paths of base and head", () => {
        const sets = collectGoldenSets(base, head, repo);

        expect(sets.base).toEqual({});
        expect(Object.keys(sets.head)).toEqual([SET]);
        expect(sets.changedPaths.sort()).toEqual([`${GOLDEN_DIR}/model-safety-stock.golden.test.ts`, SET]);
    });

    test("a golden set above the size limit fails before parsing (review F4)", () => {
        write(`${GOLDEN_DIR}/huge.json`, `{"cases":[],"pad":"${"x".repeat(MAX_SET_BYTES)}"}`);
        git("add", ".");
        git("commit", "-q", "-m", "huge set");
        const huge = git("rev-parse", "HEAD");

        expect(() => collectGoldenSets(base, huge, repo)).toThrow("size limit");
        git("reset", "-q", "--hard", head);
    });

    test("a hostile label from the environment is data: no shell runs and the check fails", () => {
        const marker = join(repo, "pwn");
        const run = Bun.spawnSync(["bun", script, "--base", base, "--head", head, "--labels-env", "PR_LABELS"], {
            cwd: repo,
            env: { ...process.env, PR_LABELS: JSON.stringify([`x'; touch ${marker}; '`]) },
            stdout: "pipe",
            stderr: "pipe",
        });

        expect(run.exitCode).toBe(1);
        expect(run.stderr.toString()).toContain(APPROVAL_LABEL);
        expect(existsSync(marker)).toBe(false);
    });

    test("the approval label from the environment passes", () => {
        const run = Bun.spawnSync(["bun", script, "--base", base, "--head", head, "--labels-env", "PR_LABELS"], {
            cwd: repo,
            env: { ...process.env, PR_LABELS: JSON.stringify([APPROVAL_LABEL]) },
            stdout: "pipe",
            stderr: "pipe",
        });

        expect(run.exitCode).toBe(0);
    });
});
