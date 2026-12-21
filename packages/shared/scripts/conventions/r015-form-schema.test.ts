import { expect, test } from "bun:test";
import { Project } from "ts-morph";
import { r015 } from "./r015-form-schema.js";

const check = (files: Record<string, string>): string[] => {
  const project = new Project({ useInMemoryFileSystem: true });
  for (const [path, code] of Object.entries(files)) project.createSourceFile(path, code);
  return r015.check(project).map((item) => item.message);
};

const SCHEMA = "/repo/packages/shared/src/example/example.schema.ts";

test("R015 flags a form schema file without a satisfies against the contract", () => {
  const messages = check({
    [SCHEMA]: `import { z } from "zod";
      export const RequestExampleSchema = z.object({ name: z.string() });`,
  });
  expect(messages).toHaveLength(1);
  expect(messages[0]).toContain("satisfies ContractSchema");
});

test("R015 accepts a form schema file with a satisfies ContractSchema", () => {
  expect(
    check({
      [SCHEMA]: `import { z } from "zod";
        export const RequestExampleSchema = z.object({ name: z.string() });
        export const toRequestExample = (v: { name: string }) => ({ name: v.name }) satisfies ContractSchema<"RequestExample">;`,
    }),
  ).toEqual([]);
});

test("R015 accepts a satisfies ContractQuery for a filter schema", () => {
  expect(
    check({
      [SCHEMA]: `import { z } from "zod";
        export const QueryExampleSchema = z.object({ search: z.string().optional() });
        export const toExampleQuery = (v: { search?: string }) => ({ search: v.search }) satisfies ContractQuery<"/api/x", "get">;`,
    }),
  ).toEqual([]);
});

test("R015 ignores a satisfies of another type", () => {
  const messages = check({
    [SCHEMA]: `import { z } from "zod";
      export const RequestExampleSchema = z.object({ name: z.string() });
      export const other = { a: 1 } satisfies Record<string, number>;`,
  });
  expect(messages).toHaveLength(1);
});

test("R015 flags an exported Response or Param schema", () => {
  const messages = check({
    [SCHEMA]: `import { z } from "zod";
      export const ResponseExampleSchema = z.string();
      export const ParamExampleSchema = z.string();`,
  });
  expect(messages).toHaveLength(2);
  expect(messages[0]).toContain("ResponseExampleSchema");
  expect(messages[1]).toContain("ParamExampleSchema");
});

test("R015 skips a test file and a file without z.object", () => {
  expect(
    check({
      "/repo/packages/shared/src/example/example.schema.test.ts": `import { z } from "zod"; export const a = z.object({});`,
      "/repo/packages/shared/src/example/name.schema.ts": `import { z } from "zod"; export const NameSchema = z.string();`,
    }),
  ).toEqual([]);
});
