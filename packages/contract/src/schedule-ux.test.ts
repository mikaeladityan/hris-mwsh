import { describe, expect, test } from "bun:test";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { listOperations, loadCatalog, readSpec } from "../scripts/lib.ts";

const ROOT = join(import.meta.dir, "..");
const MIGRATION = join(ROOT, "..", "..", "apps", "api", "migrations", "00024_schedule_work_mode_cycles.sql");

const TIME_OFF_MIGRATION = join(ROOT, "..", "..", "apps", "api", "migrations", "00049_schedule_rule_code_time_off.sql");

type Schema = {
  type?: string | string[];
  enum?: string[];
  required?: string[];
  properties?: Record<string, unknown>;
  description?: string;
};

// The UX delta contract lock (plan T56; docs/modules/schedule/api.md → Contract changes). Every change is additive (H06).
describe("schedule UX delta contract (T56)", async () => {
  const spec = await readSpec(join(ROOT, "openapi.bundled.yaml"));
  const schemas = spec.components?.schemas as Record<string, Schema>;
  const operations = listOperations(spec);
  const schedule = operations.filter((op) => op.path.startsWith("/api/app/schedule/"));
  const catalog = await loadCatalog(join(ROOT, "permissions.yaml"));
  const migration = readFileSync(MIGRATION, "utf8");
  const timeOffMigration = readFileSync(TIME_OFF_MIGRATION, "utf8");

  test("the entry schemas hold work_mode and wfa_area_id, and neither is required (BR46, BR49)", () => {
    for (const name of ["ScheduleEntryInput", "ScheduleEntry", "ScheduleCellValue"]) {
      const schema = schemas[name]!;
      expect(Object.keys(schema.properties ?? {}), name).toEqual(expect.arrayContaining(["work_mode", "wfa_area_id"]));
      expect(schema.required ?? [], name).not.toContain("work_mode");
      expect(schema.required ?? [], name).not.toContain("wfa_area_id");
    }
    expect(schemas.ScheduleCellKind!.enum).toContain("WORK_MODE");
  });

  test("ScheduleWorkMode matches the database enum (parity)", () => {
    expect(schemas.ScheduleWorkMode!.enum).toEqual(["WFO", "WFA"]);
    expect(migration).toContain(`CREATE TYPE "schedule_work_mode" AS ENUM ('WFO', 'WFA')`);
  });

  test("the four new rule codes are in the spec enum and in the migration (BR51)", () => {
    const added = ["MODE_WITHOUT_HOURS", "MODE_ON_DAY_OFF", "MODE_ARRANGEMENT_MISMATCH", "EMPTY_WORK_MODE"];
    expect(schemas.ScheduleRuleCode!.enum).toEqual(expect.arrayContaining(added));
    // Amendment A4 added the thirteenth member EMPLOYEE_ON_TIME_OFF (migration 00049).
    expect(schemas.ScheduleRuleCode!.enum).toHaveLength(13);
    // Migration 00024 holds the first twelve members in one literal CREATE TYPE.
    const created = [...migration.matchAll(/CREATE\s+TYPE\s+"schedule_rule_code"\s+AS\s+ENUM\s*\(([^)]*)\)/g)];
    expect(created).toHaveLength(1);
    const members = [...created[0]![1]!.matchAll(/'([A-Z_]+)'/g)].map((match) => match[1]);
    expect(members).toEqual(schemas.ScheduleRuleCode!.enum!.slice(0, 12));
    for (const code of added) expect(members, code).toContain(code);
  });

  test("EMPLOYEE_ON_TIME_OFF is the last spec member and the last database member (amendment A4)", () => {
    expect(schemas.ScheduleRuleCode!.enum!.at(-1)).toBe("EMPLOYEE_ON_TIME_OFF");
    // The parity check reads the last literal CREATE TYPE of all migrations: it must hold all thirteen members.
    const created = [...timeOffMigration.matchAll(/CREATE\s+TYPE\s+"schedule_rule_code"\s+AS\s+ENUM\s*\(([^)]*)\)/g)];
    expect(created).toHaveLength(1);
    const members = [...created[0]![1]!.matchAll(/'([A-Z_]+)'/g)].map((match) => match[1]);
    expect(members).toEqual(schemas.ScheduleRuleCode!.enum!);
  });

  test("the plan reason enum gains NO_HOURS_FOR_MODE and the planned work holds the work place (BR47)", () => {
    expect(schemas.SchedulePlanReason!.enum).toContain("NO_HOURS_FOR_MODE");
    const planned = schemas.SchedulePlannedWork!;
    expect(Object.keys(planned.properties ?? {})).toEqual(
      expect.arrayContaining(["work_mode", "work_mode_source", "wfa_area", "arrangement_item_id"]),
    );
    expect(schemas.ScheduleWorkModeSource!.enum).toEqual(["ROSTER_ENTRY", "ARRANGEMENT", "NONE"]);
  });

  test("the planned work answer holds no clock-in window and holds the FLEXIBLE fields that attendance reads (S1, S4)", () => {
    const planned = schemas.SchedulePlannedWork!;
    const names = Object.keys(planned.properties ?? {});
    expect(names).not.toContain("window_before_minutes");
    expect(names).not.toContain("window_after_minutes");
    expect(planned.required ?? []).not.toContain("window_before_minutes");
    expect(names).toEqual(
      expect.arrayContaining(["pattern_type", "start_window_earliest", "start_window_latest", "required_minutes", "break_minutes", "work_mode", "wfa_area"]),
    );
    for (const name of ["pattern_type", "start_window_earliest", "start_window_latest", "required_minutes"]) {
      expect(planned.required ?? [], name).not.toContain(name);
    }
  });

  test("the new paths exist with their methods", () => {
    const has = (method: string, path: string) => schedule.some((op) => op.method === method && op.path === path);
    expect(has("GET", "/api/app/schedule/rosters/board")).toBe(true);
    expect(has("GET", "/api/app/schedule/lookups/start-date")).toBe(true);
    expect(has("GET", "/api/app/schedule/cycles")).toBe(true);
    expect(has("POST", "/api/app/schedule/cycles")).toBe(true);
    expect(has("GET", "/api/app/schedule/cycles/{id}")).toBe(true);
    expect(has("PUT", "/api/app/schedule/cycles/{id}")).toBe(true);
    expect(has("PATCH", "/api/app/schedule/cycles/{id}")).toBe(true);
  });

  test("the pattern defaults lookup needs schedule:manage and answers the default break (BR57, BR59, AC125)", () => {
    const route = schedule.find((op) => op.method === "GET" && op.path === "/api/app/schedule/lookups/pattern-defaults");
    expect(route).toBeDefined();
    expect(route!.permission).toBe("schedule:manage");
    const defaults = schemas.ResponseSchedulePatternDefaults!;
    expect(defaults.required).toEqual(["default_break_minutes", "default_break_paid"]);
    expect(Object.keys(defaults.properties ?? {})).toEqual(["default_break_minutes", "default_break_paid"]);
  });

  test("the start-date lookup also answers the own primary location, with no new key (BR55)", () => {
    const route = schedule.find((op) => op.method === "GET" && op.path === "/api/app/schedule/lookups/start-date");
    expect(route!.permission).toBe("-");
    const answer = schemas.ResponseScheduleStartDate!;
    expect(answer.required).toEqual(expect.arrayContaining(["earliest_valid_from", "own_location_id", "own_location_name"]));
    const raw = (spec.paths["/api/app/schedule/lookups/start-date"] as { get: { parameters: Array<{ name: string; required?: boolean }> } }).get;
    expect(raw.parameters.find((parameter) => parameter.name === "company_id")?.required).toBeFalsy();
  });

  test("a Siklus has no DELETE route (AC129, BR52)", () => {
    const cycleRoutes = schedule.filter((op) => op.path.includes("/cycles"));
    expect(cycleRoutes.length).toBe(5);
    for (const op of cycleRoutes) expect(op.method, `${op.method} ${op.path}`).not.toBe("DELETE");
  });

  test("no path submits, approves, and locks in one call (AB22)", () => {
    const steps = ["submit", "approve", "lock"];
    for (const op of schedule) {
      const named = steps.filter((step) => op.path.split("/").some((segment) => segment.includes(step)));
      expect(named.length, `${op.method} ${op.path}`).toBeLessThanOrEqual(1);
    }
    for (const op of schedule.filter((candidate) => candidate.path.includes("/rosters/{id}/"))) {
      expect(op.path, op.path).not.toMatch(/publish|finalize/);
    }
  });

  test("the new routes name a schedule key, or none for the lookup", () => {
    const board = schedule.find((op) => op.path === "/api/app/schedule/rosters/board")!;
    expect(board.permission).toBe("schedule:read");
    expect(schedule.find((op) => op.path === "/api/app/schedule/lookups/start-date")!.permission).toBe("-");
    for (const op of schedule.filter((candidate) => candidate.path.includes("/cycles"))) {
      expect(["schedule:read", "schedule:roster:manage"], `${op.method} ${op.path}`).toContain(String(op.permission));
    }
  });

  test("the permission descriptions hold no 'roster' word (AC126, BR58)", () => {
    for (const entry of catalog.filter((candidate) => candidate.key.startsWith("schedule:"))) {
      expect(entry.description.toLowerCase(), entry.key).not.toContain("roster");
    }
  });

  test("the scope fields exist on the save, the copy, and the bulk fill (BR60)", () => {
    for (const name of ["RequestScheduleEntriesSave", "RequestScheduleRosterCopyPrevious", "RequestScheduleBulkFill"]) {
      expect(Object.keys(schemas[name]!.properties ?? {}), name).toEqual(
        expect.arrayContaining(["scope_employee_ids", "scope_versions"]),
      );
      expect(schemas[name]!.required ?? [], name).not.toContain("scope_employee_ids");
      expect(schemas[name]!.required ?? [], name).not.toContain("scope_versions");
    }
    expect(Object.keys(schemas.RequestScheduleRosterCopyPrevious!.properties ?? {})).toContain("source_period_start");
    expect(Object.keys(schemas.RequestScheduleRosterCreate!.properties ?? {})).toContain("source_period_start");
  });

  test("the bulk fill has the Siklus source and the value source, and neither is required (BR53)", () => {
    const fill = schemas.RequestScheduleBulkFill!;
    expect(Object.keys(fill.properties ?? {})).toContain("cycle_id");
    for (const name of ["cycle_id", "employee_ids", "weekdays", "value"]) expect(fill.required ?? [], name).not.toContain(name);
    expect(Object.keys(schemas.ResponseScheduleBulkFill!.properties ?? {})).toEqual(
      expect.arrayContaining(["scope_versions", "skipped_cells"]),
    );
    expect(schemas.ScheduleBulkSkipReason!.enum).toEqual(
      expect.arrayContaining(["ATTENDANCE_EXISTS", "SHIFT_NOT_IN_VERSION", "CALENDAR_OFF", "NOT_ON_BOARD", "NOT_ACTIVE", "PERIOD_NOT_DRAFT"]),
    );
  });

  test("the version is a lowercase SHA-256 hex string (BR60)", () => {
    const version = schemas.ScheduleScopeVersion as Schema & { pattern?: string };
    expect(version.type).toBe("string");
    expect(new RegExp(version.pattern!).test("a".repeat(64))).toBe(true);
    expect(new RegExp(version.pattern!).test("A".repeat(64))).toBe(false);
    expect(new RegExp(version.pattern!).test("a".repeat(63))).toBe(false);
  });

  test("the board read holds employee_versions, the Divisi, and the pattern type of each employee (BR60, A-U11)", () => {
    expect(Object.keys(schemas.ResponseScheduleBoard!.properties ?? {})).toEqual(
      expect.arrayContaining(["employee_versions", "wfa_areas", "employees", "entries"]),
    );
    expect(schemas.ResponseScheduleBoard!.required).toEqual(expect.arrayContaining(["employee_versions"]));
    const employee = schemas.ScheduleBoardEmployee!;
    expect(employee.required).toEqual(expect.arrayContaining(["division", "pattern_type", "arrangement_rule"]));
    expect(Object.keys(schemas.ResponseScheduleRoster!.properties ?? {})).toEqual(
      expect.arrayContaining(["employee_versions", "wfa_areas"]),
    );
    // The new fields of the roster read are optional: a stored snapshot without them still parses (L414).
    expect(schemas.ResponseScheduleRoster!.required ?? []).not.toContain("employee_versions");
  });

  test("the scope errors and the new write errors are named on the operations (BR60, BR50, BR52)", () => {
    const text = (path: string, method: string) =>
      JSON.stringify((spec.paths[path] as Record<string, { description?: string }>)[method.toLowerCase()]?.description ?? "");
    expect(text("/api/app/schedule/rosters/{id}/entries", "PUT")).toContain("STALE_SCOPE");
    expect(text("/api/app/schedule/rosters/{id}/entries", "PUT")).toContain("OUT_OF_SCOPE");
    expect(text("/api/app/schedule/rosters/{id}/entries", "PUT")).toContain("NO_SHIFT_LIST");
    expect(text("/api/app/schedule/rosters/{id}/copy-previous", "POST")).toContain("STALE_SCOPE");
    expect(text("/api/app/schedule/rosters/bulk-fill", "POST")).toContain("STALE_SCOPE");
    expect(text("/api/app/schedule/rosters/bulk-fill", "POST")).toContain("CYCLE_INACTIVE");
    expect(text("/api/app/schedule/cycles", "POST")).toContain("CYCLE_NAME_TAKEN");
  });

  test("a roster may have no shift list: the version is nullable (BR50)", () => {
    const roster = schemas.ResponseScheduleRoster!.properties!.pattern_version_id as { oneOf: Array<{ type?: string }> };
    expect(roster.oneOf.some((item) => item.type === "null")).toBe(true);
  });

  test("a pattern repeats every N weeks: cycle_weeks, the anchor, and week_no are optional and bounded (BR61)", () => {
    expect(schemas.SchedulePatternCycleWeeks).toMatchObject({ type: "integer", minimum: 1, maximum: 4, default: 1 });
    for (const name of ["RequestSchedulePatternCreate", "RequestScheduleVersionCreate", "RequestScheduleVersionUpdate", "ScheduleVersion"]) {
      expect(Object.keys(schemas[name]!.properties ?? {}), name).toEqual(expect.arrayContaining(["cycle_weeks", "cycle_anchor"]));
      expect(schemas[name]!.required ?? [], name).not.toContain("cycle_weeks");
      expect(schemas[name]!.required ?? [], name).not.toContain("cycle_anchor");
    }
    const day = schemas.ScheduleDay as Schema & { properties: Record<string, { minimum?: number; maximum?: number }> };
    expect(day.required).not.toContain("week_no");
    expect(day.properties.week_no).toMatchObject({ minimum: 1, maximum: 4 });
    const days = (schemas.RequestSchedulePatternCreate!.properties as Record<string, { maxItems?: number }>).days!;
    expect(days.maxItems).toBe(84);
    expect(Object.keys(schemas.SchedulePlannedWork!.properties ?? {})).toContain("cycle_week");
  });

  test("split shifts: period_no is optional and bounded on every row that holds a period (BR62)", () => {
    expect(schemas.SchedulePeriodNo).toMatchObject({ type: "integer", minimum: 1, maximum: 3, default: 1 });
    for (const name of ["ScheduleDay", "ScheduleEntryInput", "ScheduleEntry", "ScheduleCellValue", "ScheduleCycleCell", "ResponseScheduleCycleCell", "SchedulePlannedWork"]) {
      const schema = schemas[name]!;
      expect(Object.keys(schema.properties ?? {}), name).toContain(name === "SchedulePlannedWork" ? "occurrence_no" : "period_no");
      expect(schema.required ?? [], name).not.toContain("period_no");
      expect(schema.required ?? [], name).not.toContain("occurrence_no");
    }
  });

  test("the day of the me route lists the occurrences, at most three (BR62, attendance A11)", () => {
    const day = schemas.ResponseMeScheduleDay as Schema & { properties: Record<string, { maxItems?: number }> };
    expect(day.required).not.toContain("occurrences");
    expect(day.properties.occurrences).toMatchObject({ maxItems: 3 });
  });

  test("the migration holds the period columns, the keys, and the overlap constraint of the days (BR62)", () => {
    expect(migration).toContain(`PRIMARY KEY ("version_id", "week_no", "weekday", "period_no")`);
    expect(migration).toContain(`UNIQUE ("roster_id", "employee_id", "work_date", "period_no")`);
    expect(migration).toContain(`PRIMARY KEY ("cycle_id", "employee_id", "day_no", "period_no")`);
    expect(migration).toContain(`EXCLUDE USING gist ("version_id" WITH =, "week_no" WITH =, "weekday" WITH =, "span" WITH &&)`);
  });

  test("the migration holds the cycle weeks columns, the week key, and the week check (BR61)", () => {
    expect(migration).toContain(`ADD COLUMN "cycle_weeks" SMALLINT NOT NULL DEFAULT 1`);
    expect(migration).toContain(`ADD COLUMN "cycle_anchor" DATE`);
    expect(migration).toContain(`"week_no" <= "cycle_weeks"`);
  });

  test("the migration holds the Siklus tables, the area kind, and a Down part", () => {
    for (const table of ["schedule_cycles", "schedule_cycle_members", "schedule_cycle_cells"]) {
      expect(migration, table).toContain(`CREATE TABLE "${table}"`);
      expect(migration, table).toContain(`DROP TABLE IF EXISTS "${table}"`);
    }
    expect(migration).toContain(`INSERT INTO "reference_list_kinds" ("kind") VALUES ('wfa_area')`);
    expect(migration).toContain("-- +goose Down");
  });
});
