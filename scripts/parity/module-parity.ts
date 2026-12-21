import { readdirSync, existsSync } from "node:fs";
import { join, relative } from "node:path";

export type BEModule = { relPath: string; leaf: string };
export type FEEntry = { kind: "route" | "feature"; display: string; moduleRelPath: string; leaf: string };
export type ParityWarn = { kind: "orphan" | "path"; fe: string; target?: string; beRel?: string };

const dirsIn = (p: string): string[] =>
  existsSync(p)
    ? readdirSync(p, { withFileTypes: true }).filter((d) => d.isDirectory()).map((d) => d.name)
    : [];
const filesIn = (p: string): string[] =>
  existsSync(p)
    ? readdirSync(p, { withFileTypes: true }).filter((d) => d.isFile()).map((d) => d.name)
    : [];
const hasRoute = (p: string): boolean => filesIn(p).some((f) => f.endsWith(".route.ts"));

export const discoverBEModules = (apiModulesDir: string): BEModule[] => {
  const out: BEModule[] = [];
  const walk = (abs: string) => {
    if (hasRoute(abs)) {
      const relFromApp = relative(join(apiModulesDir, "application"), abs);
      const relPath = relFromApp.startsWith("..") ? relative(apiModulesDir, abs) : relFromApp;
      out.push({ relPath, leaf: relPath.split("/").pop()! });
    }
    for (const d of dirsIn(abs)) walk(join(abs, d));
  };
  walk(apiModulesDir);
  return out;
};

export const discoverFEEntries = (webSrcDir: string): FEEntry[] => {
  const out: FEEntry[] = [];
  const appDir = join(webSrcDir, "app", "(application)");
  const featDir = join(webSrcDir, "features");

  const collect = (base: string, kind: "route" | "feature", prefix: string) => {
    for (const l1 of dirsIn(base)) {
      if (l1.startsWith("_") || l1.startsWith("$")) continue;
      out.push({ kind, display: `${prefix}/${l1}`, moduleRelPath: l1, leaf: l1 });
      for (const l2 of dirsIn(join(base, l1))) {
        if (l2 === "components" || l2.startsWith("_") || l2.startsWith("$")) continue;
        out.push({ kind, display: `${prefix}/${l1}/${l2}`, moduleRelPath: `${l1}/${l2}`, leaf: l2 });
      }
    }
  };
  collect(appDir, "route", "(application)");
  collect(featDir, "feature", "features");
  return out;
};

export const checkModuleParity = (be: BEModule[], fe: FEEntry[], allowlist: readonly string[] = []): ParityWarn[] => {
  const byLeaf = new Map<string, BEModule[]>();
  for (const m of be) {
    const a = byLeaf.get(m.leaf) ?? [];
    a.push(m);
    byLeaf.set(m.leaf, a);
  }
  const warns: ParityWarn[] = [];
  for (const e of fe) {
    if (allowlist.includes(e.display)) continue;
    const matches = byLeaf.get(e.leaf);
    if (!matches || matches.length === 0) {
      warns.push({ kind: "orphan", fe: e.display });
      continue;
    }
    if (matches.some((m) => m.relPath === e.moduleRelPath)) continue;
    const target = matches[0]!.relPath;
    warns.push({ kind: "path", fe: e.display, target: `features/${target}`, beRel: `application/${target}` });
  }
  return warns;
};
