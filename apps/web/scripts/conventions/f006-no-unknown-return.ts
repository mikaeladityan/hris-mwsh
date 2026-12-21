import { SyntaxKind, type FunctionLikeDeclaration, type Node, type Project } from "ts-morph";
import {
    type ConventionRule,
    type Violation,
    exportedFns,
    violation,
} from "./_shared.js";

export const f006: ConventionRule = {
    id: "F006",
    severity: "warn",
    check: (project: Project): Violation[] => {
        const violations: Violation[] = [];
        for (const sf of project.getSourceFiles()) {
            const path = sf.getFilePath();
            if (
                !path.includes("/src/features/") &&
                !path.includes("/src/components/") &&
                !path.includes("/src/lib/") &&
                !path.includes("/src/hooks/")
            ) continue;
            if (path.endsWith(".test.ts") || path.endsWith(".test.tsx")) continue;
            if (path.includes("routeTree.gen.ts")) continue;
            for (const fn of exportedFns(sf)) {
                const node = fn.node as unknown as FunctionLikeDeclaration;
                const returnType = node.getReturnTypeNode();
                if (!returnType) continue;
                let hasUnknown = false;
                returnType.forEachDescendant((child: Node) => {
                    if (child.getKind() === SyntaxKind.UnknownKeyword) {
                        hasUnknown = true;
                    }
                });
                if (hasUnknown) {
                    violations.push(
                        violation(
                            "F006",
                            "warn",
                            returnType,
                            `Return type '${returnType.getText()}' contains 'unknown' — use specific DTO/interface or narrow via schema`,
                        ),
                    );
                }
            }
        }
        return violations;
    },
};
