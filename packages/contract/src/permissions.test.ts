import { describe, expect, test } from "bun:test";
import { join } from "node:path";
import { loadCatalog, renderPermissionsTs } from "../scripts/lib.ts";
import { getAllPermissionKeys, getAllPermissions } from "@hris/shared/rbac/permissions";
import { PERMISSION_LEVELS } from "@hris/shared/rbac/permission-levels";
import { PERMISSION_PREREQUISITES } from "@hris/shared/rbac/permission-dependencies";
import { PERMISSION_KEYS, PERMISSION_CATALOG } from "./permissions.gen.ts";

const ROOT = join(import.meta.dir, "..");

describe("permission catalog", async () => {
  const catalog = await loadCatalog(join(ROOT, "permissions.yaml"));

  test("the generator output equals the committed permissions.gen.ts", async () => {
    const committed = await Bun.file(join(import.meta.dir, "permissions.gen.ts")).text();
    expect(renderPermissionsTs(catalog)).toBe(committed);
  });

  test("the generated keys are the same set as today's @hris/shared registry", () => {
    expect([...PERMISSION_KEYS].sort()).toEqual([...getAllPermissionKeys()].sort());
  });

  test("the keys have no duplicate", () => {
    const keys = catalog.map((entry) => entry.key);
    expect(new Set(keys).size).toBe(keys.length);
  });

  test("group, description, level, and prerequisites match today's registry", () => {
    const today = new Map(getAllPermissions().map((item) => [item.key, item]));
    for (const entry of PERMISSION_CATALOG) {
      const item = today.get(entry.key);
      expect(item, entry.key).toBeDefined();
      expect(entry.group, entry.key).toBe(item!.module);
      expect(entry.description, entry.key).toBe(item!.description);
      expect<string>(entry.level, entry.key).toBe((PERMISSION_LEVELS as Record<string, string>)[entry.key]!);
      expect<string[]>([...entry.dependsOn], entry.key).toEqual([
        ...((PERMISSION_PREREQUISITES as Record<string, readonly string[]>)[entry.key] ?? []),
      ]);
    }
  });

  test("every prerequisite is a catalog key", () => {
    const keys = new Set(catalog.map((entry) => entry.key));
    for (const entry of catalog) {
      for (const needed of entry.depends_on) expect(keys.has(needed), `${entry.key} -> ${needed}`).toBe(true);
    }
  });
});
