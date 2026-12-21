import { describe, expect, test } from "bun:test";
import { join } from "node:path";
import { readSpec, listOperations, loadCatalog } from "../scripts/lib.ts";

const ROOT = join(import.meta.dir, "..");
const MODULES = ["auth", "activity-log", "master", "me", "rbac", "user"];

describe("bundled OpenAPI spec", async () => {
  const spec = await readSpec(join(ROOT, "openapi.bundled.yaml"));
  const operations = listOperations(spec);
  const catalog = await loadCatalog(join(ROOT, "permissions.yaml"));
  const keys = new Set(catalog.map((entry) => entry.key));

  test("has operations", () => {
    expect(operations.length).toBeGreaterThan(0);
  });

  test("every operation has an operationId, and the ids are unique", () => {
    const ids = operations.map((op) => op.operationId);
    expect(ids.filter((id) => !id)).toEqual([]);
    expect(new Set(ids).size).toBe(ids.length);
  });

  test("every operation has exactly one tag, and the tag is its module", () => {
    for (const op of operations) {
      expect(op.tags, `${op.method} ${op.path}`).toHaveLength(1);
      expect(MODULES, `${op.method} ${op.path}`).toContain(op.tags[0]!);
    }
  });

  test("every operation has an x-permission: a catalog key, a list of catalog keys, or '-'", () => {
    for (const op of operations) {
      const label = `${op.method} ${op.path}`;
      const permission = op.permission;
      expect(permission, label).toBeDefined();
      if (permission === "-") continue;
      const list = Array.isArray(permission) ? permission : [permission];
      expect(list.length, label).toBeGreaterThan(0);
      for (const key of list) expect(keys.has(String(key)), `${label}: ${String(key)}`).toBe(true);
    }
  });

  test("every operation documents the 401 response, except the public ones", () => {
    for (const op of operations) {
      if (op.security.length === 0) continue;
      expect(Object.keys(op.responses), `${op.method} ${op.path}`).toContain("401");
    }
  });

  test("the success envelope, the error body, and the paged list are defined once", () => {
    const schemas = Object.keys(spec.components?.schemas ?? {});
    expect(schemas).toContain("ErrorBody");
    expect(schemas).toContain("SuccessEnvelope");
    expect(schemas).toContain("PagedMeta");
  });
});
