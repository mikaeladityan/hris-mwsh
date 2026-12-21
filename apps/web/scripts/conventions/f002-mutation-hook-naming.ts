import { Node, SyntaxKind, type Project, type SourceFile } from "ts-morph";
import {
    type ConventionRule,
    type Violation,
    hookFiles,
    exportedFns,
    violation,
} from "./_shared.js";
import { F002_BASELINE } from "./f002-baseline.js";

const callsMatching = (node: Node, matches: (calleeName: string) => boolean): boolean => {
    let found = false;
    node.forEachDescendant((n) => {
        const call = n.asKind(SyntaxKind.CallExpression);
        if (call && matches(call.getExpression().getText())) found = true;
    });
    return found;
};

// A local wrapper such as `useQCMutation` calls `useMutation` inside; its callers are mutation hooks too.
const isMutationWrapper = (name: string): boolean => /^use[A-Z]\w*Mutation$/.test(name);
// Local `use*` functions of a file (declarations and `const useX = () => ...`), by name.
const localHooks = (sf: SourceFile): Map<string, Node> => {
    const map = new Map<string, Node>();
    for (const f of sf.getFunctions()) {
        const name = f.getName();
        if (name?.startsWith("use")) map.set(name, f);
    }
    for (const d of sf.getVariableDeclarations()) {
        const init = d.getInitializer();
        if (d.getName().startsWith("use") && init && (Node.isArrowFunction(init) || Node.isFunctionExpression(init))) {
            map.set(d.getName(), init);
        }
    }
    return map;
};

// True when the body calls `useMutation` or a mutation wrapper, directly or through a local helper hook of the same file.
// An unresolvable call (an import) stays unchecked. The visited set stops recursion.
const reachesWrapper = (node: Node, helpers: Map<string, Node>, visited: Set<Node> = new Set()): boolean => {
    if (visited.has(node)) return false;
    visited.add(node);
    let found = false;
    node.forEachDescendant((n) => {
        if (found) return;
        const call = n.asKind(SyntaxKind.CallExpression);
        if (!call) return;
        const callee = call.getExpression().getText();
        if (callee === "useMutation" || isMutationWrapper(callee)) found = true;
        else {
            const helper = helpers.get(callee);
            if (helper && reachesWrapper(helper, helpers, visited)) found = true;
        }
    });
    return found;
};

const WRITE_HOOK_NAME = /^use(Form|Action)/;

// Hooks exempt from F002: deliberate "trigger + poll progress" compound
// hooks for long-running BullMQ jobs (sheet resync-all). Each combines a
// mutation (start the job) with a polled useQuery (progress bar) in one
// hook so the drawer UI gets both from a single call — not accidental
// READ/WRITE mixing. Each entry must carry a one-line reason.
const F002_EXEMPT = new Set<string>([
    // useFGResyncAll / useRMResyncAll / useSupplierResyncAll / useFragranceResyncAll:
    // mutation starts the resync-all BullMQ job; the same hook polls
    // getResyncAllStatus() so the drawer shows live progress without a second
    // hook call at every call site. (decided 2026-07-16)
    "useFGResyncAll",
    "useRMResyncAll",
    "useSupplierResyncAll",
    "useFragranceResyncAll",
]);

/**
 * F002 enforces the frontend-api-client hook split "READ / WRITE / ACTION":
 * 1. A single exported hook must not mix useQuery and a mutation in the same body.
 * 2. A hook that calls `useMutation` or a local `use*Mutation` wrapper, directly or through a local
 *    helper hook, is named `useForm*` or `useAction*` (FD10). Existing violations sit in
 *    `f002-baseline.ts` (the QC wrapper hooks and the direct hooks); a stale entry fails the check.
 */
const hookKey = (path: string, name: string): string => {
    const at = path.indexOf("src/features/");
    return `${at >= 0 ? path.slice(at) : path}#${name}`;
};

export const createF002 = (baseline: ReadonlySet<string>): ConventionRule => ({
    id: "F002",
    severity: "error",
    check: (project: Project): Violation[] => {
        const violations: Violation[] = [];
        const seen = new Set<string>();
        for (const sf of hookFiles(project)) {
            const helpers = localHooks(sf);
            for (const fn of exportedFns(sf)) {
                const key = hookKey(sf.getFilePath(), fn.name);
                const wraps = reachesWrapper(fn.node, helpers);
                const badName = wraps && !WRITE_HOOK_NAME.test(fn.name);
                if (badName) seen.add(key);
                if (badName && !baseline.has(key)) {
                    violations.push(
                        violation(
                            "F002",
                            "error",
                            fn.node,
                            `Hook '${fn.name}' calls useMutation or a mutation wrapper — name it useForm* or useAction* (FD10)`,
                        ),
                    );
                }
                if (F002_EXEMPT.has(fn.name)) continue;
                const hasQuery = callsMatching(fn.node, (c) => c === "useQuery");
                const hasMutation = wraps || callsMatching(fn.node, (c) => c === "useMutation");
                if (hasQuery && hasMutation) {
                    violations.push(
                        violation(
                            "F002",
                            "error",
                            fn.node,
                            `Hook '${fn.name}' calls both useQuery and useMutation — split READ and WRITE into separate hooks (see frontend-api-client hook split)`,
                        ),
                    );
                }
            }
        }
        for (const entry of baseline) {
            if (seen.has(entry)) continue;
            violations.push({
                rule: "F002",
                severity: "error",
                file: "apps/web/scripts/conventions/f002-baseline.ts",
                line: 1,
                message: `Stale baseline entry '${entry}' — the hook no longer violates or no longer exists; delete the entry`,
            });
        }
        return violations;
    },
});

export const f002: ConventionRule = createF002(F002_BASELINE);
