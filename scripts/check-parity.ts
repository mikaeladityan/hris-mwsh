#!/usr/bin/env bun
// Parity between the OpenAPI spec, the Go API, and the web app (ADR 0032 Consequences):
//   enum-parity:   the named string enums of the bundled spec equal the database enums of the goose migrations.
//   module-parity: the spec tags, the Go module folders, and the first level of the web routes and features agree.
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { checkEnumParity, parseSpecEnums, parseSqlEnums } from "./parity/enum-parity.ts";
import { checkModuleParity, discoverFEEntries, discoverGoModules, discoverSpecTags } from "./parity/module-parity.ts";
import { ENUM_NAME_ALIASES, FE_ALLOWLIST } from "./parity/allowlist.ts";

const ROOT = join(import.meta.dir, "..");
const strict = process.argv.includes("--strict");

const spec: unknown = Bun.YAML.parse(readFileSync(join(ROOT, "packages/contract/openapi.bundled.yaml"), "utf8"));

// --- enum-parity (ERROR) ---
const migrationsDir = join(ROOT, "apps/api/migrations");
const sql = readdirSync(migrationsDir)
  .filter((file) => file.endsWith(".sql"))
  .sort()
  .map((file) => readFileSync(join(migrationsDir, file), "utf8"))
  .join("\n");
const enumResult = checkEnumParity(parseSpecEnums(spec), parseSqlEnums(sql), ENUM_NAME_ALIASES);

// --- module-parity (WARN unless --strict) ---
const warns = checkModuleParity(
  discoverSpecTags(spec),
  discoverGoModules(join(ROOT, "apps/api/internal/modules")),
  discoverFEEntries(join(ROOT, "apps/web/src")),
  FE_ALLOWLIST,
);

// --- report ---
const enumErrorCount = enumResult.mismatches.length + enumResult.ambiguous.length;
console.log(`enum-parity: ${enumErrorCount} error`);
for (const a of enumResult.ambiguous) {
  console.log(`  ERROR ambiguous database enums ${a.names.join(", ")} normalize to ${a.key}`);
}
for (const m of enumResult.mismatches) {
  console.log(`  ERROR ${m.spec} (spec) vs ${m.database} (database)` +
    (m.onlySpec.length ? ` | spec-only: ${m.onlySpec.join(",")}` : "") +
    (m.onlyDatabase.length ? ` | database-only: ${m.onlyDatabase.join(",")}` : ""));
}

const warnLevel = strict ? "error" : "warn";
console.log(`module-parity: ${warns.length} ${warnLevel}`);
for (const w of warns) {
  const label = warnLevel.toUpperCase();
  if (w.kind === "tag-without-module") console.log(`  ${label} tag     ${w.tag} — no Go module folder`);
  else if (w.kind === "module-without-tag") console.log(`  ${label} module  ${w.module} — no spec tag`);
  else console.log(`  ${label} orphan  ${w.fe} — no spec tag`);
}

const errorCount = enumErrorCount + (strict ? warns.length : 0);
const warnCount = strict ? 0 : warns.length;
console.log(`\n${errorCount} error, ${warnCount} warn`);
process.exit(errorCount > 0 ? 1 : 0);
