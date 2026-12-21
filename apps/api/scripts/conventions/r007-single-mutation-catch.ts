import { SyntaxKind, type Node } from "ts-morph";
import {
    type ConventionRule,
    type Violation,
    exportedFns,
    serviceFiles,
    violation,
} from "./_shared.js";

const SINGLE_RECORD = new Set(["update", "delete", "upsert"]);

// A mutation inside a `$transaction(...)` is atomic — error handling belongs at
// the transaction level, not per statement — so it is exempt from R007.
const isInsideTransaction = (node: Node): boolean =>
    node.getFirstAncestor((a) => {
        const c = a.asKind(SyntaxKind.CallExpression);
        if (!c) return false;
        const pae = c.getExpression().asKind(SyntaxKind.PropertyAccessExpression);
        return pae?.getName() === "$transaction";
    }) !== undefined;

// R007 (warn) — a single-record update/delete/upsert on prisma/tx that is not
// inside a try/catch (and not inside a $transaction) is likely missing
// P2025/P2002 mapping.
export const r007: ConventionRule = {
    id: "R007",
    severity: "warn",
    check: (project) => {
        const violations: Violation[] = [];
        for (const sf of serviceFiles(project)) {
            for (const fn of exportedFns(sf)) {
                fn.node.forEachDescendant((n) => {
                    const call = n.asKind(SyntaxKind.CallExpression);
                    if (!call) return;
                    const pae = call
                        .getExpression()
                        .asKind(SyntaxKind.PropertyAccessExpression);
                    if (!pae || !SINGLE_RECORD.has(pae.getName())) return;
                    if (!/^(prisma|tx)\b/.test(pae.getExpression().getText())) return;
                    if (isInsideTransaction(call)) return;
                    const inTry = call.getFirstAncestorByKind(SyntaxKind.TryStatement);
                    if (!inTry) {
                        violations.push(
                            violation(
                                "R007",
                                "warn",
                                call,
                                `'${pae.getName()}' tanpa try/catch — petakan P2025/P2002 via prisma-errors.ts`,
                            ),
                        );
                    }
                });
            }
        }
        return violations;
    },
};
