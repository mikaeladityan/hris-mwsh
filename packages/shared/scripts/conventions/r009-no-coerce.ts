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

// R009 — `z.coerce.*` is FORBIDDEN in every production source file. This package is the
// single source of truth for the BE↔FE contract, so the ban is enforced here
// first. Silent coercion hides type bugs and breaks the strict contract. Use
// strict `z.number()` / `z.boolean()` at the JSON-body boundary, and explicit
// `z.string().transform(Number).pipe(<strict>)` at URL query/param string
// boundaries and for wire dates (`z.string().transform((s) => new Date(s))`).
export const r009: ConventionRule = {
    id: "R009",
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
                        "R009",
                        "error",
                        node,
                        "Dilarang pakai z.coerce.* — gunakan tipe strict (z.number()/z.boolean()) di JSON body, atau z.string().transform(Number).pipe(...) di boundary query/param URL dan tanggal wire.",
                    ),
                );
            });
        }
        return violations;
    },
};
