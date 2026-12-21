import { test, expect } from "bun:test";
import { checkModuleParity, type BEModule, type FEEntry } from "../parity/module-parity.ts";

const be: BEModule[] = [
  { relPath: "master/exchange-rate", leaf: "exchange-rate" },
  { relPath: "inventory/fg", leaf: "fg" },
  { relPath: "auth", leaf: "auth" },
];

test("orphan: FE leaf not present in BE", () => {
  const fe: FEEntry[] = [{ kind: "route", display: "(application)/bom", moduleRelPath: "bom", leaf: "bom" }];
  const w = checkModuleParity(be, fe);
  expect(w).toEqual([{ kind: "orphan", fe: "(application)/bom" }]);
});

test("path-mismatch: FE leaf exists in BE but path does not mirror", () => {
  const fe: FEEntry[] = [{ kind: "feature", display: "features/exchange-rate", moduleRelPath: "exchange-rate", leaf: "exchange-rate" }];
  const w = checkModuleParity(be, fe);
  expect(w).toEqual([{
    kind: "path",
    fe: "features/exchange-rate",
    target: "features/master/exchange-rate",
    beRel: "application/master/exchange-rate",
  }]);
});

test("match: FE path mirrors BE => no warning", () => {
  const fe: FEEntry[] = [{ kind: "feature", display: "features/inventory/fg", moduleRelPath: "inventory/fg", leaf: "fg" }];
  expect(checkModuleParity(be, fe)).toEqual([]);
});

test("allowlist: exact display match is skipped; others still warn", () => {
  const fe: FEEntry[] = [
    { kind: "route", display: "(application)/settings", moduleRelPath: "settings", leaf: "settings" },
    { kind: "route", display: "(application)/bom", moduleRelPath: "bom", leaf: "bom" },
  ];
  const w = checkModuleParity(be, fe, ["(application)/settings"]);
  expect(w).toEqual([{ kind: "orphan", fe: "(application)/bom" }]);
});

import { discoverBEModules, discoverFEEntries } from "../parity/module-parity.ts";
import { mkdirSync, writeFileSync, rmSync } from "node:fs";
import { join } from "node:path";

test("discoverBEModules finds dirs with a *.route.ts", () => {
  const root = join(import.meta.dir, "fixtures", "api-modules");
  rmSync(root, { recursive: true, force: true });
  mkdirSync(join(root, "application", "master", "unit"), { recursive: true });
  writeFileSync(join(root, "application", "master", "unit", "unit.route.ts"), "export default {};");
  mkdirSync(join(root, "auth"), { recursive: true });
  writeFileSync(join(root, "auth", "auth.route.ts"), "export default {};");
  const mods = discoverBEModules(root);
  expect(mods.find((m) => m.relPath === "master/unit")).toBeTruthy();
  expect(mods.find((m) => m.relPath === "auth")).toBeTruthy();
  rmSync(root, { recursive: true, force: true });
});
