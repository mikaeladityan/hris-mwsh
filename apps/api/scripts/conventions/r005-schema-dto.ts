import { Node } from "ts-morph";
import {
    type ConventionRule,
    type Violation,
    schemaFiles,
    violation,
} from "./_shared.js";

// R005 — H01 Iron Law (L348). BE `*.schema.ts` files only re-export the wire schemas of `@hris/shared`.
// 1. every exported local `XSchema` const has an exported `XDTO` type (job payloads, internal schemas);
// 2. no exported local const is named like a wire schema (`Request|Response|Query|Param…Schema`);
// 3. no exported local const is only a `.partial()`/`.pick()`/`.omit()`/`.required()` chain on a schema name;
// 4. no re-export of a wire-named symbol (alias or original name) comes from a module outside `@hris/shared`.
// `export * from` is not read: it has no symbol names. The `packages/shared` R005 checks the other side.

const WIRE_SCHEMA_NAME = /^(Request|Response|Query|Param)[A-Z]\w*Schema$/;
const DERIVATIVE_CALLS = new Set(["partial", "pick", "omit", "required"]);
// `.describe()` and `.meta()` change neither the shape nor the validation, so a chain skips them.
const TRANSPARENT_CALLS = new Set(["describe", "meta"]);

const isSharedSpecifier = (specifier: string): boolean =>
    specifier === "@hris/shared" || specifier.startsWith("@hris/shared/");

/** `Base.partial().omit({…})` → `{ base: "Base", calls: ["partial", "omit"] }`. `.describe()` and `.meta()` are skipped; any other call gives `null`. */
const mechanicalChain = (
    initializer: Node | undefined,
): { base: string; calls: string[] } | null => {
    const calls: string[] = [];
    let current = initializer;
    while (current && Node.isCallExpression(current)) {
        const callee = current.getExpression();
        if (!Node.isPropertyAccessExpression(callee)) return null;
        const callName = callee.getName();
        if (TRANSPARENT_CALLS.has(callName)) {
            current = callee.getExpression();
            continue;
        }
        if (!DERIVATIVE_CALLS.has(callName)) return null;
        calls.unshift(callName);
        current = callee.getExpression();
    }
    if (calls.length === 0 || !current || !Node.isIdentifier(current)) return null;
    return { base: current.getText(), calls };
};

export const r005: ConventionRule = {
    id: "R005",
    severity: "error",
    check: (project) => {
        const violations: Violation[] = [];
        for (const sf of schemaFiles(project)) {
            const exportedConsts = sf
                .getVariableDeclarations()
                .filter((d) => d.isExported());
            const dtoNames = new Set(
                sf
                    .getTypeAliases()
                    .filter((t) => t.isExported())
                    .map((t) => t.getName()),
            );

            for (const decl of exportedConsts) {
                const name = decl.getName();
                if (WIRE_SCHEMA_NAME.test(name)) {
                    violations.push(
                        violation(
                            "R005",
                            "error",
                            decl,
                            `Skema wire '${name}' dilarang dideklarasi di file BE (H01 Iron Law): definisikan di @hris/shared lalu re-export`,
                        ),
                    );
                    continue;
                }
                const chain = mechanicalChain(decl.getInitializer());
                if (chain) {
                    const calls = chain.calls.map((call) => `.${call}()`).join("");
                    violations.push(
                        violation(
                            "R005",
                            "error",
                            decl,
                            `Schema '${name}' hanya turunan mekanis ${chain.base}${calls} (H01 Iron Law): turunkan di route, jangan ekspor`,
                        ),
                    );
                }
                if (name.endsWith("Schema")) {
                    const dto = name.replace(/Schema$/, "DTO");
                    if (!dtoNames.has(dto)) {
                        violations.push(
                            violation(
                                "R005",
                                "error",
                                decl,
                                `Schema '${name}' wajib punya 'export type ${dto} = z.input<typeof ${name}>'`,
                            ),
                        );
                    }
                }
            }

            for (const exportDecl of sf.getExportDeclarations()) {
                const specifier = exportDecl.getModuleSpecifierValue();
                if (specifier === undefined || isSharedSpecifier(specifier)) continue;
                for (const named of exportDecl.getNamedExports()) {
                    const original = named.getName();
                    const alias = named.getAliasNode()?.getText();
                    const wireName = [alias, original].find(
                        (candidate) => candidate !== undefined && WIRE_SCHEMA_NAME.test(candidate),
                    );
                    if (wireName === undefined) continue;
                    violations.push(
                        violation(
                            "R005",
                            "error",
                            named,
                            `Re-export skema wire '${wireName}' dari '${specifier}' dilarang (H01 Iron Law): skema wire hanya dari @hris/shared`,
                        ),
                    );
                }
            }
        }
        return violations;
    },
};
