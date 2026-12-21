#!/usr/bin/env bun
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { Glob } from "bun";
import { checkEnumParity, checkInlineEnumCopies, parsePrismaEnums } from "./parity/enum-parity.ts";
import { checkModuleParity, discoverBEModules, discoverFEEntries } from "./parity/module-parity.ts";
import { ENUM_NAME_ALIASES, FE_ALLOWLIST, INLINE_ENUM_BASELINE } from "./parity/allowlist.ts";

const ROOT = join(import.meta.dir, "..");
const strict = process.argv.includes("--strict");

// --- enum-parity (ERROR) ---
const enumsMod = (await import(join(ROOT, "packages/shared/src/enums.ts"))) as Record<string, unknown>;
const sharedArrays: Record<string, readonly string[]> = {};
for (const [k, v] of Object.entries(enumsMod)) {
  if (Array.isArray(v) && v.every((x) => typeof x === "string")) sharedArrays[k] = v as readonly string[];
}
const prismaEnums = parsePrismaEnums(readFileSync(join(ROOT, "apps/api/prisma/schema.prisma"), "utf8"));
const enumResult = checkEnumParity(sharedArrays, prismaEnums, ENUM_NAME_ALIASES);

// --- enum-inline (ERROR): z.enum([...]) copies of a Prisma enum in packages/shared/src (L348) ---
const sharedSources = [...new Glob("packages/shared/src/**/*.ts").scanSync({ cwd: ROOT })]
  .filter((file) => !file.endsWith(".test.ts"))
  .sort()
  .map((file) => ({ file, text: readFileSync(join(ROOT, file), "utf8") }));
const inlineErrors = checkInlineEnumCopies(sharedSources, prismaEnums, sharedArrays, INLINE_ENUM_BASELINE, ENUM_NAME_ALIASES);

// --- module-parity (WARN unless --strict) ---
const be = discoverBEModules(join(ROOT, "apps/api/src/modules"));
const fe = discoverFEEntries(join(ROOT, "apps/web/src"));
const warns = checkModuleParity(be, fe, FE_ALLOWLIST);

// --- report ---
const enumErrorCount = enumResult.mismatches.length + enumResult.ambiguous.length;
console.log(`enum-parity: ${enumErrorCount} error`);
for (const a of enumResult.ambiguous) {
  console.log(`  ERROR ambiguous Prisma enums ${a.names.join(", ")} normalize to ${a.key}`);
}
for (const m of enumResult.mismatches) {
  console.log(`  ERROR ${m.shared} (shared) vs ${m.prisma} (prisma)` +
    (m.onlyShared.length ? ` | shared-only: ${m.onlyShared.join(",")}` : "") +
    (m.onlyPrisma.length ? ` | prisma-only: ${m.onlyPrisma.join(",")}` : ""));
}

console.log(`enum-inline: ${inlineErrors.length} error`);
for (const e of inlineErrors) console.log(`  ERROR ${e}`);

const warnLevel = strict ? "error" : "warn";
console.log(`module-parity: ${warns.length} ${warnLevel}`);
for (const w of warns) {
  if (w.kind === "orphan") console.log(`  ${warnLevel.toUpperCase()} orphan  ${w.fe} — no BE module`);
  else console.log(`  ${warnLevel.toUpperCase()} path    ${w.fe} — should be ${w.target} (BE ${w.beRel})`);
}

const errorCount = enumErrorCount + inlineErrors.length + (strict ? warns.length : 0);
const warnCount = strict ? 0 : warns.length;
console.log(`\n${errorCount} error, ${warnCount} warn`);
process.exit(errorCount > 0 ? 1 : 0);
