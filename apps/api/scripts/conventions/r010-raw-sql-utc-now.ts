import { SyntaxKind } from "ts-morph";
import {
    type ConventionRule,
    type Violation,
    productionSourceFiles,
    violation,
} from "./_shared.js";

// Session-zone clock functions, in any letter case, not followed by AT TIME ZONE.
const SESSION_CLOCK = /\b(?:now\(\)|current_timestamp|localtimestamp)(?!\s+at\s+time\s+zone)/i;

// R010 — Prisma maps DateTime to `timestamp without time zone` and reads the stored value as UTC.
// `NOW()` in raw SQL returns the time of the database session zone, so a non-UTC session stores a
// wrong time (#147). Raw SQL writes `NOW() AT TIME ZONE 'UTC'`. Only string and template literal
// text is checked, so `Date.now()` and comments never match.
export const r010: ConventionRule = {
    id: "R010",
    severity: "error",
    check: (project) => {
        const violations: Violation[] = [];
        const literalKinds = [
            SyntaxKind.StringLiteral,
            SyntaxKind.NoSubstitutionTemplateLiteral,
            SyntaxKind.TemplateHead,
            SyntaxKind.TemplateMiddle,
            SyntaxKind.TemplateTail,
        ];
        for (const sf of productionSourceFiles(project)) {
            sf.forEachDescendant((node) => {
                if (!literalKinds.includes(node.getKind())) return;
                if (!SESSION_CLOCK.test(node.getText())) return;
                violations.push(
                    violation(
                        "R010",
                        "error",
                        node,
                        "Raw SQL memakai jam zona sesi DB — tulis NOW() AT TIME ZONE 'UTC' (kolom timestamp tanpa zona dibaca Prisma sebagai UTC).",
                    ),
                );
            });
        }
        return violations;
    },
};
