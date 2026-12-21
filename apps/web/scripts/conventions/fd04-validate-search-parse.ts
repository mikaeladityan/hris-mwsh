import { Node, SyntaxKind, type Identifier, type ParameterDeclaration, type Project } from "ts-morph";
import { type ConventionRule } from "./_shared.js";
import { type Finding, applyBaseline, finding, relPath, webProductionFiles } from "./_baseline.js";
import { FD04_BASELINE } from "./fd04-baseline.js";

// An identifier refers to the parameter when its symbol is declared by it. A property named like the parameter does not.
const refersTo = (ref: Identifier, params: readonly ParameterDeclaration[]): boolean => {
    const parent = ref.getParent();
    const symbol = Node.isShorthandPropertyAssignment(parent) ? parent.getValueSymbol() : ref.getSymbol();
    return symbol?.getDeclarations().some((declaration) => params.some((param) => param === declaration)) ?? false;
};

export const collectFd04 = (project: Project): Finding[] => {
    const findings: Finding[] = [];
    for (const sf of webProductionFiles(project)) {
        const path = relPath(sf);
        if (!path.startsWith("src/app/")) continue;
        for (const prop of sf.getDescendantsOfKind(SyntaxKind.PropertyAssignment)) {
            if (prop.getName() !== "validateSearch") continue;
            const init = prop.getInitializer();
            if (init === undefined) continue;
            // `<X>.parse(<an argument that uses the validateSearch parameter>)` is a violation: `Schema.parse(defaults)` is not.
            const fn = init.asKind(SyntaxKind.ArrowFunction) ?? init.asKind(SyntaxKind.FunctionExpression);
            const params = fn?.getParameters() ?? [];
            const parses = init
                .getDescendantsOfKind(SyntaxKind.CallExpression)
                .filter((call) => {
                    const callee = call.getExpression().asKind(SyntaxKind.PropertyAccessExpression);
                    if (callee?.getName() !== "parse" || callee.getExpression().getText() === "JSON") return false;
                    const arg = call.getArguments()[0];
                    if (arg === undefined) return false;
                    // The argument is the parameter, or holds it (`search.tab`, `{ ...search }`).
                    const refs = Node.isIdentifier(arg) ? [arg] : arg.getDescendantsOfKind(SyntaxKind.Identifier);
                    return refs.some((ref) => refersTo(ref, params));
                });
            if (init.getKind() === SyntaxKind.CallExpression) {
                const self = init.asKindOrThrow(SyntaxKind.CallExpression).getExpression();
                if (self.getText().endsWith(".parse") && !self.getText().startsWith("JSON.")) {
                    parses.push(init.asKindOrThrow(SyntaxKind.CallExpression));
                }
            }
            if (parses.length === 0) continue;
            findings.push(
                finding(
                    "FD04",
                    "error",
                    prop,
                    path,
                    "validateSearch calls <Schema>.parse(search) — use the lenient helper of '@/lib/list-search'; a bad URL value must not show the route error page (FD04)",
                ),
            );
        }
    }
    return findings;
};

// FD04 — no `validateSearch` calls `<Schema>.parse(search)`.
export const makeFd04 = (baseline: readonly string[]): ConventionRule => ({
    id: "FD04",
    severity: "error",
    check: (project) => applyBaseline("FD04", "fd04-baseline.ts", collectFd04(project), baseline),
});

export const fd04 = makeFd04(FD04_BASELINE);
