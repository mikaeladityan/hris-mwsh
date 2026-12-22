import { describe, expect, test } from "bun:test";
import { join } from "node:path";
import { loadCatalog, renderPermissionsTs } from "../scripts/lib.ts";
import { PERMISSION_KEYS, PERMISSION_CATALOG } from "./permissions.gen.ts";

const ROOT = join(import.meta.dir, "..");

describe("permission catalog", async () => {
  const catalog = await loadCatalog(join(ROOT, "permissions.yaml"));

  test("the generator output equals the committed permissions.gen.ts", async () => {
    const committed = await Bun.file(join(import.meta.dir, "permissions.gen.ts")).text();
    expect(renderPermissionsTs(catalog)).toBe(committed);
  });

  test("the generated keys and entries are those of the catalog file", () => {
    const fileKeys: string[] = catalog.map((entry) => entry.key);
    const generatedKeys: string[] = [...PERMISSION_KEYS];
    const generatedEntryKeys: string[] = PERMISSION_CATALOG.map((entry) => entry.key);
    expect(generatedKeys).toEqual(fileKeys);
    expect(generatedEntryKeys).toEqual(fileKeys);
  });

  test("the keys have no duplicate", () => {
    const keys = catalog.map((entry) => entry.key);
    expect(new Set(keys).size).toBe(keys.length);
  });

  test("every entry has a group, a description, and a level of view, manage, or full", () => {
    for (const entry of catalog) {
      expect(entry.group, entry.key).toBeTruthy();
      expect(entry.description, entry.key).toBeTruthy();
      expect(["view", "manage", "full"], entry.key).toContain(entry.level);
    }
  });

  test("the prerequisites have no self reference and no cycle", () => {
    const needs = new Map(catalog.map((entry) => [entry.key, entry.depends_on]));
    const visiting = new Set<string>();
    const done = new Set<string>();
    const visit = (key: string): void => {
      expect(visiting.has(key), `cycle at ${key}`).toBe(false);
      if (done.has(key)) return;
      visiting.add(key);
      for (const needed of needs.get(key) ?? []) visit(needed);
      visiting.delete(key);
      done.add(key);
    };
    for (const key of needs.keys()) visit(key);
  });

  test("the role permissions array limit equals the catalog size", async () => {
    // `RequestRolePermission.permissions` is `maxItems` = the number of catalog keys, so a role may hold every key.
    const rbac = Bun.YAML.parse(await Bun.file(join(ROOT, "openapi", "components", "rbac.yaml")).text()) as {
      RequestRolePermission: { properties: { permissions: { maxItems: number } } };
    };
    expect(rbac.RequestRolePermission.properties.permissions.maxItems).toBe(catalog.length);
  });

  test("every prerequisite is a catalog key", () => {
    const keys = new Set(catalog.map((entry) => entry.key));
    for (const entry of catalog) {
      for (const needed of entry.depends_on) expect(keys.has(needed), `${entry.key} -> ${needed}`).toBe(true);
    }
  });
});
