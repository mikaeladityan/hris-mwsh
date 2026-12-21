import { SyntaxKind, type Project, type SourceFile } from "ts-morph";
import { type ConventionRule, type Violation, productionSourceFiles, schemaFiles, serviceFiles, violation } from "./_shared.js";

// F005 (ADR 0032 §5): the web keeps no copy of a wire schema. A request, response, query, or param shape is the generated
// type of `@hris/contract` (named in `src/lib/contract-types.ts`). `@hris/shared` holds the form schemas only.
const EXPORTED_SCHEMA_NAME = /Schema$/;
const WIRE_RESPONSE_NAME = /^(?:Response|Param)/;
const DERIVATIVE_TYPE = /^(Request|Query)|(?:Body|Query)$/;
const SHARED_MODULE = /^@hris\/shared(?:\/|$)/;

/** A `Response…` or `Param…` name from `@hris/shared`: that package no longer holds a wire shape. */
const checkWireImportsFromShared = (sf: SourceFile): Violation[] =>
    sf.getImportDeclarations()
        .filter((declaration) => SHARED_MODULE.test(declaration.getModuleSpecifierValue()))
        .flatMap((declaration) => declaration.getNamedImports())
        .filter((namedImport) => WIRE_RESPONSE_NAME.test(namedImport.getName()))
        .map((namedImport) =>
            violation(
                "F005",
                "error",
                namedImport,
                `'${namedImport.getName()}' is a wire shape: import the generated type from @hris/contract (src/lib/contract-types.ts)`,
            ),
        );

const checkServiceContractExports = (sf: SourceFile): Violation[] => {
    const violations: Violation[] = [];
    const sharedSchemaImports = new Set(
        sf.getImportDeclarations()
            .filter((declaration) => SHARED_MODULE.test(declaration.getModuleSpecifierValue()))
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
                    const wire = WIRE_RESPONSE_NAME.test(d.getName());
                    violations.push({
                        rule: "F005",
                        severity: wire ? "error" : "warn",
                        file: sf.getFilePath().replace(`${process.cwd()}/`, ""),
                        line: d.getStartLineNumber(),
                        message: wire
                            ? `'${d.getName()}' is a local wire schema: use the generated type of @hris/contract`
                            : `'${d.getName()}' is defined locally with z.object(...) instead of imported from @hris/shared (a form schema belongs there; a wire shape is a @hris/contract type)`,
                    });
                }
            }
        }
        for (const sf of serviceFiles(project)) {
            violations.push(...checkServiceContractExports(sf));
        }
        for (const sf of productionSourceFiles(project)) {
            violations.push(...checkWireImportsFromShared(sf));
        }
        return violations;
    },
};
