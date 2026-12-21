import { SyntaxKind, type Node, type Project } from "ts-morph";
import {
    type ConventionRule,
    type Violation,
    controllerFiles,
    exportedFns,
    routeFiles,
    violation,
} from "./_shared.js";

const MUTATION_VERBS = new Set(["post", "put", "patch", "delete"]);

// Handlers exempt from R002: mutation-verb endpoints that legitimately do not
// audit-log. Each entry must carry a reason.
const R002_EXEMPT = new Set<string>([
    // refreshHandler: token rotation is high-frequency and no LogActivities enum
    // value fits (CREATE/UPDATE/DELETE/CLEAN/LOGIN/LOGOUT). Session events are
    // audited at login/logout instead. (decided 2026-06-19)
    "refreshHandler",
    // enqueueCleanHandler: only enqueues a job; the real mutation and CLEAN audit
    // log happen in the worker processor. (decided 2026-06-19)
    "enqueueCleanHandler",
    // previewHandler (import preview): dry-run POST that writes only to Redis cache,
    // not to any DB entity. No audit-log enum value fits a preview/validation action. (decided 2026-07-01)
    "previewHandler",
]);

// A handler registered under a mutating HTTP verb in a route file. `name` is the identifier
// (`createHandler`), or for a factory handler the text the route writes (`fgHandlers.save`,
// `executeHandler("FG")`); `exemptName` is the name R002_EXEMPT matches.
interface FactoryHandler {
    text: string;
    exemptName: string;
    route: Node;
    /** The handler functions to check; undefined when the handler cannot be resolved. */
    bodies: Node[] | undefined;
}

const lastMutationArgs = (project: Project): Node[] => {
    const handlers: Node[] = [];
    for (const sf of routeFiles(project)) {
        sf.forEachDescendant((node) => {
            const call = node.asKind(SyntaxKind.CallExpression);
            if (!call) return;
            const pae = call.getExpression().asKind(SyntaxKind.PropertyAccessExpression);
            if (!pae || !MUTATION_VERBS.has(pae.getName())) return;
            const args = call.getArguments();
            const last = args[args.length - 1];
            if (last) handlers.push(last);
        });
    }
    return handlers;
};

// Collect handler identifiers registered under a mutating HTTP verb in routes,
// e.g. `userRoute.post("/", validate(...), createHandler)` => "createHandler".
const mutationHandlerNames = (handlers: Node[]): Set<string> =>
    new Set(handlers.filter((h) => h.getKind() === SyntaxKind.Identifier).map((h) => h.getText()));

// The declaration node behind a symbol, through an import alias.
const declarationOf = (node: Node): Node | undefined => {
    let symbol = node.getSymbol();
    if (symbol?.isAlias()) symbol = symbol.getAliasedSymbol();
    return symbol?.getDeclarations()[0];
};

// The function body to check for a declaration: an arrow or function initializer, a method, or a
// property assignment whose initializer is a function.
const functionOf = (decl: Node | undefined): Node | undefined => {
    if (!decl) return undefined;
    const init = decl.asKind(SyntaxKind.VariableDeclaration)?.getInitializer()
        ?? decl.asKind(SyntaxKind.PropertyAssignment)?.getInitializer();
    const candidate = init ?? decl;
    const kind = candidate.getKind();
    if (kind === SyntaxKind.ArrowFunction || kind === SyntaxKind.FunctionExpression
        || kind === SyntaxKind.FunctionDeclaration || kind === SyntaxKind.MethodDeclaration) return candidate;
    return undefined;
};

// The handlers a factory returns: an arrow body that is a function, or the function (inline or
// named) of every `return` that belongs to the factory itself (early returns included, nested
// functions excluded). All returns must resolve; anything else is unresolved, so R002 reports it
// instead of reading the whole factory.
const isFunctionLike = (node: Node): boolean => {
    const kind = node.getKind();
    return kind === SyntaxKind.ArrowFunction || kind === SyntaxKind.FunctionExpression
        || kind === SyntaxKind.FunctionDeclaration || kind === SyntaxKind.MethodDeclaration;
};

const returnedHandlers = (factory: Node | undefined): Node[] | undefined => {
    if (!factory) return undefined;
    const body = factory.asKind(SyntaxKind.ArrowFunction)?.getBody()
        ?? factory.asKind(SyntaxKind.FunctionDeclaration)?.getBody()
        ?? factory.asKind(SyntaxKind.FunctionExpression)?.getBody();
    if (!body) return undefined;
    const asHandler = (expr: Node | undefined): Node | undefined => {
        if (!expr) return undefined;
        const kind = expr.getKind();
        if (kind === SyntaxKind.ArrowFunction || kind === SyntaxKind.FunctionExpression) return expr;
        if (kind === SyntaxKind.Identifier) return functionOf(declarationOf(expr));
        return undefined;
    };
    if (body.getKind() !== SyntaxKind.Block) {
        const handler = asHandler(body);
        return handler ? [handler] : undefined;
    }
    const returns = body.getDescendantsOfKind(SyntaxKind.ReturnStatement)
        .filter((ret) => ret.getFirstAncestor(isFunctionLike) === factory);
    const handlers = returns.map((ret) => asHandler(ret.getExpression()));
    if (handlers.length === 0 || handlers.some((handler) => handler === undefined)) return undefined;
    return handlers.filter((handler): handler is Node => handler !== undefined);
};

// Handlers that the route builds from a controller factory: `fgHandlers.save` (a property of the
// object a factory returns) and `executeHandler("FG")` (a factory call that returns the handler).
// The type checker follows each one to its function. An unresolved handler is reported, so a new
// handler shape cannot pass R002 unchecked.
const factoryHandlers = (handlers: Node[]): FactoryHandler[] => {
    const result: FactoryHandler[] = [];
    for (const h of handlers) {
        const pae = h.asKind(SyntaxKind.PropertyAccessExpression);
        if (pae) {
            const body = functionOf(declarationOf(pae.getNameNode()));
            result.push({ text: pae.getText(), exemptName: pae.getName(), route: h, bodies: body ? [body] : undefined });
            continue;
        }
        const call = h.asKind(SyntaxKind.CallExpression);
        if (call) {
            const callee = call.getExpression();
            result.push({ text: call.getText(), exemptName: callee.getText(), route: h, bodies: returnedHandlers(functionOf(declarationOf(callee))) });
        }
    }
    return result;
};

const callsLogActivity = (fnNode: Node): boolean => {
    let found = false;
    fnNode.forEachDescendant((n) => {
        const call = n.asKind(SyntaxKind.CallExpression);
        if (!call) return;
        const name = call.getExpression().getText();
        if (name === "logActivity" || name === "logActivityFor") found = true;
    });
    return found;
};

// R002 — every controller handler registered under POST/PUT/PATCH/DELETE must
// call logActivity (or logActivityFor) in its body.
export const r002: ConventionRule = {
    id: "R002",
    severity: "error",
    check: (project) => {
        const handlers = lastMutationArgs(project);
        const mutators = mutationHandlerNames(handlers);
        const violations: Violation[] = [];
        for (const handler of factoryHandlers(handlers)) {
            if (R002_EXEMPT.has(handler.exemptName)) continue;
            if (!handler.bodies) {
                violations.push(violation("R002", "error", handler.route,
                    `Handler mutasi '${handler.text}' tidak dapat dilacak ke fungsinya; R002 tidak bisa memeriksa logActivity`));
            } else if (!handler.bodies.every(callsLogActivity)) {
                violations.push(violation("R002", "error", handler.route,
                    `Handler mutasi '${handler.text}' wajib panggil logActivity sebelum return`));
            }
        }
        for (const sf of controllerFiles(project)) {
            for (const fn of exportedFns(sf)) {
                if (!mutators.has(fn.name)) continue;
                if (R002_EXEMPT.has(fn.name)) continue;
                if (!callsLogActivity(fn.node)) {
                    violations.push(
                        violation(
                            "R002",
                            "error",
                            fn.node,
                            `Handler mutasi '${fn.name}' wajib panggil logActivity sebelum return`,
                        ),
                    );
                }
            }
        }
        return violations;
    },
};
