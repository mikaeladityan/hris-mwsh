import { describe, expect, test } from "bun:test";
import { join } from "node:path";
import { listOperations, loadCatalog, readSpec, type Operation, type PermissionLevel } from "../scripts/lib.ts";

const ROOT = join(import.meta.dir, "..");

/** N12 of the time off plan: the 14 exact method and path pairs that carry `x-permission: "-"`. */
export const SELF_SERVICE_PAIRS = [
  "GET /api/app/permohonan/me/form-options",
  "POST /api/app/permohonan/me/requests/preview",
  "POST /api/app/permohonan/me/requests",
  "GET /api/app/permohonan/me/requests",
  "GET /api/app/permohonan/me/requests/{id}",
  "POST /api/app/permohonan/me/requests/{id}/cancel",
  "POST /api/app/permohonan/me/requests/{id}/cancellations",
  "GET /api/app/permohonan/me/requests/{id}/attachments/{aid}",
  "GET /api/app/leave/me/balances",
  "GET /api/app/leave/me/ledger",
  "GET /api/app/overtime/me/orders",
  "GET /api/app/overtime/me/orders/{id}",
  "POST /api/app/overtime/me/orders/{id}/accept",
  "POST /api/app/overtime/me/orders/{id}/decline",
] as const;

/** `leave/api.md:32-37`: the six leave type operations reuse the existing key. */
export const LEAVE_TYPE_PAIRS = [
  "GET /api/app/leave/types",
  "GET /api/app/leave/types/{id}",
  "POST /api/app/leave/types",
  "PATCH /api/app/leave/types/{id}",
  "POST /api/app/leave/types/{id}/deactivate",
  "POST /api/app/leave/types/{id}/activate",
] as const;

const PREFIXES = ["/api/app/permohonan", "/api/app/leave", "/api/app/overtime"];

const pairOf = (op: Pick<Operation, "method" | "path">): string => `${op.method} ${op.path}`;

/** An operation of a module: the module root itself or any path below it. A root path must not escape the checks. */
export function inTimeOffModules(operations: Operation[]): Operation[] {
  return operations.filter((op) => PREFIXES.some((prefix) => op.path === prefix || op.path.startsWith(`${prefix}/`)));
}

/** The checks of the task, as pure functions so that the negative cases can run on a changed copy. */
export function selfServicePairs(operations: Operation[]): string[] {
  return operations.filter((op) => op.permission === "-").map(pairOf).sort();
}

export function leaveTypeViolations(operations: Operation[]): string[] {
  const types = operations.filter((op) => op.path.startsWith("/api/app/leave/types"));
  const found = types.map(pairOf).sort();
  const problems: string[] = [];
  if (JSON.stringify(found) !== JSON.stringify([...LEAVE_TYPE_PAIRS].sort())) problems.push(`type operations differ: ${found.join(", ")}`);
  for (const op of types) if (op.permission !== "master-data:manage") problems.push(`${pairOf(op)}: ${String(op.permission)}`);
  return problems;
}

export function unknownKeyViolations(operations: Operation[], keys: Set<string>): string[] {
  const problems: string[] = [];
  for (const op of operations) {
    if (op.permission === "-") continue;
    const list = Array.isArray(op.permission) ? op.permission : [op.permission];
    if (list.length === 0 || list.some((key) => key === undefined)) problems.push(`${pairOf(op)}: no permission`);
    for (const key of list) if (key !== undefined && !keys.has(String(key))) problems.push(`${pairOf(op)}: ${String(key)}`);
  }
  return problems;
}

describe("time off contract permissions", async () => {
  const spec = await readSpec(join(ROOT, "openapi.bundled.yaml"));
  const catalog = await loadCatalog(join(ROOT, "permissions.yaml"));
  const keys = new Set(catalog.map((entry) => entry.key));
  const allOperations = listOperations(spec);
  const operations = inTimeOffModules(allOperations);
  const expected = [...SELF_SERVICE_PAIRS].sort();

  test("the three path files hold operations", () => {
    expect(operations.length).toBeGreaterThan(0);
  });

  test("the operations with x-permission '-' are exactly the 14 pairs of N12 (8 permohonan, 2 leave, 4 overtime)", () => {
    expect(selfServicePairs(operations)).toEqual(expected);
  });

  test("the six /types operations carry master-data:manage, by method and path", () => {
    expect(leaveTypeViolations(operations)).toEqual([]);
  });

  test("every other operation names a key of permissions.yaml", () => {
    expect(unknownKeyViolations(operations, keys)).toEqual([]);
  });

  test("the new keys exist with the planned level and prerequisites", () => {
    const byKey = new Map(catalog.map((entry) => [entry.key, entry]));
    const planned: Record<string, { level: PermissionLevel; depends_on: string[] }> = {
      "permohonan:read": { level: "view", depends_on: [] },
      "permohonan:approve": { level: "full", depends_on: [] },
      "permohonan:hr-step:approve": { level: "full", depends_on: [] },
      "permohonan:create:onbehalf": { level: "manage", depends_on: [] },
      "leave:balance:read": { level: "view", depends_on: [] },
      "leave:balance:adjust": { level: "manage", depends_on: ["leave:balance:read"] },
      "overtime:read": { level: "view", depends_on: [] },
      "overtime:order:create": { level: "manage", depends_on: [] },
      "overtime:order:approve": { level: "full", depends_on: [] },
      "overtime:hr-step:approve": { level: "full", depends_on: [] },
      "overtime:verify": { level: "manage", depends_on: [] },
      "overtime:holiday-work:validate": { level: "manage", depends_on: [] },
    };
    for (const [key, want] of Object.entries(planned)) {
      const entry = byKey.get(key);
      expect(entry, key).toBeDefined();
      expect(entry!.level, key).toBe(want.level);
      expect(entry!.depends_on, key).toEqual(want.depends_on);
    }
  });

  test("an approve key never depends on a read key (an Atasan must not gain the company wide list)", () => {
    for (const key of ["permohonan:approve", "permohonan:hr-step:approve", "overtime:order:approve", "overtime:hr-step:approve"]) {
      expect(catalog.find((entry) => entry.key === key)?.depends_on, key).toEqual([]);
    }
  });

  test("negative: a seventh /types operation fails", () => {
    const extra: Operation = { ...operations.find((op) => op.path === "/api/app/leave/types")!, method: "DELETE" };
    expect(leaveTypeViolations([...operations, extra])).not.toEqual([]);
  });

  test("negative: a /types operation with another key fails", () => {
    const changed = operations.map((op) => (pairOf(op) === "POST /api/app/leave/types" ? { ...op, permission: "leave:balance:adjust" } : op));
    expect(leaveTypeViolations(changed)).not.toEqual([]);
  });

  test("negative: a '-' on a ninth permohonan route fails", () => {
    const changed = operations.map((op) => (pairOf(op) === "GET /api/app/permohonan/requests" ? { ...op, permission: "-" } : op));
    expect(selfServicePairs(changed)).not.toEqual(expected);
  });

  test("negative: a missing '-' on POST /me/orders/{id}/decline fails", () => {
    const changed = operations.map((op) => (pairOf(op) === "POST /api/app/overtime/me/orders/{id}/decline" ? { ...op, permission: "overtime:read" } : op));
    expect(selfServicePairs(changed)).not.toEqual(expected);
  });

  test("negative: a '-' on a module root path such as GET /api/app/leave fails", () => {
    const root: Operation = { ...operations.find((op) => op.permission !== "-")!, method: "GET", path: "/api/app/leave", permission: "-" };
    expect(selfServicePairs(inTimeOffModules([...allOperations, root]))).not.toEqual(expected);
  });

  test("negative: an unknown key fails", () => {
    const target = pairOf(operations.find((op) => op.permission !== "-")!);
    const changed = operations.map((op) => (pairOf(op) === target ? { ...op, permission: "permohonan:nope" } : op));
    expect(unknownKeyViolations(changed, keys)).not.toEqual([]);
  });
});
