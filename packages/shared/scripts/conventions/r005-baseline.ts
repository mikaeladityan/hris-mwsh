// Known R005 hits that predate the mechanical-derivative check (H01 Iron Law, L348).
// Each entry needs a reason. A fix is an `@hris/shared` contract change, so it has its own job.
// An entry that no longer matches a hit is an error: this list can only shrink.
export interface R005BaselineEntry {
  /** Repo-relative path, for example `packages/shared/src/outlet/outlet.schema.ts`. */
  file: string;
  /** Exported const or type alias name. */
  symbol: string;
  reason: string;
}

export const R005_BASELINE: R005BaselineEntry[] = [];
