import { SyntaxKind, type Project } from "ts-morph";
import { type ConventionRule } from "./_shared.js";
import { type Finding, applyBaseline, finding, relPath, webProductionFiles } from "./_baseline.js";
import { FA02_BASELINE } from "./fa02-baseline.js";

// A server function of a feature is named `<name>Fn` and lives in `<feature>.functions.ts` (ADR 0033 §1).
// `createIsomorphicFn` and `createServerFn` are factories, not server function calls.
const SERVER_FUNCTION_CALL = /^(?!create)[a-z][A-Za-z0-9]*Fn$/;

export const collectFa02 = (project: Project): Finding[] => {
    const findings: Finding[] = [];
    for (const sf of webProductionFiles(project)) {
        const path = relPath(sf);
        if (path.endsWith(".service.ts") || path.endsWith(".functions.ts")) continue;
        for (const call of sf.getDescendantsOfKind(SyntaxKind.CallExpression)) {
            const callee = call.getExpression().getText();
            if (!SERVER_FUNCTION_CALL.test(callee)) continue;
            findings.push(
                finding(
                    "FA02",
                    "error",
                    call,
                    `${path}::${callee}`,
                    `'${callee}' is called outside a *.service.ts file — move the call into the feature service (FA02)`,
                ),
            );
        }
    }
    return findings;
};

// FA02 — a server function (`<name>Fn`) is called only in `*.service.ts` files. A server function reaches the API; the
// browser never calls the API itself (ADR 0033 §1).
export const makeFa02 = (baseline: readonly string[]): ConventionRule => ({
    id: "FA02",
    severity: "error",
    check: (project) => applyBaseline("FA02", "fa02-baseline.ts", collectFa02(project), baseline),
});

export const fa02 = makeFa02(FA02_BASELINE);
