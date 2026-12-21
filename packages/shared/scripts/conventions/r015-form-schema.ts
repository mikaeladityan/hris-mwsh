import { Node, SyntaxKind, type SourceFile } from "ts-morph";
import type { ConventionRule, Violation } from "./_shared.js";

// R015 — form schemas only (ADR 0032 §5, L246). `@hris/shared` keeps Zod schemas for forms and URL filters. Two checks on
// every `*.schema.ts` file:
// 1. no exported `Response*Schema` or `Param*Schema`: a response or a path param is a wire shape, and the wire shape is
//    the generated type of `@hris/contract`;
// 2. a file with a `z.object(…)` has a `satisfies ContractSchema<…>` or `satisfies ContractQuery<…>` expression, so a
//    contract change breaks the form at type check.

const WIRE_ONLY_NAME = /^(?:Response|Param)\w*Schema$/;
const ZOD_OBJECT_FACTORIES = new Set(["object", "strictObject", "looseObject"]);
const CONTRACT_TYPES = new Set(["ContractSchema", "ContractQuery"]);

const displayPath = (file: SourceFile): string => file.getFilePath().replace(`${process.cwd()}/`, "");

const violation = (file: SourceFile, line: number, message: string): Violation => ({
  rule: "R015",
  severity: "error",
  file: displayPath(file),
  line,
  message,
});

const firstZodObject = (file: SourceFile): number | undefined => {
  for (const call of file.getDescendantsOfKind(SyntaxKind.CallExpression)) {
    const callee = call.getExpression();
    if (
      Node.isPropertyAccessExpression(callee) &&
      callee.getExpression().getText() === "z" &&
      ZOD_OBJECT_FACTORIES.has(callee.getName())
    ) {
      return call.getStartLineNumber();
    }
  }
  return undefined;
};

const hasContractSatisfies = (file: SourceFile): boolean =>
  file.getDescendantsOfKind(SyntaxKind.SatisfiesExpression).some((expression) => {
    const type = expression.getTypeNode();
    return Node.isTypeReference(type) && CONTRACT_TYPES.has(type.getTypeName().getText());
  });

export const r015: ConventionRule = {
  id: "R015",
  severity: "error",
  check: (project) => {
    const violations: Violation[] = [];
    const files = project.getSourceFiles().filter((file) => {
      const path = file.getFilePath();
      return path.endsWith(".schema.ts") && path.includes("/src/") && !/\.(?:test|spec)\.ts$/.test(path);
    });
    for (const file of files) {
      for (const declaration of file.getVariableDeclarations().filter((decl) => decl.isExported())) {
        const name = declaration.getName();
        if (WIRE_ONLY_NAME.test(name)) {
          violations.push(
            violation(file, declaration.getStartLineNumber(), `Schema '${name}' is a wire schema: use the generated type of @hris/contract`),
          );
        }
      }
      const objectLine = firstZodObject(file);
      if (objectLine !== undefined && !hasContractSatisfies(file)) {
        violations.push(
          violation(file, objectLine, "Form schema file has no `satisfies ContractSchema<…>` or `satisfies ContractQuery<…>` (ADR 0032 §5)"),
        );
      }
    }
    return violations;
  },
};
