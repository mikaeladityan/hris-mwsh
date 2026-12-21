import type { Node, Project, SourceFile } from "ts-morph";
import { type Severity, type Violation, productionSourceFiles, violation } from "./_shared.js";

/** One raw finding of a baselined rule: a stable key plus the violation it reports. */
export interface Finding {
    base: string;
    violation: Violation;
}

/** File path relative to `apps/web` (`src/...`), the same for the real run and in-memory fixtures. */
export const relPath = (sf: SourceFile): string => {
    const path = sf.getFilePath();
    const cwd = `${process.cwd()}/`;
    return path.startsWith(cwd) ? path.slice(cwd.length) : path.replace(/^\//, "");
};

export const finding = (
    rule: string,
    severity: Severity,
    node: Node,
    base: string,
    message: string,
): Finding => ({ base, violation: violation(rule, severity, node, message) });

/** Adds `#2`, `#3`, ... to a repeated key so each occurrence has its own baseline entry. */
export const withOrdinals = (findings: Finding[]): Array<{ key: string; violation: Violation }> => {
    const seen = new Map<string, number>();
    return findings.map((f) => {
        const n = (seen.get(f.base) ?? 0) + 1;
        seen.set(f.base, n);
        return { key: n === 1 ? f.base : `${f.base}#${n}`, violation: f.violation };
    });
};

/**
 * A baselined rule reports (1) every finding whose key is not in the baseline, and
 * (2) every baseline entry that no finding matches (stale). The baseline only shrinks.
 */
export const applyBaseline = (
    rule: string,
    baselineFile: string,
    findings: Finding[],
    baseline: readonly string[],
): Violation[] => {
    const keyed = withOrdinals(findings);
    const known = new Set(baseline);
    const live = new Set(keyed.map((k) => k.key));
    const unlisted = keyed.filter((k) => !known.has(k.key)).map((k) => k.violation);
    const stale: Violation[] = baseline
        .filter((entry) => !live.has(entry))
        .map((entry) => ({
            rule,
            severity: "error",
            file: `scripts/conventions/${baselineFile}`,
            line: 1,
            message: `Stale baseline entry '${entry}' — the violation is gone; delete the entry from ${baselineFile}`,
        }));
    return [...unlisted, ...stale];
};

/** Keys of all findings, for the script that writes a baseline file. */
export const baselineKeys = (findings: Finding[]): string[] =>
    withOrdinals(findings).map((k) => k.key);

/** Production files of `apps/web/src`. The tsconfig also pulls in `packages/shared` and `apps/api` sources. */
export const webProductionFiles = (project: Project): SourceFile[] =>
    productionSourceFiles(project).filter((sf) => relPath(sf).startsWith("src/"));
