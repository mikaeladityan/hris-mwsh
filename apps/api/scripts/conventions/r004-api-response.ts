import { SyntaxKind } from "ts-morph";
import {
    type ConventionRule,
    type Violation,
    controllerFiles,
    violation,
} from "./_shared.js";

// R004 — controllers must return via ApiResponse.sendSuccess, never raw c.json().
export const r004: ConventionRule = {
    id: "R004",
    severity: "error",
    check: (project) => {
        const violations: Violation[] = [];
        for (const sf of controllerFiles(project)) {
            sf.forEachDescendant((node) => {
                const call = node.asKind(SyntaxKind.CallExpression);
                if (!call) return;
                const pae = call
                    .getExpression()
                    .asKind(SyntaxKind.PropertyAccessExpression);
                if (!pae) return;
                if (
                    pae.getName() === "json" &&
                    pae.getExpression().getText() === "c"
                ) {
                    violations.push(
                        violation(
                            "R004",
                            "error",
                            call,
                            "Gunakan ApiResponse.sendSuccess(c, data, status), bukan c.json(...)",
                        ),
                    );
                }
            });
        }
        return violations;
    },
};
