import { Node, SyntaxKind, type CallExpression, type Symbol as MorphSymbol } from "ts-morph";
import {
    type ConventionRule,
    type Violation,
    productionSourceFiles,
    violation,
} from "./_shared.js";

type FunctionLike = Node & { getBody(): Node | undefined };

const MAX_DEPTH = 10;

// The declaring symbol of a name, through an import alias when needed (L075).
const resolvedSymbol = (node: Node | undefined): MorphSymbol | undefined => {
    const symbol = node?.getSymbol();
    return symbol?.isAlias() ? (symbol.getAliasedSymbol() ?? symbol) : symbol;
};

const isFunctionLike = (node: Node | undefined): node is FunctionLike =>
    Node.isArrowFunction(node) ||
    Node.isFunctionExpression(node) ||
    Node.isFunctionDeclaration(node) ||
    Node.isMethodDeclaration(node);

const unwrap = (node: Node): Node => {
    let current = node;
    while (Node.isParenthesizedExpression(current) || Node.isAsExpression(current) || Node.isNonNullExpression(current)) {
        current = current.getExpression();
    }
    return current;
};

// The function bodies that an expression may run: an inline function, or the declarations of its symbol.
const functionsOf = (expression: Node): FunctionLike[] => {
    const expr = unwrap(expression);
    if (isFunctionLike(expr)) return [expr];
    const name = Node.isIdentifier(expr)
        ? expr
        : Node.isPropertyAccessExpression(expr)
          ? expr.getNameNode()
          : undefined;
    const found: FunctionLike[] = [];
    for (const decl of resolvedSymbol(name)?.getDeclarations() ?? []) {
        const fn = Node.isVariableDeclaration(decl) ? decl.getInitializer() : decl;
        const target = fn === undefined ? undefined : unwrap(fn);
        if (isFunctionLike(target) && target.getBody() !== undefined) found.push(target);
    }
    return found;
};

// A value with a `then` member can carry a rejection; any other value cannot.
const isThenable = (node: Node): boolean => node.getType().getProperty("then") !== undefined;

// A node inside the `try` block of a `try` that has a `catch` clause, below `limit`.
const insideTryWithCatch = (node: Node, limit: Node): boolean => {
    let child: Node = node;
    for (let parent = node.getParent(); parent !== undefined && child !== limit; parent = parent.getParent()) {
        if (Node.isTryStatement(parent) && parent.getCatchClause() !== undefined && parent.getTryBlock() === child) {
            return true;
        }
        child = parent;
    }
    return false;
};

interface Hazard {
    node: Node;
    awaited: boolean;
    // A call that is not awaited or returned: only a synchronous throw of its callee can reject here.
    sync?: boolean;
}

// The rejection sources of a function body: each `await` operand and each returned expression. A `throw`
// counts too in an async function (a rethrow in a `catch` included) and in a promise callback, where it
// rejects the chain. There, a call that is not awaited or returned also counts, for a synchronous throw of
// its callee. Nested functions have their own body and are skipped.
const hazards = (fn: FunctionLike, throwRejects: boolean): Hazard[] => {
    const body = fn.getBody();
    if (body === undefined) return [];
    const throwIsHazard = throwRejects || (Node.isAsyncable(fn) && fn.isAsync());
    const found: Hazard[] = [];
    const visit = (node: Node): void => {
        if (node !== body && isFunctionLike(node)) return;
        if (Node.isAwaitExpression(node)) found.push({ node: node.getExpression(), awaited: true });
        if (throwIsHazard && Node.isThrowStatement(node)) found.push({ node, awaited: true });
        if (throwIsHazard && Node.isCallExpression(node)) {
            const parent = node.getParentWhile((p) => Node.isParenthesizedExpression(p) || Node.isAsExpression(p)) ?? node;
            const holder = parent.getParent();
            const direct = Node.isAwaitExpression(holder) || Node.isReturnStatement(holder) || (holder === fn && node === body);
            if (!direct) found.push({ node, awaited: false, sync: true });
        }
        if (Node.isReturnStatement(node)) {
            const expr = node.getExpression();
            if (expr !== undefined) found.push({ node: expr, awaited: false });
        }
        node.forEachChild(visit);
    };
    if (Node.isBlock(body)) visit(body);
    else {
        found.push({ node: body, awaited: false });
        visit(body);
    }
    return found;
};

// A promise callback (`.catch` or `.finally` argument) is safe when it resolves to function bodies that
// cannot throw or return a rejection. A missing or unresolvable callback is not safe.
const callbackSafe = (callback: Node | undefined, stack: Set<Node>, depth: number): boolean => {
    if (callback === undefined) return false;
    const fns = functionsOf(callback);
    return fns.length > 0 && fns.every((fn) => functionSafe(fn, true, stack, depth + 1));
};

// `p.catch(h)` with a safe `h`, or `p.catch(h).finally(f)` with safe `h` and `f`: the chain cannot reject.
const handledChain = (call: CallExpression, stack: Set<Node>, depth: number): boolean => {
    const expr = call.getExpression();
    if (!Node.isPropertyAccessExpression(expr)) return false;
    const [callback] = call.getArguments();
    if (expr.getName() === "catch") return callbackSafe(callback, stack, depth);
    if (expr.getName() !== "finally") return false;
    const receiver = unwrap(expr.getExpression());
    return Node.isCallExpression(receiver) && handledChain(receiver, stack, depth) && callbackSafe(callback, stack, depth);
};

// An operand is safe when it cannot reject: its conditional branches are safe, it is a handled chain, or it
// calls a safe function. An awaited non-call (a promise variable or a `throw`) is unsafe unless a `try`
// covers it. A returned value is safe when it is not thenable. An `await` operand of a returned `await` is
// checked on its own.
const operandSafe = (operand: Node, awaited: boolean, stack: Set<Node>, depth: number): boolean => {
    const node = unwrap(operand);
    if (Node.isConditionalExpression(node)) {
        return (
            operandSafe(node.getWhenTrue(), awaited, stack, depth) &&
            operandSafe(node.getWhenFalse(), awaited, stack, depth)
        );
    }
    if (Node.isAwaitExpression(node)) return true;
    if (Node.isCallExpression(node)) {
        if (!awaited && !isThenable(node)) return true;
        return handledChain(node, stack, depth) || callSafe(node, stack, depth);
    }
    return awaited || Node.isThrowStatement(node) ? false : !isThenable(node);
};

// A call that is not awaited or returned rejects the caller only through a synchronous throw. A callee
// without a resolvable body (a library call) and an async callee are not checked here (documented limit);
// a sync callee must not throw outside a `try` with `catch`, also through its own calls.
const syncCallSafe = (call: CallExpression, stack: Set<Node>, depth: number): boolean => {
    if (depth > MAX_DEPTH) return false;
    return functionsOf(call.getExpression())
        .filter((fn) => !(Node.isAsyncable(fn) && fn.isAsync()))
        .every((fn) => functionSafe(fn, true, stack, depth + 1));
};

const callSafe = (call: CallExpression, stack: Set<Node>, depth: number): boolean => {
    if (depth > MAX_DEPTH) return false;
    const fns = functionsOf(call.getExpression());
    return fns.length > 0 && fns.every((fn) => functionSafe(fn, false, stack, depth + 1));
};

// Safe = every rejection source of the body sits inside a `try` with `catch`, or its operand is safe.
// A cycle counts as not safe.
const functionSafe = (fn: FunctionLike, throwRejects: boolean, stack: Set<Node>, depth: number): boolean => {
    if (depth > MAX_DEPTH || stack.has(fn)) return false;
    stack.add(fn);
    try {
        return hazards(fn, throwRejects).every(
            (h) =>
                insideTryWithCatch(h.node, fn) ||
                (h.sync === true && Node.isCallExpression(h.node)
                    ? syncCallSafe(h.node, stack, depth)
                    : operandSafe(h.node, h.awaited, stack, depth)),
        );
    } finally {
        stack.delete(fn);
    }
};

// R012 — A floating `void <call>` must not reject (G06). In production code the call passes when it ends in
// `.catch(h)` or `.catch(h).finally(f)` with callbacks that cannot throw, or when its callee (resolved by
// symbol through import aliases) catches its own errors: every `await`, async `throw`, and returned promise
// in the callee sits in a `try` with `catch`, or is itself safe. An unresolvable callee is a violation. An
// unhandled rejection ends the process.
export const r012: ConventionRule = {
    id: "R012",
    severity: "error",
    check: (project) => {
        const violations: Violation[] = [];
        for (const sf of productionSourceFiles(project)) {
            for (const voided of sf.getDescendantsOfKind(SyntaxKind.VoidExpression)) {
                const unsafe: string[] = [];
                const check = (operand: Node): void => {
                    const node = unwrap(operand);
                    if (Node.isConditionalExpression(node)) {
                        check(node.getWhenTrue());
                        check(node.getWhenFalse());
                        return;
                    }
                    if (!Node.isCallExpression(node)) return;
                    if (handledChain(node, new Set(), 0) || callSafe(node, new Set(), 0)) return;
                    unsafe.push(node.getExpression().getText());
                };
                check(voided.getExpression());
                if (unsafe.length === 0) continue;
                violations.push(
                    violation(
                        "R012",
                        "error",
                        voided,
                        `'void ${unsafe.join(", ")}(...)' can reject with no handler (${sf
                            .getFilePath()
                            .replace(`${process.cwd()}/`, "")}:${voided.getStartLineNumber()}): ` +
                            "catch and log inside the callee (runBestEffort), or add .catch(...).",
                    ),
                );
            }
        }
        return violations;
    },
};
