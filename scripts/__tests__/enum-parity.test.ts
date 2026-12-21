import { test, expect } from "bun:test";
import {
  normalizeName,
  parsePrismaEnums,
  checkEnumParity,
  findInlineEnumCopies,
  checkInlineEnumCopies,
  type InlineBaselineEntry,
  type SharedSource,
} from "../parity/enum-parity.ts";
import { ENUM_NAME_ALIASES, INLINE_ENUM_BASELINE } from "../parity/allowlist.ts";

test("normalizeName strips underscores + uppercases", () => {
  expect(normalizeName("FG_STATUS")).toBe("FGSTATUS");
  expect(normalizeName("FGStatus")).toBe("FGSTATUS");
});

test("parsePrismaEnums extracts names + members, ignoring comments/@map", () => {
  const schema = `
enum FGStatus {
  PENDING
  ACTIVE // active token
  FAVOURITE
}
enum WarehouseType {
  FINISH_GOODS
  RAW_MATERIAL
}`;
  const m = parsePrismaEnums(schema);
  expect(m.get("FGStatus")).toEqual(["PENDING", "ACTIVE", "FAVOURITE"]);
  expect(m.get("WarehouseType")).toEqual(["FINISH_GOODS", "RAW_MATERIAL"]);
});

test("checkEnumParity pairs by normalized name and matches equal sets", () => {
  const shared = { FG_STATUS: ["PENDING", "ACTIVE", "FAVOURITE"] as const };
  const prisma = new Map([["FGStatus", ["FAVOURITE", "PENDING", "ACTIVE"]]]);
  const r = checkEnumParity(shared, prisma);
  expect(r.mismatches).toEqual([]);
});

test("checkEnumParity reports members present on one side only", () => {
  const shared = { STATUS: ["PENDING", "ACTIVE"] as const };
  const prisma = new Map([["STATUS", ["PENDING", "ACTIVE", "DELETE"]]]);
  const r = checkEnumParity(shared, prisma);
  expect(r.mismatches).toHaveLength(1);
  expect(r.mismatches[0]!.onlyPrisma).toEqual(["DELETE"]);
  expect(r.mismatches[0]!.onlyShared).toEqual([]);
});

test("checkEnumParity skips unpaired enums (never errors)", () => {
  const shared = { ROLE: ["STAFF"] as const };            // no Prisma Role
  const prisma = new Map([["LogActivities", ["LOGIN"]]]); // no shared
  const r = checkEnumParity(shared, prisma);
  expect(r.mismatches).toEqual([]);
  expect(r.skipped.map((s) => s.name).sort()).toEqual(["LogActivities", "ROLE"]);
});

// --- alias pairing (L348) ---

test("checkEnumParity does not pair RM_ANCHOR_ROLES with RmAnchorRole without an alias", () => {
  const shared = { RM_ANCHOR_ROLES: ["ANCHOR", "MEMBER", "EXTRA"] as const };
  const prisma = new Map([["RmAnchorRole", ["ANCHOR", "MEMBER"]]]);
  const r = checkEnumParity(shared, prisma);
  expect(r.mismatches).toEqual([]);
  expect(r.skipped.map((s) => s.name).sort()).toEqual(["RM_ANCHOR_ROLES", "RmAnchorRole"]);
});

test("checkEnumParity pairs a shared array with a Prisma enum through the alias map", () => {
  const shared = { RM_ANCHOR_ROLES: ["ANCHOR", "MEMBER", "EXTRA"] as const };
  const prisma = new Map([["RmAnchorRole", ["ANCHOR", "MEMBER"]]]);
  const r = checkEnumParity(shared, prisma, { RM_ANCHOR_ROLES: "RmAnchorRole" });
  expect(r.skipped).toEqual([]);
  expect(r.mismatches).toHaveLength(1);
  expect(r.mismatches[0]!.shared).toBe("RM_ANCHOR_ROLES");
  expect(r.mismatches[0]!.prisma).toBe("RmAnchorRole");
  expect(r.mismatches[0]!.onlyShared).toEqual(["EXTRA"]);
});

test("the real alias map is empty: every HRIS enum array pairs by name", () => {
  expect(ENUM_NAME_ALIASES).toEqual({});
});

// --- inline copies of a Prisma enum in packages/shared/src (L348) ---

const PRISMA = new Map([
  ["RMWorkOrderStatus", ["DRAFT", "RELEASED", "DONE"]],
  ["RmAnchorRole", ["ANCHOR", "MEMBER"]],
  ["Lonely", ["ONE", "TWO"]],
]);
const ARRAYS = {
  RM_WORK_ORDER_STATUS: ["DRAFT", "RELEASED", "DONE"] as const,
  RM_ANCHOR_ROLES: ["ANCHOR", "MEMBER"] as const,
};
const ALIASES = { RM_ANCHOR_ROLES: "RmAnchorRole" };
const src = (file: string, text: string): SharedSource => ({ file, text });
const FILE = "packages/shared/src/plant/plant.schema.ts";

test("findInlineEnumCopies flags a z.enum literal that equals a Prisma enum and names the shared array", () => {
  const copies = findInlineEnumCopies(
    [src(FILE, `export const S = z.enum(["DRAFT", "RELEASED", "DONE"]);`)],
    PRISMA, ARRAYS, ALIASES,
  );
  expect(copies).toEqual([{ file: FILE, line: 1, prisma: "RMWorkOrderStatus", sharedArray: "RM_WORK_ORDER_STATUS" }]);
});

test("findInlineEnumCopies reads a multi-line array, single quotes, and any member order", () => {
  const text = `const a = 1;
export const S = z
  .enum([
    'DONE',
    "DRAFT", // a comment
    'RELEASED',
  ])
  .optional();`;
  const copies = findInlineEnumCopies([src(FILE, text)], PRISMA, ARRAYS, ALIASES);
  expect(copies).toHaveLength(1);
  expect(copies[0]!.line).toBe(3);
});

test("findInlineEnumCopies pairs the array through the alias map", () => {
  const copies = findInlineEnumCopies([src(FILE, `z.enum(["MEMBER", "ANCHOR"])`)], PRISMA, ARRAYS, ALIASES);
  expect(copies[0]).toMatchObject({ prisma: "RmAnchorRole", sharedArray: "RM_ANCHOR_ROLES" });
});

test("findInlineEnumCopies reports a copy of a Prisma enum with no shared array", () => {
  const copies = findInlineEnumCopies([src(FILE, `z.enum(["ONE", "TWO"])`)], PRISMA, ARRAYS, ALIASES);
  expect(copies).toEqual([{ file: FILE, line: 1, prisma: "Lonely", sharedArray: null }]);
});

test("findInlineEnumCopies accepts a subset, a superset, an array reference, a comment, and a test file", () => {
  const text = `z.enum(["DRAFT", "RELEASED"]);
z.enum(["DRAFT", "RELEASED", "DONE", "VOID"]);
z.enum(RM_WORK_ORDER_STATUS);
// z.enum(["DRAFT", "RELEASED", "DONE"]) in a comment
/**
 * z.enum(["ONE", "TWO"]) in a doc block
 */`;
  expect(findInlineEnumCopies([src(FILE, text)], PRISMA, ARRAYS, ALIASES)).toEqual([]);
  expect(
    findInlineEnumCopies([src("packages/shared/src/plant/plant.schema.test.ts", `z.enum(["ONE", "TWO"])`)], PRISMA, ARRAYS, ALIASES),
  ).toEqual([]);
});

test("findInlineEnumCopies reports each copy in a file with its own line", () => {
  const text = `z.enum(["DRAFT", "RELEASED", "DONE"]);\nconst x = 1;\nz.enum(["DONE", "DRAFT", "RELEASED"]);`;
  const copies = findInlineEnumCopies([src(FILE, text)], PRISMA, ARRAYS, ALIASES);
  expect(copies.map((c) => c.line)).toEqual([1, 3]);
});

const COPY = `z.enum(["DRAFT", "RELEASED", "DONE"]);`;
const entry = (count: number): InlineBaselineEntry => ({ file: FILE, prisma: "RMWorkOrderStatus", count, reason: "test entry" });

test("checkInlineEnumCopies words the error: use the shared array, or the Prisma enum has none", () => {
  const withArray = checkInlineEnumCopies([src(FILE, COPY)], PRISMA, ARRAYS, [], ALIASES);
  expect(withArray).toHaveLength(1);
  expect(withArray[0]).toContain("use RM_WORK_ORDER_STATUS from enums.ts");
  expect(withArray[0]).toContain(`${FILE}:1`);
  const none = checkInlineEnumCopies([src(FILE, `z.enum(["ONE", "TWO"])`)], PRISMA, ARRAYS, [], ALIASES);
  expect(none).toHaveLength(1);
  expect(none[0]).toContain("Prisma enum Lonely has no array in enums.ts");
});

test("checkInlineEnumCopies lets a baseline entry cover the exact number of copies", () => {
  expect(checkInlineEnumCopies([src(FILE, `${COPY}\n${COPY}`)], PRISMA, ARRAYS, [entry(2)], ALIASES)).toEqual([]);
});

test("checkInlineEnumCopies fails when a file gets more copies than its baseline allows", () => {
  const errors = checkInlineEnumCopies([src(FILE, `${COPY}\n${COPY}`)], PRISMA, ARRAYS, [entry(1)], ALIASES);
  expect(errors.length).toBeGreaterThan(0);
  expect(errors.join("\n")).toContain("use RM_WORK_ORDER_STATUS from enums.ts");
});

test("checkInlineEnumCopies fails on a stale baseline entry: no copy left, or fewer copies than the count", () => {
  const none = checkInlineEnumCopies([src(FILE, `z.enum(RM_WORK_ORDER_STATUS)`)], PRISMA, ARRAYS, [entry(1)], ALIASES);
  expect(none).toHaveLength(1);
  expect(none[0]).toContain("stale baseline");
  expect(none[0]).toContain("RMWorkOrderStatus");
  const fewer = checkInlineEnumCopies([src(FILE, COPY)], PRISMA, ARRAYS, [entry(2)], ALIASES);
  expect(fewer).toHaveLength(1);
  expect(fewer[0]).toContain("stale baseline");
});

test("checkInlineEnumCopies does not let a baseline entry cover another file or another Prisma enum", () => {
  const other = { ...entry(1), file: "packages/shared/src/other/other.schema.ts" };
  const errors = checkInlineEnumCopies([src(FILE, COPY)], PRISMA, ARRAYS, [other], ALIASES);
  expect(errors.filter((e) => e.includes("stale baseline"))).toHaveLength(1);
  expect(errors.filter((e) => e.includes("use RM_WORK_ORDER_STATUS"))).toHaveLength(1);
});

test("the real inline baseline gives each entry a reason and a positive count", () => {
  for (const e of INLINE_ENUM_BASELINE) {
    expect(e.reason.length).toBeGreaterThan(10);
    expect(e.count).toBeGreaterThan(0);
    expect(e.file.startsWith("packages/shared/src/")).toBe(true);
  }
});

// --- the scan reads the TypeScript AST, not text (review r1 B1) ---

const SLASH_PRISMA = new Map([["Slashy", ["A//B", "C"]], ...PRISMA]);
const statusPrisma = new Map([["Approval", ["DRAFT", "APPROVED"]]]);
const copiesOf = (text: string, prisma = statusPrisma): number =>
  findInlineEnumCopies([src(FILE, text)], prisma, {}, {}).length;

test("findInlineEnumCopies keeps a value that holds two slashes", () => {
  const copies = findInlineEnumCopies([src(FILE, `z.enum(["A//B", "C"])`)], SLASH_PRISMA, {}, {});
  expect(copies).toEqual([{ file: FILE, line: 1, prisma: "Slashy", sharedArray: null }]);
});

test("findInlineEnumCopies ignores a line comment, a block comment, and a string that holds z.enum", () => {
  expect(copiesOf(`// z.enum(["DRAFT", "APPROVED"])`)).toBe(0);
  expect(copiesOf(`/* z.enum(["DRAFT", "APPROVED"]) */`)).toBe(0);
  expect(copiesOf(`/**\n * z.enum(["DRAFT", "APPROVED"])\n */`)).toBe(0);
  expect(copiesOf(`const doc = 'z.enum(["DRAFT", "APPROVED"])';`)).toBe(0);
  expect(copiesOf("const doc = `z.enum([\"DRAFT\", \"APPROVED\"])`;")).toBe(0);
});

test("findInlineEnumCopies finds a copy on a line that has // inside a string before it", () => {
  expect(copiesOf(`const u = "http://x"; const s = z.enum(["DRAFT", "APPROVED"]);`)).toBe(1);
});

test("findInlineEnumCopies reads a multi-line array and a second argument", () => {
  expect(copiesOf(`const s = z\n  .enum([\n    "DRAFT", // a comment\n    'APPROVED',\n  ]);`)).toBe(1);
  expect(copiesOf(`z.enum(["DRAFT", "APPROVED"], { message: "Status tidak valid" })`)).toBe(1);
  expect(copiesOf(`z.enum(["DRAFT", "APPROVED"]).optional().default("DRAFT")`)).toBe(1);
});

test("findInlineEnumCopies reports the line of the enum name", () => {
  const copies = findInlineEnumCopies([src(FILE, `const a = 1;\nconst s = z\n  .enum(["DRAFT", "APPROVED"]);`)], statusPrisma, {}, {});
  expect(copies[0]!.line).toBe(3);
});

test("findInlineEnumCopies accepts a template literal without substitution", () => {
  expect(copiesOf("z.enum([`DRAFT`, `APPROVED`])")).toBe(1);
});

test("findInlineEnumCopies skips an array that has any element that is not a string literal", () => {
  expect(copiesOf(`z.enum(["DRAFT", APPROVED_VALUE])`)).toBe(0);
  expect(copiesOf(`z.enum(["DRAFT", ...REST])`)).toBe(0);
  expect(copiesOf("z.enum([\"DRAFT\", `A${x}`])")).toBe(0);
});

test("findInlineEnumCopies matches only z.enum, not another object", () => {
  expect(copiesOf(`foo.enum(["DRAFT", "APPROVED"])`)).toBe(0);
  expect(copiesOf(`enum(["DRAFT", "APPROVED"])`)).toBe(0);
  expect(copiesOf(`z.nativeEnum(["DRAFT", "APPROVED"])`)).toBe(0);
});

// --- two Prisma enums with one normalized name (review r1 B2) ---

test("checkEnumParity reports two Prisma enums that normalize to the same key", () => {
  const shared = { FG_STATUS: ["A"] as const };
  const prisma = new Map([["FGStatus", ["A"]], ["FG_STATUS", ["B"]]]);
  const r = checkEnumParity(shared, prisma);
  expect(r.ambiguous).toEqual([{ key: "FGSTATUS", names: ["FGStatus", "FG_STATUS"] }]);
});

test("checkEnumParity reports no ambiguity when every normalized name is unique", () => {
  const r = checkEnumParity({ FG_STATUS: ["A"] as const }, new Map([["FGStatus", ["A"]], ["Other", ["B"]]]));
  expect(r.ambiguous).toEqual([]);
});
