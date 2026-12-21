// P1 (rule A09): pure calculation files do no I/O and read no clock.
// Why: formulas stay deterministic, so golden tests stay stable.
// ArchUnitTS cannot check external imports (hono, bullmq), so P1 parses each file
// with the TypeScript AST. Comments and strings never count (L296).
// Pass dates and database values to these files as arguments.
import { test, expect, describe } from "bun:test";
import ts from "typescript";

// Pure calculation files outside the `*.calc.utils.ts` name. Add a file here when it holds a formula.
const EXPLICIT_FILES: string[] = [];

const FORBIDDEN_PATH = /(?:^|\/)config\/(?:prisma|redis|queue|env)(?:\.js|\.ts)?$/;
const FORBIDDEN_PACKAGE =
    /^(?:hono|react|react-dom|bullmq|ioredis|pg|@prisma\/adapter-pg|googleapis)(?:\/|$)/;
const FORBIDDEN_RELATIVE = /\.(?:service|shared|route|controller|queue)(?:\.js|\.ts)?$/;

function isForbiddenSpecifier(spec: string): boolean {
    if (FORBIDDEN_PATH.test(spec)) return true;
    if (FORBIDDEN_PACKAGE.test(spec)) return true;
    if (spec.includes("lib/s3") || spec.includes("apps/web")) return true;
    return spec.startsWith(".") && FORBIDDEN_RELATIVE.test(spec);
}

// Parses the source with the TypeScript AST, so comments and strings never count (L296).
// Value imports and re-exports only: type-only statements are skipped.
function findPurityViolations(source: string): string[] {
    const file = ts.createSourceFile(
        "x.ts",
        source,
        ts.ScriptTarget.Latest,
        true,
        ts.ScriptKind.TS,
    );
    const violations: string[] = [];
    const checkSpecifier = (spec: string) => {
        if (isForbiddenSpecifier(spec)) {
            violations.push(`forbidden import "${spec}"`);
        }
    };
    const isDate = (node: ts.Expression) => ts.isIdentifier(node) && node.text === "Date";

    const visit = (node: ts.Node): void => {
        if (ts.isImportDeclaration(node) && ts.isStringLiteral(node.moduleSpecifier)) {
            const clause = node.importClause;
            const bindings = clause?.namedBindings;
            const allNamedTypeOnly =
                !!clause &&
                !clause.name &&
                !!bindings &&
                ts.isNamedImports(bindings) &&
                bindings.elements.length > 0 &&
                bindings.elements.every((el) => el.isTypeOnly);
            if (!clause?.isTypeOnly && !allNamedTypeOnly) {
                checkSpecifier(node.moduleSpecifier.text);
            }
        } else if (
            ts.isExportDeclaration(node) &&
            node.moduleSpecifier &&
            ts.isStringLiteral(node.moduleSpecifier)
        ) {
            const bindings = node.exportClause;
            const allNamedTypeOnly =
                !!bindings &&
                ts.isNamedExports(bindings) &&
                bindings.elements.length > 0 &&
                bindings.elements.every((el) => el.isTypeOnly);
            if (!node.isTypeOnly && !allNamedTypeOnly) {
                checkSpecifier(node.moduleSpecifier.text);
            }
        } else if (
            ts.isImportEqualsDeclaration(node) &&
            !node.isTypeOnly &&
            ts.isExternalModuleReference(node.moduleReference) &&
            ts.isStringLiteral(node.moduleReference.expression)
        ) {
            checkSpecifier(node.moduleReference.expression.text);
        } else if (ts.isCallExpression(node)) {
            const callee = node.expression;
            const first = node.arguments[0];
            if (callee.kind === ts.SyntaxKind.ImportKeyword && first && ts.isStringLiteral(first)) {
                checkSpecifier(first.text);
            } else if (isDate(callee)) {
                violations.push("clock read: Date()");
            } else if (
                ts.isPropertyAccessExpression(callee) &&
                isDate(callee.expression) &&
                callee.name.text === "now"
            ) {
                violations.push("clock read: Date.now()");
            }
        } else if (ts.isNewExpression(node) && isDate(node.expression)) {
            if (!node.arguments || node.arguments.length === 0) {
                violations.push("clock read: new Date()");
            }
        }
        ts.forEachChild(node, visit);
    };
    visit(file);
    return violations;
}

describe("P1 detector", () => {
    const rejects: Array<[string, string]> = [
        ["config/prisma", `import { prisma } from "../../config/prisma.js";`],
        ["config/redis", `import { redis } from "../config/redis";`],
        ["hono", `import { Hono } from "hono";`],
        ["bullmq", `import { Queue } from "bullmq";`],
        ["*.service", `import { x } from "./a.service.js";`],
        ["*.shared", `import { x } from "./a.shared.js";`],
        ["apps/web", `import { x } from "../../../web/apps/web/src/a";`],
        ["new Date()", `const d = new Date( );`],
        ["Date.now()", `const t = Date.now();`],
        [
            "multi-line import",
            `import {\n  prisma,\n  other,\n} from "../config/prisma.js";`,
        ],
        ["re-export", `export { prisma } from "../config/prisma.js";`],
        ["dynamic import", `const m = await import("bullmq");`],
        ["block comment with semicolon", `import /* ; */ { Hono } from "hono";`],
        ["Date() without new", `const d = Date();`],
        ["export star", `export * from "../config/prisma.js";`],
        ["default plus named import", `import x, { y } from "bullmq";`],
        [
            "mixed type and value specifiers",
            `import { type A, B } from "./a.shared.js";`,
        ],
        ["import-equals require", `import Foo = require("../config/prisma.js");`],
    ];
    for (const [name, source] of rejects) {
        test(`rejects ${name}`, () => {
            expect(findPurityViolations(source).length).toBeGreaterThan(0);
        });
    }

    const allows: Array<[string, string]> = [
        ["@prisma/client", `import { Prisma } from "@prisma/client";`],
        ["type import", `import type { X } from "./a.shared.js";`],
        ["@hris/shared", `import { A } from "@hris/shared/forecast";`],
        ["new Date(value)", `const d = new Date(time);`],
        ["pure relative file", `import { AppError } from "../errors.js";`],
        ["import text in a string", `const note = 'import { Hono } from "hono";';`],
        ["clock text in a block comment", `/* const d = new Date(); */ export const x = 1;`],
        [
            "all-type specifiers",
            `import { type A, type B } from "./a.shared.js";`,
        ],
        ["type re-export", `export type { A } from "./a.shared.js";`],
        [
            "type-only import-equals",
            `import type Foo = require("../config/prisma.js");`,
        ],
    ];
    for (const [name, source] of allows) {
        test(`allows ${name}`, () => {
            expect(findPurityViolations(source)).toEqual([]);
        });
    }
});

test("P1: pure calculation files do no I/O and read no clock", async () => {
    const files = new Set<string>(EXPLICIT_FILES);
    for await (const path of new Bun.Glob("src/**/*.calc.utils.ts").scan(".")) {
        files.add(path);
    }

    const offenders: string[] = [];
    for (const path of EXPLICIT_FILES) {
        expect(await Bun.file(path).exists(), `${path} must exist`).toBe(true);
    }
    for (const path of [...files].sort()) {
        const source = await Bun.file(path).text();
        for (const message of findPurityViolations(source)) {
            offenders.push(`${path}: ${message}`);
        }
    }

    expect(offenders).toEqual([]);
});
