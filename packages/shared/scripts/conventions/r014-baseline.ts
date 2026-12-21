// Known R014 hits: hand-written list envelopes and local paging helpers (H01, ADR 0022, #537).
// Debt rows go away when their list moves to zPaginated; a stale row fails the gate, so this list only shrinks.
// The four integration rows are permanent exceptions (ADR 0022 §3).
export interface R014BaselineEntry {
  /** Repo-relative path, for example `packages/shared/src/qc/issue/issue.schema.ts`. */
  file: string;
  /** Name of the top-level declaration that holds the hit (an exported schema or a helper). */
  symbol: string;
  reason: string;
}

export const R014_BASELINE: R014BaselineEntry[] = [
];
