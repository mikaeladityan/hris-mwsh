import { test, expect } from "bun:test";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { normalizeName, parseSqlEnums, parseSpecEnums, checkEnumParity } from "../parity/enum-parity.ts";
import { ENUM_NAME_ALIASES } from "../parity/allowlist.ts";

test("normalizeName strips underscores + uppercases", () => {
  expect(normalizeName("FG_STATUS")).toBe("FGSTATUS");
  expect(normalizeName("FGStatus")).toBe("FGSTATUS");
});

test("parseSqlEnums reads CREATE TYPE statements and ignores comments", () => {
  const sql = `
-- CREATE TYPE "Ignored" AS ENUM ('X');
CREATE TYPE "STATUS" AS ENUM ('PENDING', 'ACTIVE', 'SUSPENDED');
CREATE TYPE public."WarehouseType" AS ENUM (
  'FINISH_GOODS', -- stock
  'RAW_MATERIAL'
);
CREATE TABLE t (id int);`;
  const m = parseSqlEnums(sql);
  expect([...m.keys()]).toEqual(["STATUS", "WarehouseType"]);
  expect(m.get("STATUS")).toEqual(["PENDING", "ACTIVE", "SUSPENDED"]);
  expect(m.get("WarehouseType")).toEqual(["FINISH_GOODS", "RAW_MATERIAL"]);
});

test("parseSpecEnums reads named string enums and skips objects and inline property enums", () => {
  const spec = {
    components: {
      schemas: {
        Status: { type: "string", enum: ["A", "B"] },
        Paged: { type: "object", properties: { mode: { type: "string", enum: ["x"] } } },
        Count: { type: "integer", enum: [1, 2] },
      },
    },
  };
  expect(parseSpecEnums(spec)).toEqual({ Status: ["A", "B"] });
});

test("checkEnumParity pairs by normalized name and matches equal sets", () => {
  const r = checkEnumParity({ FG_STATUS: ["PENDING", "ACTIVE"] }, new Map([["FGStatus", ["ACTIVE", "PENDING"]]]));
  expect(r.mismatches).toEqual([]);
});

test("checkEnumParity reports members on one side only", () => {
  const r = checkEnumParity({ Status: ["PENDING", "ACTIVE"] }, new Map([["STATUS", ["PENDING", "ACTIVE", "DELETE"]]]));
  expect(r.mismatches).toEqual([{ spec: "Status", database: "STATUS", onlySpec: [], onlyDatabase: ["DELETE"] }]);
});

test("checkEnumParity skips unpaired enums on both sides and never errors", () => {
  const r = checkEnumParity({ Role: ["STAFF"] }, new Map([["LogActivities", ["LOGIN"]]]));
  expect(r.mismatches).toEqual([]);
  expect(r.skipped.map((s) => s.name).sort()).toEqual(["LogActivities", "Role"]);
});

test("checkEnumParity pairs a spec enum with a database enum through the alias map", () => {
  const spec = { LogActivity: ["LOGIN"] };
  const database = new Map([["LogActivities", ["LOGIN", "LOGOUT"]]]);
  expect(checkEnumParity(spec, database).skipped).toHaveLength(2);
  const r = checkEnumParity(spec, database, { LogActivity: "LogActivities" });
  expect(r.mismatches).toEqual([{ spec: "LogActivity", database: "LogActivities", onlySpec: [], onlyDatabase: ["LOGOUT"] }]);
});

test("checkEnumParity reports two database enums that normalize to the same key", () => {
  const r = checkEnumParity({}, new Map([["FgStatus", ["A"]], ["FG_STATUS", ["A"]]]));
  expect(r.ambiguous).toEqual([{ key: "FGSTATUS", names: ["FgStatus", "FG_STATUS"] }]);
});

test("the real spec and the real migrations agree, and every alias names a real enum", () => {
  const root = join(import.meta.dir, "..", "..");
  const spec = parseSpecEnums(Bun.YAML.parse(readFileSync(join(root, "packages/contract/openapi.bundled.yaml"), "utf8")));
  const database = parseSqlEnums(readFileSync(join(root, "apps/api/migrations/00001_hris_init.sql"), "utf8"));
  expect(checkEnumParity(spec, database, ENUM_NAME_ALIASES).mismatches).toEqual([]);
  for (const [specName, databaseName] of Object.entries(ENUM_NAME_ALIASES)) {
    expect(Object.keys(spec)).toContain(specName);
    expect([...database.keys()]).toContain(databaseName);
  }
});
