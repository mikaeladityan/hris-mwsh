// S1 (A02) allow list: the declared provider edges between top-level features (ADR 0030).
// An edge is a decision, not debt. `from` and `to` are path prefixes relative to `apps/api`; a trailing
// slash means a folder, `.js` at the end means one file. A new edge needs an entry with a reason and a doc.
// An edge that matches no import is stale and fails the gate.
import type { AllowedEdge } from "./cross-feature-imports.js";

export const S1_ALLOWED_EDGES: AllowedEdge[] = [];
