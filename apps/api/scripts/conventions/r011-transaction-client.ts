import {
    Node,
    SyntaxKind,
    type CallExpression,
    type ParameterDeclaration,
    type Symbol as MorphSymbol,
    type TypeNode,
} from "ts-morph";
import {
    type ConventionRule,
    type Violation,
    productionSourceFiles,
    violation,
} from "./_shared.js";

// Files that may declare Prisma's `TransactionClient`: the generated client and `src/config/`.
const PRISMA_TYPE_SOURCE = /\/(?:\.prisma\/client|@prisma\/client)\/|\/config\/prisma[^/]*\.ts$/;
const MAX_ALIAS_DEPTH = 5;

// The declaring symbol of a name, through an import alias when needed.
const resolvedSymbol = (node: Node | undefined): MorphSymbol | undefined => {
    const symbol = node?.getSymbol();
    return symbol?.isAlias() ? (symbol.getAliasedSymbol() ?? symbol) : symbol;
};

// Prisma's `TransactionClient` by its resolved symbol and declaring file (also when imported under
// another name), a union that holds it, or a type alias of either (`type Tx = …`). An unresolved
// name or another library's `TransactionClient` does not match.
const isTransactionClientType = (typeNode: TypeNode | undefined, depth = 0): boolean => {
    if (typeNode === undefined || depth > MAX_ALIAS_DEPTH) return false;
    if (Node.isUnionTypeNode(typeNode)) {
        return typeNode.getTypeNodes().some((member) => isTransactionClientType(member, depth));
    }
    if (!Node.isTypeReference(typeNode)) return false;
    const symbol = resolvedSymbol(typeNode.getTypeName());
    return (symbol?.getDeclarations() ?? []).some((decl) =>
        symbol?.getName() === "TransactionClient"
            ? PRISMA_TYPE_SOURCE.test(decl.getSourceFile().getFilePath())
            : Node.isTypeAliasDeclaration(decl) && isTransactionClientType(decl.getTypeNode(), depth + 1),
    );
};

// The `prisma` singleton of `src/config/prisma.ts`, directly or through a local alias
// (`const client = prisma`). An unresolved name falls back to its text.
const isGlobalClient = (expr: Node, depth = 0): boolean => {
    if (!Node.isIdentifier(expr) || depth > MAX_ALIAS_DEPTH) return false;
    const symbol = resolvedSymbol(expr);
    if (symbol === undefined) return expr.getText() === "prisma";
    return symbol.getDeclarations().some((decl) => {
        if (!Node.isVariableDeclaration(decl)) return false;
        if (decl.getName() === "prisma" && decl.getSourceFile().getFilePath().endsWith("/config/prisma.ts")) {
            return true;
        }
        const init = decl.getInitializer();
        return init !== undefined && isGlobalClient(init, depth + 1);
    });
};

// The leftmost name of a property chain: `prisma` in `prisma.item.create`.
const chainRoot = (target: Node): Node | undefined => {
    let expr = target.asKind(SyntaxKind.PropertyAccessExpression)?.getExpression();
    while (Node.isPropertyAccessExpression(expr)) expr = expr.getExpression();
    return expr;
};

// The parameters of the function a call resolves to, through an import alias when needed.
const calleeParameters = (call: CallExpression): ParameterDeclaration[] | undefined => {
    const expr = call.getExpression();
    const name = Node.isIdentifier(expr)
        ? expr
        : Node.isPropertyAccessExpression(expr)
          ? expr.getNameNode()
          : undefined;
    for (const decl of resolvedSymbol(name)?.getDeclarations() ?? []) {
        const fn = Node.isVariableDeclaration(decl) ? decl.getInitializer() : decl;
        if (
            Node.isArrowFunction(fn) ||
            Node.isFunctionDeclaration(fn) ||
            Node.isFunctionExpression(fn) ||
            Node.isMethodDeclaration(fn)
        ) {
            return fn.getParameters();
        }
    }
    return undefined;
};

// R011 — A function that may join a caller's transaction takes `db: Prisma.TransactionClient = prisma`
// (A05). Inside `prisma.$transaction(async (tx) => …)`, a call that omits that argument, or passes the
// global `prisma`, compiles but runs outside the transaction (D03). A direct `prisma.<model>` or
// `prisma.$queryRaw` call in the callback does the same. Callees, type aliases, and client aliases
// resolve through the type checker.
export const r011: ConventionRule = {
    id: "R011",
    severity: "error",
    check: (project) => {
        const violations: Violation[] = [];
        for (const sf of productionSourceFiles(project)) {
            for (const call of sf.getDescendantsOfKind(SyntaxKind.CallExpression)) {
                const access = call.getExpression().asKind(SyntaxKind.PropertyAccessExpression);
                if (access?.getName() !== "$transaction") continue;
                const callback = call.getArguments()[0];
                if (!Node.isArrowFunction(callback) && !Node.isFunctionExpression(callback)) continue;
                const txName = callback.getParameters()[0]?.getName();
                if (txName === undefined) continue;

                const globalClientUse = (node: Node, target: Node): boolean => {
                    const root = chainRoot(target);
                    if (root === undefined || !isGlobalClient(root)) return false;
                    violations.push(
                        violation(
                            "R011",
                            "error",
                            node,
                            `Panggilan prisma global di dalam $transaction berjalan di luar transaksi — pakai '${txName}'.`,
                        ),
                    );
                    return true;
                };

                callback.forEachDescendant((node) => {
                    const tagged = node.asKind(SyntaxKind.TaggedTemplateExpression);
                    if (tagged) {
                        globalClientUse(tagged, tagged.getTag());
                        return;
                    }
                    const inner = node.asKind(SyntaxKind.CallExpression);
                    if (!inner || globalClientUse(inner, inner.getExpression())) return;

                    const params = calleeParameters(inner);
                    const index =
                        params?.findIndex((p) => isTransactionClientType(p.getTypeNode())) ?? -1;
                    if (index < 0) return;
                    const arg = inner.getArguments()[index];
                    if (arg === undefined || arg.getText() === "undefined" || isGlobalClient(arg)) {
                        violations.push(
                            violation(
                                "R011",
                                "error",
                                inner,
                                `Argumen TransactionClient ke-${index + 1} hilang atau prisma global — kirim '${txName}' agar ikut transaksi.`,
                            ),
                        );
                    }
                });
            }
        }
        return violations;
    },
};
