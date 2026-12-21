import { SyntaxKind, type Project } from "ts-morph";
import { type ConventionRule, type Violation, violation } from "./_shared.js";

export const f004: ConventionRule = {
    id: "F004",
    severity: "error",
    check: (project: Project): Violation[] => {
        const violations: Violation[] = [];
        for (const sf of project.getSourceFiles()) {
            if (!sf.getFilePath().includes("/src/features/")) continue;
            sf.forEachDescendant((node) => {
                const call = node.asKind(SyntaxKind.CallExpression);
                if (!call || call.getExpression().getText() !== "useMutation") return;
                if (call.getTypeArguments().length === 0) {
                    violations.push(
                        violation(
                            "F004",
                            "error",
                            call,
                            "useMutation call missing explicit <ResponseDTO, ApiClientError, RequestDTO> generic",
                        ),
                    );
                }
            });
        }
        return violations;
    },
};
