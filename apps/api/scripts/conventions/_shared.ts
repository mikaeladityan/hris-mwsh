import { Project, SourceFile, SyntaxKind, type Node } from "ts-morph";

export type Severity = "error" | "warn";

export interface Violation {
    rule: string;
    severity: Severity;
    file: string;
    line: number;
    message: string;
}

export interface ConventionRule {
    id: string;
    severity: Severity;
    check: (project: Project) => Violation[];
}

const bySuffix = (project: Project, suffix: string): SourceFile[] =>
    project
        .getSourceFiles()
        .filter(
            (sf) =>
                sf.getFilePath().endsWith(suffix) &&
                sf.getFilePath().includes("/src/modules/"),
        );

export const serviceFiles = (p: Project): SourceFile[] => bySuffix(p, ".service.ts");
export const controllerFiles = (p: Project): SourceFile[] =>
    bySuffix(p, ".controller.ts");
export const schemaFiles = (p: Project): SourceFile[] => bySuffix(p, ".schema.ts");
export const routeFiles = (p: Project): SourceFile[] => bySuffix(p, ".route.ts");

export const productionSourceFiles = (project: Project): SourceFile[] =>
    project.getSourceFiles().filter((sf) => {
        const path = sf.getFilePath();
        return (
            path.includes("/src/") &&
            !path.includes("/src/test/") &&
            !/\.(?:test|spec)\.[cm]?[jt]sx?$/.test(path) &&
            !/\.gen\.[cm]?[jt]sx?$/.test(path) &&
            !path.includes("/generated/") &&
            !path.endsWith(".d.ts")
        );
    });

export interface ExportedFn {
    name: string;
    node: Node;
}

/**
 * Exported top-level functions in both styles the codebase uses:
 * `export const x = async (...) => {...}` (arrow const, SOP template) and
 * `export async function x(...) {...}` (function declaration, e.g. auth).
 */
export const exportedFns = (sf: SourceFile): ExportedFn[] => {
    const result: ExportedFn[] = [];

    for (const d of sf.getVariableDeclarations()) {
        if (
            d.isExported() &&
            d.getInitializerIfKind(SyntaxKind.ArrowFunction) !== undefined
        ) {
            result.push({ name: d.getName(), node: d.getInitializerOrThrow() });
        }
    }

    for (const f of sf.getFunctions()) {
        const name = f.getName();
        if (f.isExported() && name !== undefined) {
            result.push({ name, node: f });
        }
    }

    return result;
};

export const violation = (
    rule: string,
    severity: Severity,
    node: Node,
    message: string,
): Violation => ({
    rule,
    severity,
    file: node.getSourceFile().getFilePath().replace(`${process.cwd()}/`, ""),
    line: node.getStartLineNumber(),
    message,
});
