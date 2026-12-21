import { type ConventionRule, routeFiles, violation } from "./_shared.js";

// R006 — every *.route.ts default-exports its Hono instance.
export const r006: ConventionRule = {
    id: "R006",
    severity: "error",
    check: (project) =>
        routeFiles(project)
            .filter((sf) => sf.getDefaultExportSymbol() === undefined)
            .map((sf) =>
                violation(
                    "R006",
                    "error",
                    sf.getStatements()[0] ?? sf.getChildAtIndex(0),
                    "Route file wajib `export default` instance Hono",
                ),
            ),
};
