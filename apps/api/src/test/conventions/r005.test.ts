import { test, expect } from "bun:test";
import { Project } from "ts-morph";
import { r005 } from "../../../scripts/conventions/r005-schema-dto.js";

const schema = (code: string): Project => {
    const p = new Project({ useInMemoryFileSystem: true });
    p.createSourceFile("src/modules/application/user/user.schema.ts", code);
    return p;
};

test("R005: passes when every Schema has a DTO", () => {
    const p = schema(
        `import { z } from "zod";
         export const UserImportJobSchema = z.object({});
         export type UserImportJobDTO = z.input<typeof UserImportJobSchema>;`,
    );
    expect(r005.check(p)).toEqual([]);
});

test("R005: flags a Schema missing its DTO", () => {
    const p = schema(`export const UserImportJobSchema = {} as const;`);
    const v = r005.check(p);
    expect(v).toHaveLength(1);
    expect(v[0]!.message).toContain("UserImportJobDTO");
});

test("R005: flags a local wire-named schema, including RequestCreate*/RequestUpdate*", () => {
    const p = schema(
        `export const RequestUpdateUserSchema = {} as const;
         export type RequestUpdateUserDTO = unknown;`,
    );
    const v = r005.check(p);
    expect(v).toHaveLength(1);
    expect(v[0]!.message).toContain("RequestUpdateUserSchema");
    expect(v[0]!.message).toContain("@hris/shared");
    expect(v[0]!.message).toContain("H01");
});

test.each(["Request", "Response", "Query", "Param"])(
    "R005: flags a local %s<F>Schema (wire schemas live in @hris/shared)",
    (prefix) => {
        const name = `${prefix}PlantSchema`;
        const p = schema(
            `export const ${name} = z.object({});
             export type ${prefix}PlantDTO = z.input<typeof ${name}>;`,
        );
        const v = r005.check(p);
        expect(v).toHaveLength(1);
        expect(v[0]!.message).toContain(name);
    },
);

test("R005: passes a local schema that is not wire-named (job payload, internal)", () => {
    const p = schema(
        `export const ForecastRunJobSchema = z.object({});
         export type ForecastRunJobDTO = z.input<typeof ForecastRunJobSchema>;
         export const TokenRequestSchema = z.object({});
         export type TokenRequestDTO = z.input<typeof TokenRequestSchema>;
         export const RequestsSchema = z.object({});
         export type RequestsDTO = z.input<typeof RequestsSchema>;`,
    );
    expect(r005.check(p)).toEqual([]);
});

test("R005: flags a local export that is only a mechanical derivative", () => {
    const p = schema(
        `export const ImportRowSchema = RowSchema.omit({ id: true }).partial();
         export type ImportRowDTO = z.input<typeof ImportRowSchema>;`,
    );
    const v = r005.check(p);
    expect(v).toHaveLength(1);
    expect(v[0]!.message).toContain("ImportRowSchema");
    expect(v[0]!.message).toContain(".omit().partial()");
});

test("R005: passes a local chain that changes the shape or starts on a new object", () => {
    const p = schema(
        `export const ARowSchema = RowSchema.partial().extend({ a: z.string() });
         export type ARowDTO = z.input<typeof ARowSchema>;
         export const BRowSchema = RowSchema.pick({ id: true }).strict();
         export type BRowDTO = z.input<typeof BRowSchema>;
         export const CRowSchema = z.object({}).partial();
         export type CRowDTO = z.input<typeof CRowSchema>;`,
    );
    expect(r005.check(p)).toEqual([]);
});

test("R005: flags a wire-named re-export from a BE path", () => {
    const p = schema(
        `export { RequestPlantSchema, type RequestPlantDTO } from "../other/other.schema.js";`,
    );
    const v = r005.check(p);
    expect(v).toHaveLength(1);
    expect(v[0]!.message).toContain("RequestPlantSchema");
    expect(v[0]!.message).toContain("../other/other.schema.js");
});

test("R005: flags a re-export whose alias or original name is wire-named", () => {
    const p = schema(
        `export { PlantRowSchema as ResponsePlantSchema } from "./plant.js";
         export { QueryPlantSchema as PlantQuery } from "./plant.js";
         export type { ParamPlantSchema } from "../plant.js";`,
    );
    const v = r005.check(p);
    expect(v).toHaveLength(3);
});

test("R005: passes wire-named re-exports from @hris/shared, including RequestCreate*/RequestUpdate*", () => {
    const p = schema(
        `export {
             RequestCreateItemFGSchema,
             RequestUpdateItemFGSchema,
             type RequestCreateItemFGDTO,
         } from "@hris/shared/item/fg/fg.schema";
         export { ResponsePlantSchema } from "@hris/shared";
         export { QueryPlantSchema as QueryPlantSchema2 } from "@hris/shared/plant/plant.schema";
         export * from "@hris/shared/plant/plant.schema";`,
    );
    expect(r005.check(p)).toEqual([]);
});

test("R005: flags a re-export from a package that only starts with the name @hris/shared", () => {
    const p = schema(`export { RequestPlantSchema } from "@hris/shared-fork/plant.schema";`);
    expect(r005.check(p)).toHaveLength(1);
});

test("R005: passes non-wire re-exports from BE paths (job schemas, queue types)", () => {
    const p = schema(
        `export { FragranceSheetRowSchema, type FragranceSheetJobDTO } from "../../sheet/sheet.schema.js";
         export type { FGSheetRecordSyncJobDTO } from "../../../../../queues/fg-sheet.queue.js";
         export * from "../common.js";`,
    );
    expect(r005.check(p)).toEqual([]);
});

test("R005: does not read files that are not *.schema.ts", () => {
    const p = new Project({ useInMemoryFileSystem: true });
    p.createSourceFile(
        "src/modules/application/user/user.service.ts",
        `export const RequestUserSchema = z.object({}); export { RequestAnotherSchema } from "./x.js";`,
    );
    expect(r005.check(p)).toEqual([]);
});

test("R005: sees through .describe() and .meta() in a local derivative", () => {
    const p = schema(
        `export const ARowSchema = RowSchema.partial().describe("x");
         export type ARowDTO = z.input<typeof ARowSchema>;
         export const BRowSchema = RowSchema.meta({}).pick({ a: true });
         export type BRowDTO = z.input<typeof BRowSchema>;`,
    );
    const v = r005.check(p);
    expect(v).toHaveLength(2);
    expect(v[0]!.message).toContain("RowSchema.partial()");
    expect(v[0]!.message).not.toContain("describe");
    expect(v[1]!.message).toContain("RowSchema.pick()");
    expect(v[1]!.message).not.toContain("meta");
});

test("R005: passes .describe() or .meta() alone, and a chain that still has .strict()", () => {
    const p = schema(
        `export const ARowSchema = RowSchema.describe("x");
         export type ARowDTO = z.input<typeof ARowSchema>;
         export const BRowSchema = RowSchema.meta({}).describe("x");
         export type BRowDTO = z.input<typeof BRowSchema>;
         export const CRowSchema = RowSchema.partial().strict();
         export type CRowDTO = z.input<typeof CRowSchema>;`,
    );
    expect(r005.check(p)).toEqual([]);
});
