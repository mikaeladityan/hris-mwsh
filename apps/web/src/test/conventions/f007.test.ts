import { test, expect } from "vitest";
import { Project } from "ts-morph";
import { f007 } from "../../../scripts/conventions/f007-no-coerce.js";

const source = (path: string, code: string): Project => {
    const p = new Project({ useInMemoryFileSystem: true });
    p.createSourceFile(path, code);
    return p;
};

const schema = (code: string): Project =>
    source("src/features/purchase/po/po.schema.ts", code);

test("F007: passes when FE-only schema is strict", () => {
    const p = schema(
        `import { z } from "zod";
         import { RequestUnitSchema } from "@hris/shared/master/unit/unit.schema";
         export const RequestUnitFormSchema = RequestUnitSchema.extend({ confirm: z.string() });`,
    );
    expect(f007.check(p)).toEqual([]);
});

test("F007: flags z.coerce.* in FE-only schema", () => {
    const p = schema(
        `import { z } from "zod";
         export const FilterSchema = z.object({ page: z.coerce.number().int().default(1) });`,
    );
    const v = f007.check(p);
    expect(v).toHaveLength(1);
    expect(v[0]!.rule).toBe("F007");
    expect(v[0]!.message).toContain("z.coerce");
});

test("F007: flags aliased zod coerce in a non-schema production component", () => {
    const p = source(
        "src/features/purchase/po/components/filter.tsx",
        `import { z as zod } from "zod";
         export const page = zod["coerce"].number();`,
    );
    expect(f007.check(p)).toHaveLength(1);
});

test("F007: ignores unrelated object.coerce", () => {
    const p = source(
        "src/app/index.tsx",
        `const object = { coerce: { number: () => 1 } };
         export const page = object.coerce.number();`,
    );
    expect(f007.check(p)).toEqual([]);
});

test("F007: ignores shadowed zod bindings and excluded sources", () => {
    const p = new Project({ useInMemoryFileSystem: true });
    p.createSourceFile(
        "src/helper.tsx",
        `import { z } from "zod";
         export const parse = (z: { coerce: { number(): number } }) => z.coerce.number();`,
    );
    p.createSourceFile(
        "src/helper.spec.tsx",
        `import { z } from "zod"; z.coerce.number();`,
    );
    p.createSourceFile(
        "src/routeTree.gen.ts",
        `import { z } from "zod"; z.coerce.number();`,
    );
    expect(f007.check(p)).toEqual([]);
});
