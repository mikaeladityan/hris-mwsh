import { Node, SyntaxKind, type ObjectLiteralExpression } from "ts-morph";
import {
    type ConventionRule,
    type Violation,
    productionSourceFiles,
    violation,
} from "./_shared.js";

const initializerOf = (object: ObjectLiteralExpression, name: string): Node | undefined => {
    const property = object.getProperty(name);
    if (!property) return undefined;
    return Node.isPropertyAssignment(property) ? property.getInitializer() : property;
};

const hasMetaLabel = (object: ObjectLiteralExpression): boolean => {
    const meta = initializerOf(object, "meta")?.asKind(SyntaxKind.ObjectLiteralExpression);
    return meta?.getProperty("label") !== undefined;
};

// A renderer is an arrow function, a function expression, or a helper call that returns
// one (`header: plainHeader("Grup")`). The rule is syntactic, so every call counts.
const isRenderer = (header: Node): boolean =>
    Node.isArrowFunction(header) || Node.isFunctionExpression(header) || Node.isCallExpression(header);

// An empty string header gives the panel an empty row (`header: ""` on an action column).
const isBlank = (header: Node): boolean =>
    (Node.isStringLiteral(header) || Node.isNoSubstitutionTemplateLiteral(header)) && header.getLiteralText().trim() === "";

// F008 — a table column whose `header` is a renderer MUST set `meta.label`. The column
// settings panel cannot read a renderer, so without the label it shows the raw column id
// (FU09). A column is an object with `id` or `accessorKey`, or an object that spreads
// another column and replaces `header`. A string, template, or identifier header passes:
// the panel shows it as is. An empty string header needs the label too. Group columns (`columns`) and the reserved `select` column
// are not listed in the panel.
export const f008: ConventionRule = {
    id: "F008",
    severity: "error",
    check: (project) => {
        const violations: Violation[] = [];
        for (const sf of productionSourceFiles(project)) {
            for (const object of sf.getDescendantsOfKind(SyntaxKind.ObjectLiteralExpression)) {
                const header = initializerOf(object, "header");
                if (!header || (!isRenderer(header) && !isBlank(header))) continue;
                const id = initializerOf(object, "id") ?? initializerOf(object, "accessorKey");
                const spreadsColumn = object.getProperties().some((property) => Node.isSpreadAssignment(property));
                if ((!id && !spreadsColumn) || object.getProperty("columns")) continue;
                if (id?.asKind(SyntaxKind.StringLiteral)?.getLiteralValue() === "select") continue;
                if (hasMetaLabel(object)) continue;
                violations.push(
                    violation(
                        "F008",
                        "error",
                        header,
                        "Kolom dengan header renderer atau header kosong wajib punya meta.label (teks header tabel) supaya panel Kolom tidak menampilkan id mentah atau baris kosong (FU09).",
                    ),
                );
            }
        }
        return violations;
    },
};
