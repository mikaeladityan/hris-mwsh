import { Node, Project, SyntaxKind, type SourceFile, type TypeNode } from "ts-morph";
import type { ConventionRule, Violation } from "./_shared.js";
import { R005_BASELINE, type R005BaselineEntry } from "./r005-baseline.js";

// R005 — H01 Iron Law (L348). Three checks on `*.schema.ts` files of `@hris/shared`:
// 1. every exported `XSchema` const has an exported `XDTO` type;
// 2. no exported const is only a `.partial()`/`.pick()`/`.omit()`/`.required()` chain on a schema name;
// 3. no exported type alias is `Partial<…>` or an intersection with a top-level `Partial<…>` member.
// Known hits sit in `r005-baseline.ts`. A baseline entry without a hit is an error.

const DERIVATIVE_CALLS = new Set(["partial", "pick", "omit", "required"]);
// `.describe()` and `.meta()` change neither the shape nor the validation, so a chain skips them.
const TRANSPARENT_CALLS = new Set(["describe", "meta"]);

const schemaFiles = (project: Project): SourceFile[] =>
  project.getSourceFiles().filter((file) => file.getFilePath().endsWith(".schema.ts"));

const displayPath = (file: SourceFile): string => file.getFilePath().replace(`${process.cwd()}/`, "");

const violation = (file: SourceFile, line: number, message: string): Violation => ({
  rule: "R005",
  severity: "error",
  file: displayPath(file),
  line,
  message,
});

/** `Base.partial().omit({…})` → `{ base: "Base", calls: ["partial", "omit"] }`. `.describe()` and `.meta()` are skipped; any other call gives `null`. */
const mechanicalChain = (initializer: Node | undefined): { base: string; calls: string[] } | null => {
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

const unwrapParentheses = (node: TypeNode): TypeNode =>
  Node.isParenthesizedTypeNode(node) ? unwrapParentheses(node.getTypeNode()) : node;

const isPartialReference = (node: TypeNode): boolean => {
  const type = unwrapParentheses(node);
  return Node.isTypeReference(type) && type.getTypeName().getText() === "Partial";
};

const hasTopLevelPartial = (node: TypeNode): boolean => {
  const type = unwrapParentheses(node);
  if (isPartialReference(type)) return true;
  return type.getKind() === SyntaxKind.IntersectionType
    ? type.asKindOrThrow(SyntaxKind.IntersectionType).getTypeNodes().some(hasTopLevelPartial)
    : false;
};

interface Hit {
  file: SourceFile;
  symbol: string;
  line: number;
  message: string;
  /** Only a derivative hit can sit in the baseline. A missing DTO pair never does. */
  baselinable: boolean;
}

const collectHits = (file: SourceFile): Hit[] => {
  const hits: Hit[] = [];
  const dtoNames = new Set(
    file.getTypeAliases().filter((type) => type.isExported()).map((type) => type.getName()),
  );
  for (const declaration of file.getVariableDeclarations().filter((decl) => decl.isExported())) {
    const name = declaration.getName();
    const line = declaration.getStartLineNumber();
    const chain = mechanicalChain(declaration.getInitializer());
    if (chain) {
      const calls = chain.calls.map((call) => `.${call}()`).join("");
      hits.push({
        file,
        symbol: name,
        line,
        message: `Schema '${name}' hanya turunan mekanis ${chain.base}${calls} (H01 Iron Law): ekspor pasangan dasar dan turunkan di route`,
        baselinable: true,
      });
    }
    if (name.endsWith("Schema")) {
      const dtoName = name.replace(/Schema$/, "DTO");
      if (!dtoNames.has(dtoName)) {
        hits.push({
          file,
          symbol: name,
          line,
          message: `Schema '${name}' wajib punya export type ${dtoName}`,
          baselinable: false,
        });
      }
    }
  }
  for (const alias of file.getTypeAliases().filter((type) => type.isExported())) {
    const typeNode = alias.getTypeNode();
    if (typeNode && hasTopLevelPartial(typeNode)) {
      hits.push({
        file,
        symbol: alias.getName(),
        line: alias.getStartLineNumber(),
        message: `Type '${alias.getName()}' memakai Partial<…> (H01 Iron Law): ekspor pasangan dasar dan turunkan di route`,
        baselinable: true,
      });
    }
  }
  return hits;
};

/** The baseline path is repo-relative, so match the end of the absolute path: independent of the working directory. */
const matchesEntry = (hit: Hit, entry: R005BaselineEntry): boolean =>
  hit.baselinable && hit.symbol === entry.symbol && hit.file.getFilePath().endsWith(`/${entry.file}`);

export const makeR005 = (baseline: R005BaselineEntry[]): ConventionRule => ({
  id: "R005",
  severity: "error",
  check: (project) => {
    const hits = schemaFiles(project).flatMap(collectHits);
    const matched = new Set<R005BaselineEntry>();
    const violations: Violation[] = [];
    for (const hit of hits) {
      const entry = baseline.find((candidate) => matchesEntry(hit, candidate));
      if (entry) {
        matched.add(entry);
        continue;
      }
      violations.push(violation(hit.file, hit.line, hit.message));
    }
    for (const entry of baseline) {
      if (matched.has(entry)) continue;
      violations.push({
        rule: "R005",
        severity: "error",
        file: entry.file,
        line: 1,
        message: `Entri baseline '${entry.symbol}' tidak cocok dengan pelanggaran lagi: hapus dari r005-baseline.ts`,
      });
    }
    return violations;
  },
});

export const r005: ConventionRule = makeR005(R005_BASELINE);
