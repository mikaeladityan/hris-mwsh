import { readdirSync, existsSync } from "node:fs";
import { join } from "node:path";

// Module parity (ADR 0032 Consequences): the tags of the OpenAPI spec, the Go module folders in
// apps/api/internal/modules, and the first level of the frontend routes and features name the same modules.

export type FEEntry = { kind: "route" | "feature"; display: string; moduleRelPath: string; leaf: string };
export type ParityWarn =
  | { kind: "tag-without-module"; tag: string }
  | { kind: "module-without-tag"; module: string }
  | { kind: "orphan"; fe: string };

/** `activity-log`, `activitylog`, and `Activity_Log` are one name. */
export const normalizeModule = (n: string): string => n.toLowerCase().replace(/[^a-z0-9]/g, "");

const dirsIn = (p: string): string[] =>
  existsSync(p)
    ? readdirSync(p, { withFileTypes: true }).filter((d) => d.isDirectory()).map((d) => d.name)
    : [];

/** The Go module folders: one directory per module under `internal/modules`. */
export const discoverGoModules = (modulesDir: string): string[] => dirsIn(modulesDir).sort();

/** The tag names of a parsed spec. */
export const discoverSpecTags = (spec: unknown): string[] => {
  const tags = (spec as { tags?: { name?: unknown }[] })?.tags ?? [];
  return tags.map((t) => t.name).filter((n): n is string => typeof n === "string");
};

/** First-level frontend routes and features. A second level is a sub-resource of its module and is not a module. */
export const discoverFEEntries = (webSrcDir: string): FEEntry[] => {
  const out: FEEntry[] = [];
  const collect = (base: string, kind: "route" | "feature", prefix: string) => {
    for (const l1 of dirsIn(base)) {
      if (l1.startsWith("_") || l1.startsWith("$")) continue;
      out.push({ kind, display: `${prefix}/${l1}`, moduleRelPath: l1, leaf: l1 });
    }
  };
  collect(join(webSrcDir, "app", "(application)"), "route", "(application)");
  collect(join(webSrcDir, "features"), "feature", "features");
  return out;
};

export const checkModuleParity = (
  tags: readonly string[],
  goModules: readonly string[],
  fe: readonly FEEntry[],
  allowlist: readonly string[] = [],
): ParityWarn[] => {
  const warns: ParityWarn[] = [];
  const tagKeys = new Set(tags.map(normalizeModule));
  const moduleKeys = new Set(goModules.map(normalizeModule));
  for (const tag of tags) {
    if (!moduleKeys.has(normalizeModule(tag))) warns.push({ kind: "tag-without-module", tag });
  }
  for (const module of goModules) {
    if (!tagKeys.has(normalizeModule(module))) warns.push({ kind: "module-without-tag", module });
  }
  for (const e of fe) {
    if (allowlist.includes(e.display)) continue;
    if (!tagKeys.has(normalizeModule(e.leaf))) warns.push({ kind: "orphan", fe: e.display });
  }
  return warns;
};
