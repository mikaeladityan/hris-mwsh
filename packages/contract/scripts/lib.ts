// Shared helpers of the contract scripts and tests: read the bundled spec, list its operations,
// read the permission catalog, and render the generated TypeScript of the catalog (ADR 0032 §4).

export type PermissionLevel = "view" | "manage" | "full";

export interface CatalogEntry {
  key: string;
  group: string;
  description: string;
  level: PermissionLevel;
  depends_on: string[];
}

const METHODS = ["get", "post", "put", "patch", "delete"] as const;
export type HttpMethod = (typeof METHODS)[number];

interface RawOperation {
  operationId?: string;
  tags?: string[];
  security?: Array<Record<string, string[]>>;
  responses?: Record<string, unknown>;
  "x-permission"?: string | string[];
  "x-permission-also"?: string;
  "x-guards"?: string[];
}

export interface RawSpec {
  openapi: string;
  security?: Array<Record<string, string[]>>;
  paths: Record<string, Partial<Record<HttpMethod, RawOperation>>>;
  components?: { schemas?: Record<string, unknown> };
}

export interface Operation {
  method: string;
  path: string;
  operationId: string | undefined;
  tags: string[];
  permission: string | string[] | undefined;
  /** The extra key the route also needs (`x-permission-also`), after `permission`. */
  permissionAlso: string | undefined;
  /** The extra guards of the route (`x-guards`). */
  guards: string[];
  security: Array<Record<string, string[]>>;
  responses: Record<string, unknown>;
}

export async function readSpec(file: string): Promise<RawSpec> {
  return Bun.YAML.parse(await Bun.file(file).text()) as RawSpec;
}

/** Every operation of the spec: method in upper case, path as written in the spec (`{id}` style). */
export function listOperations(spec: RawSpec): Operation[] {
  const operations: Operation[] = [];
  for (const [path, item] of Object.entries(spec.paths)) {
    for (const method of METHODS) {
      const op = item[method];
      if (!op) continue;
      operations.push({
        method: method.toUpperCase(),
        path,
        operationId: op.operationId,
        tags: op.tags ?? [],
        permission: op["x-permission"],
        permissionAlso: op["x-permission-also"],
        guards: op["x-guards"] ?? [],
        security: op.security ?? spec.security ?? [],
        responses: op.responses ?? {},
      });
    }
  }
  return operations;
}

export async function loadCatalog(file: string): Promise<CatalogEntry[]> {
  const parsed = Bun.YAML.parse(await Bun.file(file).text()) as { permissions: CatalogEntry[] };
  return parsed.permissions.map((entry) => ({ ...entry, depends_on: entry.depends_on ?? [] }));
}

const camel = (segments: string[]): string =>
  segments
    .map((segment, index) => {
      const words = segment.split(/[-_]/);
      return words.map((word, i) => (index === 0 && i === 0 ? word : word.charAt(0).toUpperCase() + word.slice(1))).join("");
    })
    .join("");

/** Leaf name of a key under its group: the segments after the first one, in camelCase (`system:settings:manage` -> `settingsManage`). */
export function leafName(key: string): string {
  return camel(key.split(":").slice(1));
}

const quote = (value: string): string => JSON.stringify(value);

/** The text of `src/permissions.gen.ts`. The generator and the test both call it. */
export function renderPermissionsTs(catalog: CatalogEntry[]): string {
  const lines: string[] = [
    "// Generated from permissions.yaml by scripts/generate.ts. Do not edit by hand (BR15, ADR 0032 §4).",
    "",
    "export const PERMISSION_KEYS = [",
    ...catalog.map((entry) => `  ${quote(entry.key)},`),
    "] as const;",
    "",
    "export type PermissionKey = (typeof PERMISSION_KEYS)[number];",
    "",
    'export type PermissionLevel = "view" | "manage" | "full";',
    "",
    "export interface PermissionCatalogEntry {",
    "  readonly key: PermissionKey;",
    "  readonly group: string;",
    "  readonly description: string;",
    "  readonly level: PermissionLevel;",
    "  readonly dependsOn: readonly PermissionKey[];",
    "}",
    "",
    "export const PERMISSION_CATALOG: readonly PermissionCatalogEntry[] = [",
  ];
  for (const entry of catalog) {
    lines.push(
      "  {",
      `    key: ${quote(entry.key)},`,
      `    group: ${quote(entry.group)},`,
      `    description: ${quote(entry.description)},`,
      `    level: ${quote(entry.level)},`,
      `    dependsOn: [${entry.depends_on.map(quote).join(", ")}],`,
      "  },",
    );
  }
  lines.push("];", "", "export const PERMISSIONS = {");
  const groups: string[] = [];
  for (const entry of catalog) if (!groups.includes(entry.group)) groups.push(entry.group);
  for (const group of groups) {
    lines.push(`  ${group}: {`);
    for (const entry of catalog.filter((e) => e.group === group)) {
      lines.push(`    ${leafName(entry.key)}: ${quote(entry.key)},`);
    }
    lines.push("  },");
  }
  lines.push("} as const;", "");
  return lines.join("\n");
}
