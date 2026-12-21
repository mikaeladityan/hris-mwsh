import { test, expect } from "bun:test";
import { Project } from "ts-morph";
import { r010 } from "../../../scripts/conventions/r010-raw-sql-utc-now.js";

const source = (path: string, code: string): Project => {
    const p = new Project({ useInMemoryFileSystem: true });
    p.createSourceFile(path, code);
    return p;
};

const service = (code: string): Project => source("src/modules/application/inventory/rm/stock/stock.service.ts", code);

test("R010: passes NOW() AT TIME ZONE 'UTC' in tagged SQL and Date.now() in code", () => {
    const p = service(
        "const a = sql`UPDATE t SET updated_at = NOW() AT TIME ZONE 'UTC'`;\n" +
        "const b = sql`INSERT INTO t (x) VALUES (now()  at time zone 'utc')`;\n" +
        "const c = Date.now();",
    );
    expect(r010.check(p)).toEqual([]);
});

test("R010: flags bare NOW(), now(), CURRENT_TIMESTAMP, and LOCALTIMESTAMP in SQL text", () => {
    const p = service(
        "const a = sql`UPDATE t SET updated_at = NOW()`;\n" +
        "const b = sql`INSERT INTO t (x, y) VALUES (${1}, now())`;\n" +
        "const c = Prisma.sql`SET updated_at = CURRENT_TIMESTAMP`;\n" +
        "const d = \"UPDATE t SET updated_at = localtimestamp\";",
    );
    const v = r010.check(p);
    expect(v.map((item) => item.line)).toEqual([1, 2, 3, 4]);
    expect(v[0]!.rule).toBe("R010");
    expect(v[0]!.message).toContain("AT TIME ZONE 'UTC'");
});

test("R010: ignores test files and comments", () => {
    const p = new Project({ useInMemoryFileSystem: true });
    p.createSourceFile("src/test/inventory/stock.test.ts", "const a = sql`SELECT NOW()`;");
    p.createSourceFile("src/modules/application/x/x.service.ts", "// NOW() writes the session zone\nconst a = 1;");
    expect(r010.check(p)).toEqual([]);
});

test("R010: flags a session-zone clock passed through an interpolated Prisma.raw", () => {
    const p = service(
        "const a = Prisma.sql`UPDATE t SET updated_at = ${Prisma.raw(\"NOW()\")}`;\n" +
        "const b = Prisma.sql`UPDATE t SET updated_at = ${Prisma.raw(\"NOW() AT TIME ZONE 'UTC'\")}`;",
    );
    expect(r010.check(p).map((item) => item.line)).toEqual([1]);
});
