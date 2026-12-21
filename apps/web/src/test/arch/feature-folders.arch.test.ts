import { test, expect } from "vitest";
import { mkdirSync, mkdtempSync, readdirSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, relative } from "node:path";

// FA01b — no `shared/` folder under `src/features`. A helper lives at the root of its feature or in
// the one sub-feature that uses it. The baseline holds the folders that exist today. It only shrinks:
// a folder that is gone but still listed fails the test, and so does a new `shared/` folder.
const SHARED_FOLDER_BASELINE: readonly string[] = [];

const findSharedFolders = (root: string, base: string): string[] => {
    const found: string[] = [];
    const walk = (dir: string): void => {
        for (const entry of readdirSync(dir, { withFileTypes: true })) {
            if (!entry.isDirectory()) continue;
            const full = join(dir, entry.name);
            if (entry.name === "shared") found.push(relative(base, full));
            walk(full);
        }
    };
    walk(root);
    return found.sort();
};

test("FA01b: no shared/ folder under src/features beyond the baseline, and no stale baseline entry", () => {
    const found = findSharedFolders(join(process.cwd(), "src/features"), process.cwd());
    expect(found).toEqual([...SHARED_FOLDER_BASELINE].sort());
});

test("FA01b: the finder reports a shared/ folder at any depth and ignores other names", () => {
    const base = mkdtempSync(join(tmpdir(), "fa01b-"));
    try {
        mkdirSync(join(base, "src/features/a/shared"), { recursive: true });
        mkdirSync(join(base, "src/features/b/c/shared/deep"), { recursive: true });
        mkdirSync(join(base, "src/features/b/c/sharedish"), { recursive: true });
        expect(findSharedFolders(join(base, "src/features"), base)).toEqual([
            "src/features/a/shared",
            "src/features/b/c/shared",
        ]);
    } finally {
        rmSync(base, { recursive: true, force: true });
    }
});
