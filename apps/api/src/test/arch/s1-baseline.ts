// Known S1 (A02) hits of lane L (ADR 0030): imports from one top-level feature into another, found when S1 started to resolve
// relative specifiers and to read every non-test file (2026-12-08, docs/plans/2026-12-08-sop-gate-gaps.md).
// T16, T17, and T18 delete these rows when they lift the helpers. The declared provider edges of lane E live in
// s1-allowed-edges.ts. A row goes away when its import moves; a stale row fails the gate, so this list only shrinks.
export interface S1BaselineEntry {
    /** Importing file, relative to `apps/api`. */
    file: string;
    /** Resolved import target, relative to `apps/api`. */
    target: string;
    reason: string;
}

export const S1_BASELINE: S1BaselineEntry[] = [
];
