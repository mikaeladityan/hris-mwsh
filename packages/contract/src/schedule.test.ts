import { describe, expect, test } from "bun:test";
import { join } from "node:path";
import { listOperations, loadCatalog, readSpec } from "../scripts/lib.ts";

const ROOT = join(import.meta.dir, "..");

// The five keys of N4 with the levels and the dependencies of docs/modules/schedule/api.md → Permission keys.
const SCHEDULE_KEYS = [
  { key: "schedule:read", level: "view" as const, depends_on: [] as string[] },
  { key: "schedule:manage", level: "manage" as const, depends_on: ["schedule:read"] },
  { key: "schedule:roster:manage", level: "manage" as const, depends_on: ["schedule:read"] },
  { key: "schedule:roster:approve", level: "full" as const, depends_on: ["schedule:read"] },
  { key: "schedule:roster:lock", level: "full" as const, depends_on: ["schedule:read"] },
];

describe("schedule permission catalog (AC45, BR25)", async () => {
  const catalog = await loadCatalog(join(ROOT, "permissions.yaml"));

  test("the catalog holds each of the five keys once, in the group schedule, with its level and dependencies", () => {
    const scheduleKeys = catalog.filter((entry) => entry.key.startsWith("schedule:"));
    expect(scheduleKeys.map((entry) => entry.key).sort()).toEqual(SCHEDULE_KEYS.map((entry) => entry.key).sort());
    for (const expected of SCHEDULE_KEYS) {
      const entry = catalog.filter((candidate) => candidate.key === expected.key);
      expect(entry, expected.key).toHaveLength(1);
      expect(entry[0]!.group, expected.key).toBe("schedule");
      expect(entry[0]!.level, expected.key).toBe(expected.level);
      expect(entry[0]!.depends_on, expected.key).toEqual(expected.depends_on);
      expect(entry[0]!.description.length, expected.key).toBeGreaterThan(0);
    }
  });
});

describe("schedule paths in the bundled spec", async () => {
  const spec = await readSpec(join(ROOT, "openapi.bundled.yaml"));
  const operations = listOperations(spec);
  const schedule = operations.filter((op) => op.path.startsWith("/api/app/schedule/"));

  test("a roster entry has no PATCH and no DELETE route (AC26, AB6)", () => {
    expect(schedule.length).toBeGreaterThan(0);
    const entryRoutes = schedule.filter((op) => /\/rosters\/\{[^}]+\}\/entries(\/|$)/.test(op.path));
    expect(entryRoutes.map((op) => `${op.method} ${op.path}`)).toEqual(["PUT /api/app/schedule/rosters/{id}/entries"]);
    for (const op of schedule) {
      if (op.path.includes("/rosters")) {
        expect(["PATCH", "DELETE"], `${op.method} ${op.path}`).not.toContain(op.method);
      }
    }
  });

  test("a pattern version has no DELETE route (BR2)", () => {
    const versionRoutes = schedule.filter((op) => op.path.includes("/versions"));
    expect(versionRoutes.length).toBeGreaterThan(0);
    for (const op of versionRoutes) expect(op.method, `${op.method} ${op.path}`).not.toBe("DELETE");
  });

  test("every schedule operation names a schedule key, or none for the lookups it allows", () => {
    for (const op of schedule) {
      expect(typeof op.permission, `${op.method} ${op.path}`).toBe("string");
      if (op.permission === "-") continue;
      expect(String(op.permission).startsWith("schedule:"), `${op.method} ${op.path}`).toBe(true);
    }
  });

  test("the self-service route is in the me module, has no key, and has no employee id parameter (AC40, AB10)", () => {
    const route = operations.find((op) => op.method === "GET" && op.path === "/api/app/me/schedule");
    expect(route).toBeDefined();
    expect(route!.tags).toEqual(["me"]);
    expect(route!.permission).toBe("-");
    const raw = (spec.paths["/api/app/me/schedule"] as { get: { parameters?: Array<{ name: string }> } }).get;
    expect((raw.parameters ?? []).map((parameter) => parameter.name)).toEqual(["from"]);
  });

  test("the auth bootstrap holds an optional employee_id that is not required (BR26, AC51)", () => {
    const schemas = spec.components?.schemas as Record<string, { properties?: Record<string, unknown>; required?: string[] }>;
    const account = (schemas.ResponseAuthMe!.properties as Record<string, { properties: Record<string, unknown>; required: string[] }>).account!;
    expect(Object.keys(account.properties)).toContain("employee_id");
    expect(account.required).not.toContain("employee_id");
  });
});
