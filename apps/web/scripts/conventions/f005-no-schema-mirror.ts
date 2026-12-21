import { SyntaxKind, type Project, type SourceFile } from "ts-morph";
import { type ConventionRule, type Violation, schemaFiles, serviceFiles, violation } from "./_shared.js";

const EXPORTED_SCHEMA_NAME = /Schema$/;
const DERIVATIVE_TYPE = /^(Request|Query)|(?:Body|Query)$/;

const checkServiceContractExports = (sf: SourceFile): Violation[] => {
    const violations: Violation[] = [];
    const sharedSchemaImports = new Set(
        sf.getImportDeclarations()
            .filter((declaration) => declaration.getModuleSpecifierValue().startsWith("@hris/shared/"))
            .flatMap((declaration) => declaration.getNamedImports())
            .map((namedImport) => namedImport.getName()),
    );

    for (const declaration of sf.getExportDeclarations()) {
        for (const namedExport of declaration.getNamedExports()) {
            if (!sharedSchemaImports.has(namedExport.getName()) || !namedExport.getName().endsWith("Schema")) continue;
            violations.push(violation(
                "F005",
                "error",
                namedExport,
                "Service consumers must import shared schemas directly from @hris/shared, not re-export them",
            ));
        }
    }

    for (const alias of sf.getTypeAliases()) {
        if (!alias.isExported() || !DERIVATIVE_TYPE.test(alias.getName())) continue;
        violations.push(violation(
            "F005",
            "error",
            alias,
            "Keep derivative request/query types inline in consumer signatures; do not export named service aliases",
        ));
    }

    return violations;
};

export const f005: ConventionRule = {
    id: "F005",
    severity: "warn",
    check: (project: Project): Violation[] => {
        const violations: Violation[] = [];
        for (const sf of schemaFiles(project)) {
            for (const d of sf.getVariableDeclarations()) {
                if (!d.isExported() || !EXPORTED_SCHEMA_NAME.test(d.getName())) continue;
                const init = d.getInitializer();
                if (!init) continue;
                const call = init.asKind(SyntaxKind.CallExpression);
                if (!call) continue;
                // Direct `z.object(...)`/`z.array(...)` etc — not `.extend()` chained
                // onto an imported base schema.
                if (call.getExpression().getText().startsWith("z.")) {
                    violations.push({
                        rule: "F005",
                        severity: "warn",
                        file: sf.getFilePath().replace(`${process.cwd()}/`, ""),
                        line: d.getStartLineNumber(),
                        message: `'${d.getName()}' is defined locally with z.object(...) instead of imported from @hris/shared (SP4 migration debt — see frontend-api-client)`,
                    });
                }
            }
        }
        for (const sf of serviceFiles(project)) {
            violations.push(...checkServiceContractExports(sf));
        }
        return violations;
    },
};
