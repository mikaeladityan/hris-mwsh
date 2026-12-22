import { test, expect } from "bun:test";
import { checkModuleParity, discoverGoModules, discoverSpecTags, type FEEntry } from "../parity/module-parity.ts";
import { join } from "node:path";

const tags = ["auth", "activity-log", "user"];
const modules = ["activitylog", "auth", "user"];
const feEntry = (leaf: string, kind: "route" | "feature" = "feature"): FEEntry => ({
  kind,
  display: `${kind === "route" ? "(application)" : "features"}/${leaf}`,
  moduleRelPath: leaf,
  leaf,
});

test("a spec tag and a Go folder pair by normalized name (activity-log = activitylog)", () => {
  expect(checkModuleParity(tags, modules, [])).toEqual([]);
});

test("a spec tag without a Go module folder is reported", () => {
  expect(checkModuleParity([...tags, "payroll"], modules, [])).toEqual([{ kind: "tag-without-module", tag: "payroll" }]);
});

test("a Go module folder without a spec tag is reported", () => {
  expect(checkModuleParity(tags, [...modules, "payroll"], [])).toEqual([{ kind: "module-without-tag", module: "payroll" }]);
});

test("a web entry without a spec tag is an orphan; a matching one is clean", () => {
  expect(checkModuleParity(tags, modules, [feEntry("legacy-report"), feEntry("activity-log")])).toEqual([
    { kind: "orphan", fe: "features/legacy-report" },
  ]);
});

test("the allowlist skips an exact display match; other entries still warn", () => {
  const fe = [feEntry("settings", "route"), feEntry("legacy-report", "route")];
  expect(checkModuleParity(tags, modules, fe, ["(application)/settings"])).toEqual([
    { kind: "orphan", fe: "(application)/legacy-report" },
  ]);
});

test("discoverSpecTags reads the tag names of a parsed spec", () => {
  expect(discoverSpecTags({ tags: [{ name: "auth" }, { name: "me", description: "x" }] })).toEqual(["auth", "me"]);
  expect(discoverSpecTags({})).toEqual([]);
});

test("discoverGoModules lists the folders of internal/modules and ignores files", () => {
  const found = discoverGoModules(join(import.meta.dir, "..", "..", "apps/api/internal/modules"));
  // Presence, not an exact list: a new module must not break this test.
  for (const known of ["activitylog", "auth", "calendar", "employee", "master", "me", "organization", "privacynotice", "rbac", "settings", "user"]) {
    expect(found).toContain(known);
  }
  expect(found).toEqual([...found].sort());
  expect(found.every((name) => !name.includes("."))).toBe(true);
});
