import { Node, SyntaxKind, type Project, type SourceFile } from "ts-morph";
import { type ConventionRule } from "./_shared.js";
import { type Finding, applyBaseline, finding, relPath, webProductionFiles } from "./_baseline.js";
import { FA01_BASELINE } from "./fa01-baseline.js";

const ROUTE_ROOT = "src/app/(application)/";
const COMPONENT_PROPS = new Set([
    "component",
    "pendingComponent",
    "errorComponent",
    "notFoundComponent",
]);

/** Names of the page, pending, and error components that the `Route` options point at. */
const routeComponentNames = (sf: SourceFile): Set<string> => {
    const names = new Set<string>();
    for (const prop of sf.getDescendantsOfKind(SyntaxKind.PropertyAssignment)) {
        if (!COMPONENT_PROPS.has(prop.getName())) continue;
        const init = prop.getInitializer();
        if (init !== undefined && Node.isIdentifier(init)) names.add(init.getText());
    }
    return names;
};

export const collectFa01 = (project: Project): Finding[] => {
    const findings: Finding[] = [];
    for (const sf of webProductionFiles(project)) {
        const path = relPath(sf);
        if (!path.startsWith(ROUTE_ROOT)) continue;
        const allowed = routeComponentNames(sf);

        const report = (node: Node, name: string, exported: boolean): void => {
            if (name === "Route" || allowed.has(name)) return;
            findings.push(
                finding(
                    "FA01",
                    "error",
                    node,
                    `${path}::${name}`,
                    exported
                        ? `Route file exports '${name}' — a route file exports only Route; move the helper into src/features/<module>/ (FA01)`
                        : `Route file declares '${name}' besides Route and its page, pending, and error components — move it into src/features/<module>/ (FA01)`,
                ),
            );
        };

        for (const fn of sf.getFunctions()) report(fn, fn.getName() ?? "default", fn.isExported());
        for (const cls of sf.getClasses()) report(cls, cls.getName() ?? "default", cls.isExported());
        for (const en of sf.getEnums()) report(en, en.getName(), en.isExported());
        for (const stmt of sf.getVariableStatements()) {
            for (const decl of stmt.getDeclarations()) report(decl, decl.getName(), stmt.isExported());
        }
    }
    return findings;
};

// FA01 — a route file holds `Route`, one page component, and optional pending/error components.
export const makeFa01 = (baseline: readonly string[]): ConventionRule => ({
    id: "FA01",
    severity: "error",
    check: (project) => applyBaseline("FA01", "fa01-baseline.ts", collectFa01(project), baseline),
});

export const fa01 = makeFa01(FA01_BASELINE);
