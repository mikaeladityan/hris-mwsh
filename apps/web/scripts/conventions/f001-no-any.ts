import { SyntaxKind, type Project } from "ts-morph";
import { type ConventionRule, type Violation, violation } from "./_shared.js";

export const f001: ConventionRule = {
    id: "F001",
    severity: "error",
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
            sf.forEachDescendant((node) => {
                if (node.getKind() !== SyntaxKind.AnyKeyword) return;

                // Exempt RHF-specific `any` patterns:
                //   Control<any>     — Control type requires any for field values
                //   UseFormReturn<any> — Form wrapper must accept any form shape
                //   control?: any    — RHF component props accept typed controls
                const typeRef = node.getFirstAncestor((n) => n.getKind() === SyntaxKind.TypeReference);
                if (typeRef) {
                    const text = typeRef.getText();
                    if (text.startsWith("Control<") || text.startsWith("UseFormReturn<")) return;
                }

                // Exempt `control: any` / `control?: any` in component prop types
                // RHF's Control type is contravariant (ValidateForm) making
                // Control<Specific> unassignable to Control<any> in strict mode.
                const propSig = node.getParentIfKind(SyntaxKind.PropertySignature);
                if (propSig && propSig.getName() === "control") return;

                violations.push(
                    violation(
                        "F001",
                        "error",
                        node,
                        "Explicit `any` type — use a specific type or narrow via type guard/Schema.parse",
                    ),
                );
            });
        }
        return violations;
    },
};
