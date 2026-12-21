import { SyntaxKind, type Node } from "ts-morph";
import {
    type ConventionRule,
    type Violation,
    productionSourceFiles,
    violation,
} from "./_shared.js";

const isZodBinding = (node: Node): boolean =>
    node
        .asKind(SyntaxKind.Identifier)
        ?.getSymbol()
        ?.getDeclarations()
        .some((declaration) => {
            const importDeclaration = declaration.getFirstAncestorByKind(
                SyntaxKind.ImportDeclaration,
            );
            if (importDeclaration?.getModuleSpecifierValue() !== "zod") return false;
            return (
                declaration.getKind() === SyntaxKind.NamespaceImport ||
                declaration.asKind(SyntaxKind.ImportSpecifier)?.getName() === "z"
            );
        }) ?? false;

// F007 — `z.coerce.*` is FORBIDDEN in every FE production source file (shared contract
// imported from `@hris/shared`, and any FE-only `.extend()` schema). Silent
// coercion hides type bugs and breaks the strict BE↔FE contract. The shared
// Response handles wire dates with an explicit transform, never `z.coerce.date()`;
// FE forms convert strings→numbers/booleans before `apiFetch`.
export const f007: ConventionRule = {
    id: "F007",
    severity: "error",
    check: (project) => {
        const violations: Violation[] = [];
        for (const sf of productionSourceFiles(project)) {
            sf.forEachDescendant((node) => {
                const property = node.asKind(SyntaxKind.PropertyAccessExpression);
                const element = node.asKind(SyntaxKind.ElementAccessExpression);
                const receiver = property?.getExpression() ?? element?.getExpression();
                const isCoerce =
                    property?.getName() === "coerce" ||
                    element
                        ?.getArgumentExpression()
                        ?.asKind(SyntaxKind.StringLiteral)
                        ?.getLiteralValue() === "coerce";
                if (!isCoerce || !receiver || !isZodBinding(receiver)) return;
                violations.push(
                    violation(
                        "F007",
                        "error",
                        node,
                        "Dilarang pakai z.coerce.* — kontrak strict; FE form konversi string→number/boolean sebelum apiFetch; jangan pakai z.coerce di schema FE-only (lihat backend-dev-flow rule H01).",
                    ),
                );
            });
        }
        return violations;
    },
};
