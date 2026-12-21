import type { Project } from "ts-morph";
import { type ConventionRule, type Violation } from "./_shared.js";

const featureOf = (path: string): string | null => {
    const m = path.match(/\/src\/features\/([^/]+)\//);
    return m ? m[1]! : null;
};

export const fs1: ConventionRule = {
    id: "FS1",
    severity: "error",
    check: (project: Project): Violation[] => {
        const violations: Violation[] = [];
        for (const sf of project.getSourceFiles()) {
            const ownFeature = featureOf(sf.getFilePath());
            if (!ownFeature) continue;
            for (const imp of sf.getImportDeclarations()) {
                const spec = imp.getModuleSpecifierValue();
                const m = spec.match(/^@\/features\/([^/]+)\/.*\.service$/);
                if (m && m[1] !== ownFeature) {
                    violations.push({
                        rule: "FS1",
                        severity: "error",
                        file: sf.getFilePath().replace(`${process.cwd()}/`, ""),
                        line: imp.getStartLineNumber(),
                        message: `Cross-feature .service.ts import from '${m[1]}' — mutation/business logic must stay inside its owning feature; import a hook or queries factory instead (cross-feature .queries.ts/hooks are fine)`,
                    });
                }
            }
        }
        return violations;
    },
};
