import {
    Node,
    type ElementAccessExpression,
    type Project,
    type PropertyAccessExpression,
    type SourceFile,
} from "ts-morph";
import { type ConventionRule, type Violation, productionSourceFiles, violation } from "./_shared.js";

export interface R013Exempt {
    file: string;
    member: string;
    reason: string;
}

// A folder of src/modules/application/ that R013 skips (ADR 0017 Decision 1). `folder` ends with "/".
export interface R013Excluded {
    folder: string;
    reason: string;
}

export interface R013Config {
    exempt: readonly R013Exempt[];
    scopes: readonly string[];
    excluded: readonly R013Excluded[];
    // Tells whether `Prisma.Decimal` resolves in the project (BR7). Tests pass a fixed answer.
    decimalResolves: (project: Project) => boolean;
}

// Exemptions for R013 (as R002_EXEMPT). `file` is relative to `src/modules/application/`.
// Each entry needs a reason. An entry that matches no reference is an error.
export const R013_EXEMPT: readonly R013Exempt[] = [
    // me/act-as/act-as.service.ts:68 floors a token time to live in whole seconds.
    {
        file: "me/act-as/act-as.service.ts",
        member: "floor",
        reason: "token time to live in whole seconds",
    },
];

// Enforced scope: all application code (ADR 0017 Decision 1). The folders of R013_EXCLUDED_SCOPES are skipped.
export const R013_SCOPES: readonly string[] = ["/src/modules/application/"];

// Folders that R013 skips. A folder that matches no file is an error (BR2, ADR 0016 Decision 1).
export const R013_EXCLUDED_SCOPES: readonly R013Excluded[] = [];

const APP_PREFIX = "/src/modules/application/";
const RULE_FILE = "scripts/conventions/r013-decimal-rounding.ts";
const ROUNDING_MEMBERS = new Set(["round", "floor", "ceil", "trunc"]);

// Parentheses and non-null assertions do not change the value, so they are skipped (F1).
const unwrap = (node: Node): Node => {
    let current = node;
    while (Node.isParenthesizedExpression(current) || Node.isNonNullExpression(current)) {
        current = current.getExpression();
    }
    return current;
};

// `Math` counts only when its declaration is the global one from a TypeScript lib file (N1, L075).
const isGlobalMathIdentifier = (node: Node): boolean => {
    if (!Node.isIdentifier(node) || node.getText() !== "Math") return false;
    return (node.getSymbol()?.getDeclarations() ?? []).some((decl) => {
        const file = decl.getSourceFile();
        return file.isDeclarationFile() && file.getBaseName().startsWith("lib.");
    });
};

// The global Math object: `Math` or `globalThis.Math`, behind any parentheses or `!` (F1).
const isGlobalMath = (node: Node | undefined): boolean => {
    if (node === undefined) return false;
    const target = unwrap(node);
    if (Node.isPropertyAccessExpression(target)) {
        return target.getName() === "Math" && unwrap(target.getExpression()).getText() === "globalThis";
    }
    return isGlobalMathIdentifier(target);
};

// The static name of `x.name` or `x["name"]`. A computed key such as `x[key]` has no static name (F1).
const staticMemberName = (node: PropertyAccessExpression | ElementAccessExpression): string | undefined => {
    if (Node.isPropertyAccessExpression(node)) return node.getName();
    const arg = node.getArgumentExpression();
    return arg !== undefined && Node.isStringLiteral(arg) ? arg.getLiteralValue() : undefined;
};

// `Math.<member>` or `Math["<member>"]` with a rounding member, on the global Math object (BR5, F1).
const mathRoundingMember = (node: Node): string | undefined => {
    if (!Node.isPropertyAccessExpression(node) && !Node.isElementAccessExpression(node)) return undefined;
    const member = staticMemberName(node);
    if (member === undefined || !ROUNDING_MEMBERS.has(member)) return undefined;
    return isGlobalMath(node.getExpression()) ? member : undefined;
};

// `Number.prototype.toFixed` as a property access. It covers `.call` and `.apply` (F1).
const isNumberPrototypeToFixed = (node: PropertyAccessExpression): boolean => {
    if (node.getName() !== "toFixed") return false;
    const proto = unwrap(node.getExpression());
    if (!Node.isPropertyAccessExpression(proto) || proto.getName() !== "prototype") return false;
    const owner = unwrap(proto.getExpression());
    return Node.isIdentifier(owner) && owner.getText() === "Number";
};

// A `toFixed` receiver counts when its type is a number, a number literal, or `any` (N1, F1). Without
// `Prisma.Decimal` every `any` receiver is skipped: the setup violation reports that gap once (BR7).
const isNumberReceiver = (node: Node, decimalOk: boolean): boolean => {
    const type = node.getType();
    return type.isNumber() || type.isNumberLiteral() || (decimalOk && type.isAny());
};

interface Reference {
    node: Node;
    member: string;
}

// The rounding references of one file: `Math.<member>` (also `Math["<member>"]`), a destructured `Math` member,
// `Number.prototype.toFixed` as a reference, and a `toFixed` call.
const references = (sf: SourceFile, decimalOk: boolean): Reference[] => {
    const found: Reference[] = [];
    sf.forEachDescendant((node) => {
        const mathMember = mathRoundingMember(node);
        if (mathMember !== undefined) found.push({ node, member: mathMember });
        if (Node.isPropertyAccessExpression(node) && isNumberPrototypeToFixed(node)) {
            found.push({ node, member: "toFixed" });
        }
        if (Node.isBindingElement(node)) {
            const pattern = node.getParent();
            const declaration = pattern?.getParent();
            if (
                Node.isObjectBindingPattern(pattern) &&
                Node.isVariableDeclaration(declaration) &&
                isGlobalMath(declaration.getInitializer())
            ) {
                const member = node.getPropertyNameNode()?.getText() ?? node.getName();
                if (ROUNDING_MEMBERS.has(member)) found.push({ node, member });
            }
        }
        if (Node.isCallExpression(node)) {
            const callee = node.getExpression();
            if (
                Node.isPropertyAccessExpression(callee) &&
                callee.getName() === "toFixed" &&
                isNumberReceiver(callee.getExpression(), decimalOk)
            ) {
                found.push({ node, member: "toFixed" });
            }
        }
    });
    return found;
};

const messageFor = (member: string): string =>
    member === "toFixed"
        ? "Number#toFixed is not allowed in application code: format money with Prisma.Decimal#toFixed (D07, BR5)."
        : `Math.${member} is not allowed in application code: round with Prisma.Decimal and the approved rounding primitives, or add an R013_EXEMPT entry with a reason (D07, BR5).`;

const relativeToApp = (path: string): string => {
    const at = path.indexOf(APP_PREFIX);
    return at < 0 ? path : path.slice(at + APP_PREFIX.length);
};

// An allowlist entry or the setup check has no node of its own in the project, so it reports at the rule file (line 0).
const entryViolation = (message: string): Violation => ({
    rule: "R013",
    severity: "error",
    file: RULE_FILE,
    line: 0,
    message,
});

// R013 — In the enforced scope, rounding with `Math.round|floor|ceil|trunc` (a reference, an alias, or a
// destructuring) and `Number#toFixed` (a call) is an error. `Decimal#toFixed` and Decimal arithmetic never
// count. An entry in the exemption list passes its reference only with a non-empty reason; an entry with an
// empty reason, or one that matches no reference, is an error. R013 checks rounding only: float arithmetic
// without a rounding call stays a D07 review item (BR5, AC12). A folder in R013_EXCLUDED_SCOPES is skipped only
// with a non-empty reason. When `Prisma.Decimal` does not resolve, one setup violation reports it (BR7, ADR 0017).
export const makeR013 = ({ exempt, scopes, excluded, decimalResolves }: R013Config): ConventionRule => ({
    id: "R013",
    severity: "error",
    check: (project: Project) => {
        const violations: Violation[] = [];
        const matched = new Set<R013Exempt>();
        const matchedFolders = new Set<R013Excluded>();
        const decimalOk = decimalResolves(project);
        if (!decimalOk) {
            violations.push(entryViolation("Prisma.Decimal does not resolve: run bunx prisma generate (R013 setup)"));
        }
        for (const sf of productionSourceFiles(project)) {
            const path = sf.getFilePath();
            if (!scopes.some((scope) => path.includes(scope))) continue;
            const file = relativeToApp(path);
            const folder = excluded.find((e) => file.startsWith(e.folder));
            if (folder !== undefined) matchedFolders.add(folder);
            if (folder !== undefined && folder.reason.trim() !== "") continue;
            for (const ref of references(sf, decimalOk)) {
                const entry = exempt.find((e) => e.file === file && e.member === ref.member);
                if (entry !== undefined) matched.add(entry);
                if (entry !== undefined && entry.reason.trim() !== "") continue;
                violations.push(violation("R013", "error", ref.node, messageFor(ref.member)));
            }
        }
        for (const entry of exempt) {
            if (entry.reason.trim() === "") {
                violations.push(entryViolation(`R013_EXEMPT entry ${entry.file} (${entry.member}) has an empty reason.`));
            }
            if (!matched.has(entry)) {
                violations.push(
                    entryViolation(`R013_EXEMPT entry ${entry.file} (${entry.member}) matches no reference; remove it.`),
                );
            }
        }
        for (const folder of excluded) {
            if (folder.reason.trim() === "") {
                violations.push(entryViolation(`R013_EXCLUDED_SCOPES entry ${folder.folder} has an empty reason.`));
            }
            if (!matchedFolders.has(folder)) {
                violations.push(entryViolation(`R013_EXCLUDED_SCOPES entry ${folder.folder} matches no file; remove it.`));
            }
        }
        return violations;
    },
});

const DECIMAL_PROBE_NAME = "__r013_decimal_probe__.ts";

// The default setup check (ADR 0017 Decision 7, BR7). It adds a probe file to the `src/` folder of an application
// module file, so the probe resolves the same `@prisma/client` as the API. It reads whether `Prisma.Decimal` is
// `any`, and removes the probe. With no application module file it returns false.
export const prismaDecimalResolves = (project: Project): boolean => {
    const moduleFile = productionSourceFiles(project).find((sf) => sf.getFilePath().includes("/src/modules/"));
    if (moduleFile === undefined) return false;
    const path = moduleFile.getFilePath();
    const probePath = `${path.slice(0, path.indexOf("/src/modules/") + "/src/".length)}${DECIMAL_PROBE_NAME}`;
    const probe = project.createSourceFile(
        probePath,
        'import { Prisma } from "@prisma/client";\nexport type R013DecimalProbe = Prisma.Decimal;\n',
        { overwrite: true },
    );
    try {
        return !probe.getTypeAliasOrThrow("R013DecimalProbe").getType().isAny();
    } finally {
        project.removeSourceFile(probe);
    }
};

export const r013: ConventionRule = makeR013({
    exempt: R013_EXEMPT,
    scopes: R013_SCOPES,
    excluded: R013_EXCLUDED_SCOPES,
    decimalResolves: prismaDecimalResolves,
});
