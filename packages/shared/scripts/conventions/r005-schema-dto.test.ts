import { expect, test } from "bun:test";
import { Project } from "ts-morph";
import { R005_BASELINE, type R005BaselineEntry } from "./r005-baseline.js";
import { makeR005, r005 } from "./r005-schema-dto.js";

const check = (files: Record<string, string>, baseline: R005BaselineEntry[] = []): string[] => {
  const project = new Project({ useInMemoryFileSystem: true });
  for (const [path, code] of Object.entries(files)) project.createSourceFile(path, code);
  return makeR005(baseline)
    .check(project)
    .map((item) => item.message);
};

const SCHEMA = "/repo/packages/shared/src/example/example.schema.ts";

test("R005 flags any shared schema without its DTO pair", () => {
  expect(check({ [SCHEMA]: "export const QueryPurchaseSchema = {} as const;" })).toEqual([
    "Schema 'QueryPurchaseSchema' wajib punya export type QueryPurchaseDTO",
  ]);
});

test("R005 accepts a Purchase schema with its DTO pair", () => {
  expect(
    check({
      [SCHEMA]:
        "export const QueryPurchaseSchema = {} as const; export type QueryPurchaseDTO = unknown;",
    }),
  ).toEqual([]);
});

test("R005 flags an exported schema that is only a .partial() of another schema", () => {
  const messages = check({
    [SCHEMA]: `
      export const RequestPlantSchema = RequestOutletSchema.partial();
      export type RequestPlantDTO = unknown;`,
  });
  expect(messages).toHaveLength(1);
  expect(messages[0]).toContain("RequestPlantSchema");
  expect(messages[0]).toContain(".partial()");
  expect(messages[0]).toContain("H01");
});

test("R005 flags a chain of .omit() and .partial(), and names every call", () => {
  const messages = check({
    [SCHEMA]: `
      export const ResponsePlantSchema = ResponseOutletSchema.omit({ id: true }).partial();
      export type ResponsePlantDTO = unknown;`,
  });
  expect(messages).toHaveLength(1);
  expect(messages[0]).toContain(".omit()");
  expect(messages[0]).toContain(".partial()");
});

test("R005 flags .pick() and .required() derivatives", () => {
  const messages = check({
    [SCHEMA]: `
      export const ResponseAPickSchema = ResponseASchema.pick({ id: true });
      export type ResponseAPickDTO = unknown;
      export const RequestARequiredSchema = RequestASchema.required();
      export type RequestARequiredDTO = unknown;`,
  });
  expect(messages).toHaveLength(2);
});

test("R005 passes a chain with a call that changes the shape", () => {
  expect(
    check({
      [SCHEMA]: `
        export const A1Schema = RequestOutletSchema.partial().extend({ type: z.string() });
        export type A1DTO = unknown;
        export const A2Schema = ResponseASchema.pick({ id: true }).strict();
        export type A2DTO = unknown;
        export const A3Schema = RequestASchema.omit({ x: true }).refine(() => true);
        export type A3DTO = unknown;`,
    }),
  ).toEqual([]);
});

test("R005 passes a new object that calls .partial() on a call, not on a schema name", () => {
  expect(
    check({
      [SCHEMA]: `
        export const A1Schema = z.object({ a: z.string() }).partial();
        export type A1DTO = unknown;`,
    }),
  ).toEqual([]);
});

test("R005 passes a derivative that is not exported", () => {
  expect(check({ [SCHEMA]: "const Local = RequestASchema.partial(); export const X = 1;" })).toEqual([]);
});

test("R005 flags an exported type alias that is Partial<…>", () => {
  const messages = check({
    [SCHEMA]: "export type UpdatePlantDTO = Partial<Omit<RequestPlantDTO, 'slug'>>;",
  });
  expect(messages).toHaveLength(1);
  expect(messages[0]).toContain("UpdatePlantDTO");
  expect(messages[0]).toContain("Partial");
  expect(messages[0]).toContain("H01");
});

test("R005 flags an intersection that has a top-level Partial<…> member", () => {
  const messages = check({
    [SCHEMA]: `export type UpdatePlantDTO = Partial<RequestPlantDTO> & { links?: string[] };`,
  });
  expect(messages).toHaveLength(1);
  expect(messages[0]).toContain("UpdatePlantDTO");
});

test("R005 passes a type alias that only holds Partial<…> in a nested position", () => {
  expect(
    check({
      [SCHEMA]: `
        export type APickDTO = Pick<RequestPlantDTO, 'name'>;
        export type ANestedDTO = { patch: Partial<RequestPlantDTO> };
        export type AOmitDTO = Omit<RequestPlantDTO, 'slug'> & { extra: string };
        type NotExported = Partial<RequestPlantDTO>;`,
    }),
  ).toEqual([]);
});

test("R005 does not read files that are not *.schema.ts", () => {
  expect(
    check({ "/repo/packages/shared/src/example/example.ts": "export const A = B.partial();" }),
  ).toEqual([]);
});

test("R005 baseline allows a listed derivative and nothing else", () => {
  const baseline: R005BaselineEntry[] = [
    {
      file: "packages/shared/src/example/example.schema.ts",
      symbol: "ResponsePlantSchema",
      reason: "test entry",
    },
  ];
  const messages = check(
    {
      [SCHEMA]: `
        export const ResponsePlantSchema = ResponseOutletSchema.omit({ id: true });
        export type ResponsePlantDTO = unknown;
        export const ResponseOtherSchema = ResponseOutletSchema.omit({ id: true });
        export type ResponseOtherDTO = unknown;`,
    },
    baseline,
  );
  expect(messages).toHaveLength(1);
  expect(messages[0]).toContain("ResponseOtherSchema");
});

test("R005 baseline matches by repo-relative path, whatever the checkout root", () => {
  const baseline: R005BaselineEntry[] = [
    { file: "packages/shared/src/example/example.schema.ts", symbol: "UpdatePlantDTO", reason: "test entry" },
  ];
  const code = "export type UpdatePlantDTO = Partial<RequestPlantDTO>;";
  expect(check({ "/Users/dev/checkout/packages/shared/src/example/example.schema.ts": code }, baseline)).toEqual([]);
  expect(check({ "/repo/packages/shared/src/other/other.schema.ts": code }, baseline)).toHaveLength(2);
});

test("R005 flags a baseline entry that no longer matches a hit (stale entry)", () => {
  const baseline: R005BaselineEntry[] = [
    { file: "packages/shared/src/example/example.schema.ts", symbol: "UpdatePlantDTO", reason: "test entry" },
  ];
  const messages = check(
    { [SCHEMA]: "export type UpdatePlantDTO = Pick<RequestPlantDTO, 'name'>;" },
    baseline,
  );
  expect(messages).toHaveLength(1);
  expect(messages[0]).toContain("UpdatePlantDTO");
  expect(messages[0]).toContain("r005-baseline.ts");
});

test("R005 baseline is empty and every entry would need a reason", () => {
  expect(R005_BASELINE).toEqual([]);
  for (const entry of R005_BASELINE) expect(entry.reason.length).toBeGreaterThan(10);
});

test("R005 exports the rule with the default baseline", () => {
  expect(r005.id).toBe("R005");
  expect(r005.severity).toBe("error");
});

test("R005 sees through .describe() and .meta(): they change neither shape nor validation", () => {
  const messages = check({
    [SCHEMA]: `
      export const A1Schema = RequestASchema.partial().describe("x");
      export type A1DTO = unknown;
      export const A2Schema = RequestASchema.meta({}).pick({ a: true });
      export type A2DTO = unknown;`,
  });
  expect(messages).toHaveLength(2);
  expect(messages[0]).toContain("RequestASchema.partial()");
  expect(messages[0]).not.toContain("describe");
  expect(messages[1]).toContain("RequestASchema.pick()");
  expect(messages[1]).not.toContain("meta");
});

test("R005 passes .describe() or .meta() alone, and a chain that still has .strict()", () => {
  expect(
    check({
      [SCHEMA]: `
        export const A1Schema = RequestASchema.describe("x");
        export type A1DTO = unknown;
        export const A2Schema = RequestASchema.meta({}).describe("x");
        export type A2DTO = unknown;
        export const A3Schema = RequestASchema.partial().strict();
        export type A3DTO = unknown;
        export const A4Schema = RequestASchema.partial().describe("x").extend({ b: z.string() });
        export type A4DTO = unknown;`,
    }),
  ).toEqual([]);
});
