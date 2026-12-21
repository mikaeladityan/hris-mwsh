import { type Project, type SourceFile } from "ts-morph";
import { type ConventionRule } from "./_shared.js";
import { type Finding, applyBaseline, finding, relPath, webProductionFiles } from "./_baseline.js";
import { FA05_BASELINE } from "./fa05-baseline.js";

const DEEP = /^\.\.\/\.\./;

const specifiers = (sf: SourceFile): Array<{ node: import("ts-morph").Node; value: string }> => [
    ...sf.getImportDeclarations().map((d) => ({ node: d, value: d.getModuleSpecifierValue() })),
    ...sf.getExportDeclarations().flatMap((d) => {
        const value = d.getModuleSpecifierValue();
        return value === undefined ? [] : [{ node: d, value }];
    }),
];

export const collectFa05 = (project: Project): Finding[] => {
    const findings: Finding[] = [];
    for (const sf of webProductionFiles(project)) {
        for (const { node, value } of specifiers(sf)) {
            if (!DEEP.test(value)) continue;
            findings.push(
                finding(
                    "FA05",
                    "error",
                    node,
                    `${relPath(sf)}::${value}`,
                    `Import '${value}' goes up two folders or more — use the '@/' alias; only './x' and '../x' may stay relative (FA05)`,
                ),
            );
        }
    }
    return findings;
};

// FA05 — a relative import is `./x` or `../x` only. Deeper relative imports use `@/`.
export const makeFa05 = (baseline: readonly string[]): ConventionRule => ({
    id: "FA05",
    severity: "error",
    check: (project) => applyBaseline("FA05", "fa05-baseline.ts", collectFa05(project), baseline),
});

export const fa05 = makeFa05(FA05_BASELINE);
