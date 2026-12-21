import { test, expect } from "bun:test";
import { Project } from "ts-morph";
import { r009 } from "../../../scripts/conventions/r009-no-coerce.js";

const source = (path: string, code: string): Project => {
    const p = new Project({ useInMemoryFileSystem: true });
    p.createSourceFile(path, code);
    return p;
};

const schema = (code: string): Project =>
    source("src/modules/application/user/user.schema.ts", code);

test("R009: passes when schema uses strict types", () => {
    const p = schema(
        `import { z } from "zod";
         export const RequestUserSchema = z.object({ age: z.number() });
         export const ResponseUserSchema = z.object({ created_at: z.string().transform((s) => new Date(s)) });`,
    );
    expect(r009.check(p)).toEqual([]);
});

test("R009: flags z.coerce.number()", () => {
    const p = schema(
        `import { z } from "zod";
         export const ParamUserSchema = z.object({ id: z.coerce.number().int().positive() });`,
    );
    const v = r009.check(p);
    expect(v).toHaveLength(1);
    expect(v[0]!.rule).toBe("R009");
    expect(v[0]!.message).toContain("z.coerce");
});

test("R009: flags z.coerce.date() and nested coerce inside preprocess", () => {
    const p = schema(
        `import { z } from "zod";
         const emptyToNull = (v: unknown) => v;
         export const QueryUserSchema = z.object({
             page: z.coerce.number().int().default(1),
             when: z.coerce.date(),
             lat: z.preprocess(emptyToNull, z.coerce.number().nullable()),
         });`,
    );
    const v = r009.check(p);
    expect(v).toHaveLength(3);
});

test("R009: flags aliased zod coerce in a non-schema production file", () => {
    const p = source(
        "src/modules/application/user/user.helper.ts",
        `import { z as zod } from "zod";
         export const page = zod["coerce"].number();`,
    );
    expect(r009.check(p)).toHaveLength(1);
});

test("R009: ignores unrelated object.coerce", () => {
    const p = source(
        "src/modules/application/user/user.route.ts",
        `const object = { coerce: { number: () => 1 } };
         export const page = object.coerce.number();`,
    );
    expect(r009.check(p)).toEqual([]);
});

test("R009: ignores shadowed zod bindings and excluded sources", () => {
    const p = new Project({ useInMemoryFileSystem: true });
    p.createSourceFile(
        "src/helper.ts",
        `import { z } from "zod";
         export const parse = (z: { coerce: { number(): number } }) => z.coerce.number();`,
    );
    p.createSourceFile(
        "src/test/helper.ts",
        `import { z } from "zod"; z.coerce.number();`,
    );
    p.createSourceFile(
        "src/generated/routes.gen.ts",
        `import { z } from "zod"; z.coerce.number();`,
    );
    expect(r009.check(p)).toEqual([]);
});
