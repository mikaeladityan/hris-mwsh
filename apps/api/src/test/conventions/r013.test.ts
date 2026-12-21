import { test, expect } from "bun:test";
import { ModuleKind, ModuleResolutionKind, Project, SyntaxKind } from "ts-morph";
import { type ConventionRule } from "../../../scripts/conventions/_shared.js";
import {
    makeR013,
    prismaDecimalResolves,
    type R013Excluded,
    type R013Exempt,
} from "../../../scripts/conventions/r013-decimal-rounding.js";

const project = (files: Record<string, string>): Project => {
    const p = new Project({
        useInMemoryFileSystem: true,
        compilerOptions: { module: ModuleKind.NodeNext, moduleResolution: ModuleResolutionKind.NodeNext },
    });
    for (const [path, code] of Object.entries(files)) p.createSourceFile(path, code);
    return p;
};

const PURCHASE = "/src/modules/application/purchase/";
const PILOT = "/src/modules/application/purchase/po/po.fixture.ts";
const OTHER = "/src/modules/application/purchase/po/po.other.ts";
const TRACKING = "/src/modules/application/purchase/tracking/tracking.shared.ts";
const RULE_FILE = "scripts/conventions/r013-decimal-rounding.ts";

// Prisma.Decimal stand-in: a declared class, so no Prisma client is needed.
const DECIMAL =
    "declare namespace Prisma {\n" +
    "  class Decimal {\n" +
    "    constructor(value: string | number);\n" +
    "    plus(other: Decimal): Decimal;\n" +
    "    toFixed(digits?: number): string;\n" +
    "  }\n" +
    "}\n";

const APP = "/src/modules/application/";

const rule = (
    exempt: readonly R013Exempt[] = [],
    scopes: readonly string[] = [PURCHASE],
    excluded: readonly R013Excluded[] = [],
    decimalResolves: (p: Project) => boolean = () => true,
): ConventionRule => makeR013({ exempt, scopes, excluded, decimalResolves });

interface Found {
    rule: string;
    file: string;
    line: number;
}

const found = (r: ConventionRule, files: Record<string, string>): Found[] =>
    r.check(project(files)).map(({ rule: id, file, line }) => ({ rule: id, file, line }));

test("R013: the in-memory project resolves the global Math declaration", () => {
    const p = project({ [PILOT]: "export const m = Math;\n" });
    const math = p
        .getSourceFileOrThrow(PILOT)
        .getDescendantsOfKind(SyntaxKind.Identifier)
        .find((id) => id.getText() === "Math");
    const declarationFiles = (math?.getSymbol()?.getDeclarations() ?? []).map((d) => d.getSourceFile().getBaseName());
    expect(declarationFiles.some((name) => name.startsWith("lib."))).toBe(true);
});

test("R013: flags Math.round in a purchase file (AC1)", () => {
    expect(
        found(rule(), {
            [PILOT]: "declare const amount: number;\nexport const total = Math.round(amount * 100) / 100;\n",
        }),
    ).toEqual([{ rule: "R013", file: PILOT, line: 2 }]);
});

test("R013: flags Number#toFixed on a number receiver (AC2)", () => {
    expect(
        found(rule(), {
            [PILOT]: "declare const value: string;\nexport const text = Number(value).toFixed(2);\n",
        }),
    ).toEqual([{ rule: "R013", file: PILOT, line: 2 }]);
});

test("R013: passes Decimal#toFixed on a Prisma.Decimal receiver (AC3)", () => {
    expect(
        found(rule(), {
            [PILOT]: DECIMAL + "declare const value: string;\nexport const text = new Prisma.Decimal(value).toFixed(2);\n",
        }),
    ).toEqual([]);
});

test("R013: passes the allowlisted file and flags the same call in another purchase file (AC4)", () => {
    const days = "export const days = (a: Date, b: Date): number => Math.round((b.getTime() - a.getTime()) / 86400000);\n";
    const entry: R013Exempt = {
        file: "purchase/tracking/tracking.shared.ts",
        member: "round",
        reason: "whole days between dates",
    };
    expect(found(rule([entry]), { [TRACKING]: days, [OTHER]: days })).toEqual([
        { rule: "R013", file: OTHER, line: 1 },
    ]);
});

test("R013: passes Math.ceil outside the enforced scope (AC5)", () => {
    expect(
        found(rule(), {
            "/src/modules/application/inventory/fg/batch.ts":
                "declare const ids: string[];\nexport const chunks = Math.ceil(ids.length / 1000);\n",
        }),
    ).toEqual([]);
});

test("R013: flags the reference when Math.round is aliased (AC6)", () => {
    expect(found(rule(), { [PILOT]: "const r = Math.round;\nexport const x = r(1.5);\n" })).toEqual([
        { rule: "R013", file: PILOT, line: 1 },
    ]);
});

test("R013: never reports Decimal arithmetic or Decimal#toFixed (AC9)", () => {
    expect(
        found(rule(), {
            [PILOT]:
                DECIMAL +
                "declare const a: Prisma.Decimal;\ndeclare const b: Prisma.Decimal;\n" +
                "export const sum = a.plus(b).toFixed(2);\n",
        }),
    ).toEqual([]);
});

test("R013: passes Math.round in lib/planning outside the enforced scope (AC11)", () => {
    expect(
        found(rule(), {
            "/src/lib/planning/forecast.formula.utils.ts": "declare const days: number;\nexport const weeks = Math.round(days / 7);\n",
        }),
    ).toEqual([]);
});

test("R013: passes float arithmetic without a rounding call (AC12)", () => {
    expect(
        found(rule(), {
            [PILOT]:
                DECIMAL +
                "declare const d: Prisma.Decimal;\ndeclare const rate: number;\n" +
                "export const amount = Number(d) * rate;\n",
        }),
    ).toEqual([]);
});

test("R013: flags an allowlist entry with an empty reason (AB1)", () => {
    const entry: R013Exempt = { file: "purchase/po/po.fixture.ts", member: "round", reason: "  " };
    expect(
        found(rule([entry]), {
            [PILOT]: "declare const amount: number;\nexport const total = Math.round(amount * 100) / 100;\n",
        }),
    ).toEqual([
        { rule: "R013", file: PILOT, line: 2 },
        { rule: "R013", file: RULE_FILE, line: 0 },
    ]);
});

test("R013: flags a stale allowlist entry that matches no reference (AB1)", () => {
    const entry: R013Exempt = {
        file: "purchase/po/po.fixture.ts",
        member: "round",
        reason: "whole days between dates",
    };
    expect(found(rule([entry]), { [PILOT]: "export const n = 1;\n" })).toEqual([
        { rule: "R013", file: RULE_FILE, line: 0 },
    ]);
});

test("R013: flags the reference when Math.floor is aliased (AB2)", () => {
    expect(found(rule(), { [PILOT]: "const f = Math.floor;\nexport const g = f(2.5);\n" })).toEqual([
        { rule: "R013", file: PILOT, line: 1 },
    ]);
});

test("R013: flags the destructured member of Math (AB2)", () => {
    expect(found(rule(), { [PILOT]: "const { round } = Math;\nexport const h = round(2.5);\n" })).toEqual([
        { rule: "R013", file: PILOT, line: 1 },
    ]);
});

test("R013: ignores a local Math binding that is not the global declaration", () => {
    expect(
        found(rule(), {
            [PILOT]: "const Math = { round: (x: number): number => x };\nexport const y = Math.round(2.5);\n",
        }),
    ).toEqual([]);
});

test("R013: flags Math with a string literal element access (F1)", () => {
    expect(
        found(rule(), {
            [PILOT]:
                "declare const x: number;\nexport const a = Math[\"round\"](x);\nexport const b = Math['floor'](x);\n",
        }),
    ).toEqual([
        { rule: "R013", file: PILOT, line: 2 },
        { rule: "R013", file: PILOT, line: 3 },
    ]);
});

test("R013: flags Math.round reached through globalThis (F1)", () => {
    expect(
        found(rule(), {
            [PILOT]: "declare const x: number;\nexport const a = globalThis.Math.round(x);\n",
        }),
    ).toEqual([{ rule: "R013", file: PILOT, line: 2 }]);
});

test("R013: flags Math behind parentheses and a non-null assertion (F1)", () => {
    expect(
        found(rule(), {
            [PILOT]:
                "declare const x: number;\nexport const a = (Math).round(x);\nexport const b = (Math)!.ceil(x);\n",
        }),
    ).toEqual([
        { rule: "R013", file: PILOT, line: 2 },
        { rule: "R013", file: PILOT, line: 3 },
    ]);
});

test("R013: flags Number.prototype.toFixed through call and apply (F1)", () => {
    expect(
        found(rule(), {
            [PILOT]:
                "declare const x: number;\nexport const a = Number.prototype.toFixed.call(x, 2);\n" +
                "export const b = Number.prototype.toFixed.apply(x, [2]);\n",
        }),
    ).toEqual([
        { rule: "R013", file: PILOT, line: 2 },
        { rule: "R013", file: PILOT, line: 3 },
    ]);
});

test("R013: flags toFixed on an any receiver (F1)", () => {
    expect(
        found(rule(), {
            [PILOT]: "declare const v: any;\nexport const a = v.toFixed(2);\n",
        }),
    ).toEqual([{ rule: "R013", file: PILOT, line: 2 }]);
});

test("R013: passes Decimal#toFixed reached through Prisma.Decimal.prototype.call (F1)", () => {
    expect(
        found(rule(), {
            [PILOT]:
                DECIMAL +
                "declare const d: Prisma.Decimal;\nexport const a = Prisma.Decimal.prototype.toFixed.call(d, 2);\n",
        }),
    ).toEqual([]);
});

const FG_FILE = `${APP}inventory/fg/fg.service.ts`;
const ROUND_X = "declare const x: number;\nexport const y = Math.round(x);\n";
const PLANNING_REASON = "approved planning formulas (ADR 0016 Decision 1)";

test("R013: flags Math.round in application code outside purchase (AC1)", () => {
    expect(found(rule([], [APP]), { [FG_FILE]: ROUND_X })).toEqual([
        { rule: "R013", file: FG_FILE, line: 2 },
    ]);
});

test("R013: passes rounding in the excluded forecast and prodev folders (AC2)", () => {
    expect(
        found(rule([], [APP], [{ folder: "forecast/", reason: PLANNING_REASON }, { folder: "prodev/", reason: PLANNING_REASON }]), {
            [`${APP}forecast/x.ts`]: ROUND_X,
            [`${APP}prodev/x.ts`]: ROUND_X,
        }),
    ).toEqual([]);
});

test("R013: reports an excluded folder that matches no file on the rule file (AC4)", () => {
    expect(
        found(rule([], [APP], [{ folder: "reports/", reason: PLANNING_REASON }]), {
            [FG_FILE]: "export const n = 1;\n",
        }),
    ).toEqual([{ rule: "R013", file: RULE_FILE, line: 0 }]);
});

test("R013: reports an excluded entry with an empty reason on the rule file (AC4)", () => {
    expect(
        found(rule([], [APP], [{ folder: "forecast/", reason: "  " }]), {
            [`${APP}forecast/x.ts`]: "export const n = 1;\n",
        }),
    ).toEqual([{ rule: "R013", file: RULE_FILE, line: 0 }]);
});

test("R013: passes an exempt call in one application file and reports it in another (AC7)", () => {
    const entry: R013Exempt = {
        file: "inventory/fg/sheet/sheet.service.ts",
        member: "round",
        reason: "job progress percent",
    };
    expect(
        found(rule([entry], [APP]), {
            [`${APP}inventory/fg/sheet/sheet.service.ts`]: ROUND_X,
            [`${APP}inventory/rm/rm.service.ts`]: ROUND_X,
        }),
    ).toEqual([{ rule: "R013", file: `${APP}inventory/rm/rm.service.ts`, line: 2 }]);
});

const ANY_TO_FIXED = "declare const v: any;\nexport const a = v.toFixed(2);\nexport const b = v.toFixed(2);\n";

test("R013: reports one setup violation, not each toFixed on an any receiver (AC11)", () => {
    expect(found(rule([], [PURCHASE], [], () => false), { [PILOT]: ANY_TO_FIXED })).toEqual([
        { rule: "R013", file: RULE_FILE, line: 0 },
    ]);
});

test("R013: keeps the Math report next to the setup violation (AC11)", () => {
    expect(
        found(rule([], [PURCHASE], [], () => false), {
            [PILOT]: ANY_TO_FIXED + "declare const x: number;\nexport const y = Math.round(x);\n",
        }),
    ).toEqual([
        { rule: "R013", file: RULE_FILE, line: 0 },
        { rule: "R013", file: PILOT, line: 5 },
    ]);
});

test("R013: still reports toFixed on a number receiver when Prisma.Decimal does not resolve", () => {
    expect(
        found(rule([], [PURCHASE], [], () => false), {
            [PILOT]: "declare const n: number;\nexport const t = n.toFixed(2);\n",
        }),
    ).toEqual([
        { rule: "R013", file: RULE_FILE, line: 0 },
        { rule: "R013", file: PILOT, line: 2 },
    ]);
});

const PROBE = "/src/__r013_decimal_probe__.ts";

// A generated `@prisma/client` in the in-memory file system: `Prisma.Decimal` is a declared class.
const withPrismaClient = (p: Project, root = ""): Project => {
    const fs = p.getFileSystem();
    const pkg = `${root}/node_modules/@prisma/client`;
    fs.writeFileSync(`${pkg}/package.json`, JSON.stringify({ name: "@prisma/client", types: "index.d.ts" }));
    fs.writeFileSync(
        `${pkg}/index.d.ts`,
        "export declare namespace Prisma {\n  class Decimal {\n    toFixed(digits?: number): string;\n  }\n}\n",
    );
    return p;
};

test("R013: prismaDecimalResolves is false when @prisma/client is not generated (BR7)", () => {
    const p = project({ [PILOT]: "export const n = 1;\n" });
    expect(prismaDecimalResolves(p)).toBe(false);
    expect(p.getSourceFile(PROBE)).toBeUndefined();
});

test("R013: prismaDecimalResolves is true when Prisma.Decimal has a declared type (BR7)", () => {
    const p = withPrismaClient(project({ [PILOT]: "export const n = 1;\n" }));
    expect(prismaDecimalResolves(p)).toBe(true);
    expect(p.getSourceFile(PROBE)).toBeUndefined();
});

test("R013: prismaDecimalResolves is false when the project has no production file (BR7)", () => {
    expect(prismaDecimalResolves(project({}))).toBe(false);
});

test("R013: prismaDecimalResolves probes next to the API module code, not the first production file (BR7)", () => {
    const p = withPrismaClient(
        project({
            "/packages/shared/src/enums.ts": "export const n = 1;\n",
            "/apps/api/src/modules/application/purchase/po/po.fixture.ts": "export const m = 1;\n",
        }),
        "/apps/api",
    );
    expect(prismaDecimalResolves(p)).toBe(true);
    expect(p.getSourceFile("/apps/api/src/__r013_decimal_probe__.ts")).toBeUndefined();
});
