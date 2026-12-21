import { existsSync } from "node:fs";
import { expect, test } from "bun:test";
import { checkModuleFolders, findModuleFolders } from "./module-folders.js";
import { INTERNAL_BASELINE, SHARED_BASELINE } from "./module-folders.baseline.js";

// N1 folders (A01, BR14): no `shared/` folder under src/modules, and no `internal/` folder that is not in the
// baseline. Fixture trees under fixtures/module-folders/ stand for the temporary folders of AC22.
const FIXTURES = "src/test/arch/fixtures/module-folders";
const internalEntry = (folder: string) => ({ folder, doc: "docs/modules/rbac/README.md" });

test("N1 folders: a new shared/ folder fails and names the folder (AC22)", () => {
    const folders = findModuleFolders(`${FIXTURES}/new-shared`);

    expect(folders).toEqual([{ folder: "item/shared", kind: "shared" }]);
    expect(checkModuleFolders(folders, [], []).violations).toEqual([
        "[N1] shared/ folder is not allowed (move its files to the owner as .service.ts or .utils.ts): item/shared",
    ]);
});

test("N1 folders: a new internal/ folder fails and names the folder (AC22)", () => {
    const folders = findModuleFolders(`${FIXTURES}/new-internal`);

    expect(checkModuleFolders(folders, [], []).violations).toEqual([
        "[N1] new internal/ folder needs a baseline entry with a recorded decision doc: item/internal",
    ]);
});

test("N1 folders: an existing internal/ folder passes (AC22)", () => {
    const folders = findModuleFolders(`${FIXTURES}/existing-internal`);

    expect(checkModuleFolders(folders, [], [internalEntry("purchase/internal")]).violations).toEqual([]);
});

test("N1 folders: a clean tree passes", () => {
    expect(checkModuleFolders(findModuleFolders(`${FIXTURES}/clean`), [], []).violations).toEqual([]);
});

test("N1 folders: a baseline entry without a folder is stale and fails", () => {
    const folders = findModuleFolders(`${FIXTURES}/clean`);

    expect(checkModuleFolders(folders, [{ folder: "item/shared", removedBy: "T14" }], [internalEntry("purchase/internal")]).violations).toEqual([
        "[N1] stale shared/ baseline entry (folder is gone; delete the entry): item/shared",
        "[N1] stale internal/ baseline entry (folder is gone; delete the entry): purchase/internal",
    ]);
});

test("N1 folders: an internal/ baseline entry without a doc fails", () => {
    const folders = findModuleFolders(`${FIXTURES}/existing-internal`);

    expect(checkModuleFolders(folders, [], [{ folder: "purchase/internal", doc: "" }]).violations).toEqual([
        "[N1] internal/ baseline entry names no decision doc: purchase/internal",
    ]);
    expect(checkModuleFolders(folders, [], [{ folder: "purchase/internal", doc: "docs/modules/purchase/missing.md" }]).violations).toEqual([
        "[N1] internal/ baseline entry names a doc that does not exist (docs/modules/purchase/missing.md): purchase/internal",
    ]);
});

// The real gate: the folders under src/modules/application today.
test("N1 folders: src/modules has no unlisted shared/ or internal/ folder and no stale baseline entry", () => {
    const folders = findModuleFolders("src/modules/application");

    expect(checkModuleFolders(folders, SHARED_BASELINE, INTERNAL_BASELINE).violations).toEqual([]);
});

test("N1 folders: the baselines hold no shared/ and no internal/ folder", () => {
    expect(SHARED_BASELINE).toEqual([]);
    expect(INTERNAL_BASELINE).toHaveLength(0);
    for (const entry of INTERNAL_BASELINE) expect(existsSync(`../../${entry.doc}`)).toBe(true);
});

test("N1 folders: the fixture trees are outside the real scan root", () => {
    const real = findModuleFolders("src/modules/application").map((entry) => entry.folder);

    expect(real.filter((folder) => folder.includes("fixtures"))).toEqual([]);
    expect(FIXTURES.startsWith("src/modules/")).toBe(false);
});
