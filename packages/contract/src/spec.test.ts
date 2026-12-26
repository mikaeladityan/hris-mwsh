import { describe, expect, test } from "bun:test";
import { join } from "node:path";
import { readSpec, listOperations, loadCatalog } from "../scripts/lib.ts";

const ROOT = join(import.meta.dir, "..");
const MODULES = ["auth", "activity-log", "master", "me", "rbac", "settings", "user", "employee", "organization", "announcement", "calendar", "privacy-notice", "schedule", "attendance", "permohonan", "leave", "overtime"];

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

  test("x-permission-also is a catalog key on an operation that has an x-permission key", () => {
    for (const op of operations) {
      if (op.permissionAlso === undefined) continue;
      const label = `${op.method} ${op.path}`;
      expect(typeof op.permissionAlso, label).toBe("string");
      expect(keys.has(op.permissionAlso), `${label}: ${op.permissionAlso}`).toBe(true);
      expect(op.permission, label).not.toBe("-");
    }
  });

  test("every operation documents the 401 response, except the public ones", () => {
    for (const op of operations) {
      if (op.security.length === 0) continue;
      expect(Object.keys(op.responses), `${op.method} ${op.path}`).toContain("401");
    }
  });

  // The global middleware of apps/api/internal/app/app.go answers these statuses before or around every
  // route, so each operation lists them. A `default` response is not allowed: it would pass any status.
  // BFFCredential 401 (bff.go:44), Sanitize 400 on a query value (sanitizer.go:30-34), RateLimit 429
  // (limits.go:165), Timeout 504 (errors.go:107-110), an unmapped error or a Redis failure 500 (errors.go:111-114).
  const EVERY_OPERATION = ["400", "401", "429", "500", "504"];
  // DefaultBodyLimit 413 (limits.go:190-205): the write methods carry a body.
  // Sanitize 415 (sanitizer.go:38-41): POST, PUT, and PATCH only; DELETE is not checked.
  const WRITE_METHODS = ["POST", "PUT", "PATCH", "DELETE"];
  const CONTENT_TYPE_METHODS = ["POST", "PUT", "PATCH"];

  test("every operation lists the global error statuses of the middleware", () => {
    for (const op of operations) {
      const listed = Object.keys(op.responses);
      for (const status of EVERY_OPERATION) expect(listed, `${op.method} ${op.path}`).toContain(status);
      if (WRITE_METHODS.includes(op.method)) expect(listed, `${op.method} ${op.path}`).toContain("413");
      if (CONTENT_TYPE_METHODS.includes(op.method)) expect(listed, `${op.method} ${op.path}`).toContain("415");
    }
  });

  test("no operation uses a default response", () => {
    for (const op of operations) expect(Object.keys(op.responses), `${op.method} ${op.path}`).not.toContain("default");
  });

  test("the success envelope, the error body, and the paged list are defined once", () => {
    const schemas = Object.keys(spec.components?.schemas ?? {});
    expect(schemas).toContain("ErrorBody");
    expect(schemas).toContain("SuccessEnvelope");
    expect(schemas).toContain("PagedMeta");
  });
});
