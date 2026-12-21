// S1 (A02): find imports from one top-level feature into another.
// A top-level feature is the first folder under `src/modules/application/`. Every non-test file of a
// feature counts (service, controller, worker, shared helper), and a relative specifier is resolved
// before the check: `../../forecast/...` reaches the forecast feature without naming the full path.
import { posix } from "node:path";

export interface SourceFile {
    /** Path relative to `apps/api`, for example `src/modules/application/purchase/po/po.service.ts`. */
    path: string;
    content: string;
}

export interface CrossFeatureImport {
    /** The importing file, relative to `apps/api`. */
    file: string;
    /** The resolved import target, relative to `apps/api`. */
    target: string;
}

// CA-F2: every source extension counts; test files are not scanned.
export const S1_SOURCE_GLOB = "src/modules/application/**/*.{ts,tsx,mts,cts,js}";
export const isS1SourcePath = (path: string): boolean =>
    /\.(?:[cm]?[jt]s|tsx)$/.test(path) && !/\.(?:test|spec)\.[cm]?[jt]sx?$/.test(path);

export const featureOf = (path: string): string | null => {
    const m = path.match(/^src\/modules\/application\/([^/]+)\//);
    return m ? m[1]! : null;
};

// `from "./x"` (import and re-export) and `import("./x")`, with a relative or an alias specifier.
// Aliases: `@/x` and `src/x` both mean `apps/api/src/x`. Package names (`@prisma/client`, `hono`) match neither.
const SPECIFIER = /(?:\bfrom\s+|\bimport\s*\(\s*)["']((?:\.{1,2}|@|src)\/[^"']+)["']/g;

const resolveSpecifier = (from: string, specifier: string): string => {
    if (specifier.startsWith("@/")) return posix.normalize(`src/${specifier.slice(2)}`);
    if (specifier.startsWith("src/")) return posix.normalize(specifier);
    return posix.normalize(posix.join(posix.dirname(from), specifier));
};

export function findCrossFeatureImports(files: SourceFile[]): CrossFeatureImport[] {
    const hits: CrossFeatureImport[] = [];
    for (const file of files) {
        if (!isS1SourcePath(file.path)) continue;
        const own = featureOf(file.path);
        if (!own) continue;
        for (const match of file.content.matchAll(SPECIFIER)) {
            const target = resolveSpecifier(file.path, match[1]!);
            const reached = featureOf(target);
            if (reached !== null && reached !== own) hits.push({ file: file.path, target });
        }
    }
    return hits;
}

export interface BaselineCheck {
    /** Hits that no baseline row covers: new violations. */
    unlisted: CrossFeatureImport[];
    /** Baseline rows that match no hit: the import moved, so the row must go. */
    stale: CrossFeatureImport[];
}

const keyOf = (entry: CrossFeatureImport): string => `${entry.file} -> ${entry.target}`;

export function compareWithBaseline(hits: CrossFeatureImport[], baseline: CrossFeatureImport[]): BaselineCheck {
    const listed = new Set(baseline.map(keyOf));
    const found = new Set(hits.map(keyOf));
    return {
        unlisted: hits.filter((hit) => !listed.has(keyOf(hit))),
        stale: baseline.filter((row) => !found.has(keyOf(row))).map(({ file, target }) => ({ file, target })),
    };
}

/** A declared provider edge of ADR 0030 (lane E). `from` and `to` are path prefixes relative to `apps/api`. */
export interface AllowedEdge {
    from: string;
    to: string;
    reason: string;
    /** The module doc that records the edge, relative to the repository root. */
    doc: string;
}

export interface EdgeCheck {
    /** Hits that no edge covers. */
    remaining: CrossFeatureImport[];
    /** Edges that match no hit: the import is gone, so the edge must go. */
    staleEdges: AllowedEdge[];
}

const coveredBy = (hit: CrossFeatureImport, edge: AllowedEdge): boolean =>
    hit.file.startsWith(edge.from) && hit.target.startsWith(edge.to);

export function applyAllowedEdges(hits: CrossFeatureImport[], edges: AllowedEdge[]): EdgeCheck {
    return {
        remaining: hits.filter((hit) => !edges.some((edge) => coveredBy(hit, edge))),
        staleEdges: edges.filter((edge) => !hits.some((hit) => coveredBy(hit, edge))),
    };
}

export interface S1Result {
    violations: string[];
}

/** The whole S1 check: edges first, then the baseline rows of the hits that remain. */
export function checkS1(files: SourceFile[], baseline: CrossFeatureImport[], edges: AllowedEdge[]): S1Result {
    const hits = findCrossFeatureImports(files);
    const { remaining, staleEdges } = applyAllowedEdges(hits, edges);
    const found = new Set(hits.map(keyOf));
    const listed = new Set(baseline.map(keyOf));
    return {
        violations: [
            ...remaining.filter((hit) => !listed.has(keyOf(hit))).map((hit) => `[S1] new cross-feature import: ${hit.file} -> ${hit.target}`),
            ...baseline.filter((row) => !found.has(keyOf(row))).map((row) => `[S1] stale s1-baseline.ts row (import moved; delete the row): ${row.file} -> ${row.target}`),
            ...staleEdges.map((edge) => `[S1] stale s1-allowed-edges.ts edge (no import matches; delete the edge): ${edge.from} -> ${edge.to}`),
        ],
    };
}
