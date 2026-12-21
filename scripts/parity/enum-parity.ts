// Enum parity (ADR 0032 Consequences): the enums of the OpenAPI spec equal the enums of the database.
// The database enums come from the `CREATE TYPE … AS ENUM` statements of the goose migrations.

export type EnumMismatch = {
  spec: string;
  database: string;
  onlySpec: string[];
  onlyDatabase: string[];
};
export type EnumResult = {
  mismatches: EnumMismatch[];
  skipped: { name: string; side: "spec" | "database" }[];
  /** Two database enums that normalize to one key: the pairing would pick one silently, so it is an error. */
  ambiguous: { key: string; names: string[] }[];
};

/** `specName → database enum name` for pairs that `normalizeName` cannot match. */
export type EnumNameAliases = Record<string, string>;

export const normalizeName = (n: string): string => n.replace(/_/g, "").toUpperCase();

const CREATE_ENUM = /CREATE\s+TYPE\s+(?:"?(?:\w+)"?\.)?"?(\w+)"?\s+AS\s+ENUM\s*\(([^)]*)\)/gi;

/** Reads `CREATE TYPE "Name" AS ENUM ('A', 'B')` statements from the SQL text of the migrations. */
export const parseSqlEnums = (sql: string): Map<string, string[]> => {
  const out = new Map<string, string[]>();
  const withoutComments = sql.replace(/--.*$/gm, "");
  for (const m of withoutComments.matchAll(CREATE_ENUM)) {
    const members = [...m[2]!.matchAll(/'((?:[^']|'')*)'/g)].map((x) => x[1]!.replace(/''/g, "'"));
    out.set(m[1]!, members);
  }
  return out;
};

type SchemaNode = { type?: unknown; enum?: unknown };

/** The named string enums of `components.schemas` in a parsed spec. Inline property enums have no name and are not read. */
export const parseSpecEnums = (spec: unknown): Record<string, readonly string[]> => {
  const out: Record<string, readonly string[]> = {};
  const schemas = (spec as { components?: { schemas?: Record<string, SchemaNode> } })?.components?.schemas ?? {};
  for (const [name, node] of Object.entries(schemas)) {
    if (node?.type === "string" && Array.isArray(node.enum) && node.enum.every((x) => typeof x === "string")) {
      out[name] = node.enum as string[];
    }
  }
  return out;
};

export const checkEnumParity = (
  spec: Record<string, readonly string[]>,
  database: Map<string, string[]>,
  aliases: EnumNameAliases = {},
): EnumResult => {
  const byNorm = new Map<string, { name: string; members: string[] }>();
  const namesByNorm = new Map<string, string[]>();
  for (const [name, members] of database) {
    const key = normalizeName(name);
    if (!byNorm.has(key)) byNorm.set(key, { name, members });
    namesByNorm.set(key, [...(namesByNorm.get(key) ?? []), name]);
  }
  const ambiguous = [...namesByNorm]
    .filter(([, names]) => names.length > 1)
    .map(([key, names]) => ({ key, names }));

  const mismatches: EnumMismatch[] = [];
  const skipped: EnumResult["skipped"] = [];
  const pairedNorms = new Set<string>();

  for (const [specName, arr] of Object.entries(spec)) {
    const p = byNorm.get(normalizeName(aliases[specName] ?? specName));
    if (!p) {
      skipped.push({ name: specName, side: "spec" });
      continue;
    }
    pairedNorms.add(normalizeName(p.name));
    const s = new Set(arr);
    const d = new Set(p.members);
    const onlySpec = [...s].filter((x) => !d.has(x));
    const onlyDatabase = [...d].filter((x) => !s.has(x));
    if (onlySpec.length || onlyDatabase.length) {
      mismatches.push({ spec: specName, database: p.name, onlySpec, onlyDatabase });
    }
  }
  for (const [norm, { name }] of byNorm) {
    if (!pairedNorms.has(norm)) skipped.push({ name, side: "database" });
  }
  return { mismatches, skipped, ambiguous };
};
