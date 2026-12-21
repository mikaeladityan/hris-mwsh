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

export const schemaFiles = (p: Project): SourceFile[] =>
    p
        .getSourceFiles()
        .filter((sf) => sf.getFilePath().endsWith(".schema.ts"));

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

export { SyntaxKind };
