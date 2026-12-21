import type { Project } from "ts-morph";
import { type ConventionRule, type Violation, componentFiles } from "./_shared.js";

const MAX_LINES = 400;

export const f003: ConventionRule = {
    id: "F003",
    severity: "warn",
    check: (project: Project): Violation[] => {
        const violations: Violation[] = [];
        for (const sf of componentFiles(project)) {
            const lineCount = sf.getEndLineNumber();
            if (lineCount > MAX_LINES) {
                violations.push({
                    rule: "F003",
                    severity: "warn",
                    file: sf.getFilePath().replace(`${process.cwd()}/`, ""),
                    line: 1,
                    message: `Component file is ${lineCount} lines (limit ${MAX_LINES}) — split per frontend-ui skill (Splitting a large component)`,
                });
            }
        }
        return violations;
    },
};
