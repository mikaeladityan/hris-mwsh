import { SyntaxKind, type Project } from "ts-morph";
import { type ConventionRule, type Violation, violation } from "./_shared.js";

export const r001: ConventionRule = {
    id: "R001",
    severity: "error",
    check: (project: Project): Violation[] => {
        const violations: Violation[] = [];
        for (const sf of project.getSourceFiles()) {
            const path = sf.getFilePath();
            if (path.includes("/dist/")) continue;
            if (path.endsWith(".d.ts")) continue;
            if (path.endsWith(".test.ts")) continue;
            sf.forEachDescendant((node) => {
                if (node.getKind() === SyntaxKind.AnyKeyword) {
                    violations.push(
                        violation(
                            "R001",
                            "error",
                            node,
                            "Explicit `any` type — use a specific type, narrow via type guard, or use `unknown` if shape is truly unknown",
                        ),
                    );
                }
            });
        }
        return violations;
    },
};
