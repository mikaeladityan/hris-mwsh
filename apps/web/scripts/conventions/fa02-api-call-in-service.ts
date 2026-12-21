import { SyntaxKind, type Project } from "ts-morph";
import { type ConventionRule } from "./_shared.js";
import { type Finding, applyBaseline, finding, relPath, webProductionFiles } from "./_baseline.js";
import { FA02_BASELINE } from "./fa02-baseline.js";

const API_CALLS = new Set(["apiFetch", "apiFetchBlob"]);

export const collectFa02 = (project: Project): Finding[] => {
    const findings: Finding[] = [];
    for (const sf of webProductionFiles(project)) {
        const path = relPath(sf);
        if (path.endsWith(".service.ts") || path === "src/lib/api.ts") continue;
        for (const call of sf.getDescendantsOfKind(SyntaxKind.CallExpression)) {
            const callee = call.getExpression().getText();
            if (!API_CALLS.has(callee)) continue;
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

// FA02 — `apiFetch` / `apiFetchBlob` are called only in `*.service.ts` files and `lib/api.ts`.
export const makeFa02 = (baseline: readonly string[]): ConventionRule => ({
    id: "FA02",
    severity: "error",
    check: (project) => applyBaseline("FA02", "fa02-baseline.ts", collectFa02(project), baseline),
});

export const fa02 = makeFa02(FA02_BASELINE);
