import { SyntaxKind } from "ts-morph";
import {
    type ConventionRule,
    type Violation,
    exportedFns,
    serviceFiles,
    violation,
} from "./_shared.js";

const MUTATIONS = new Set([
    "create",
    "update",
    "delete",
    "upsert",
    "createMany",
    "updateMany",
    "deleteMany",
]);

// Heuristic: within one exported service function, count Prisma mutation calls
// whose receiver chain starts with `prisma` or `tx`. If >=2 and the function
// never calls `$transaction`, flag it.
export const r003: ConventionRule = {
    id: "R003",
    severity: "error",
    check: (project) => {
        const violations: Violation[] = [];
        for (const sf of serviceFiles(project)) {
            for (const fn of exportedFns(sf)) {
                let mutations = 0;
                let hasTransaction = false;
                fn.node.forEachDescendant((n) => {
                    const call = n.asKind(SyntaxKind.CallExpression);
                    if (!call) return;
                    const pae = call
                        .getExpression()
                        .asKind(SyntaxKind.PropertyAccessExpression);
                    if (!pae) return;
                    const method = pae.getName();
                    if (method === "$transaction") {
                        hasTransaction = true;
                        return;
                    }
                    const receiver = pae.getExpression().getText();
                    if (MUTATIONS.has(method) && /^(prisma|tx)\b/.test(receiver)) {
                        mutations += 1;
                    }
                });
                if (mutations >= 2 && !hasTransaction) {
                    violations.push(
                        violation(
                            "R003",
                            "error",
                            fn.node,
                            `Service '${fn.name}' punya ${mutations} mutasi tanpa prisma.$transaction (atomicity)`,
                        ),
                    );
                }
            }
        }
        return violations;
    },
};
