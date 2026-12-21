// N1 folders baselines (A01, BR14), 2026-12-09. Paths are relative to `src/modules/application`.
// `shared/` is refused: each entry goes away when its task moves the files to the owner (stale entries fail).
// `internal/` is refused when new: an existing folder stays, and each entry names the doc that records it.
// A new entry is a design change; it needs a recorded decision in the owner module docs.
import type { InternalBaselineEntry, SharedBaselineEntry } from "./module-folders.js";

export const SHARED_BASELINE: SharedBaselineEntry[] = [];

export const INTERNAL_BASELINE: InternalBaselineEntry[] = [];
