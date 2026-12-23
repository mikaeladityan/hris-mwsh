# Review: module docs stale code paths — DESIGN round 2

- Reviewed commit: `8fbfd78e` (delta `946eac0b..8fbfd78e` on `docs/modules`, plus L601 and its index row)
- Reviewer: Codex CLI 0.179.0, model `gpt-6.1-sol`, effort `high`, `codex exec -s read-only`
- Author: claude:opus-5-5 (coordinator, round 1 fixes)
- Stage: DESIGN, delta of 47 lines pasted inline (L597)
- Verdict: **APPROVED** (1 low)

The reviewer replied in Indonesian. The finding is summarized in English.

## Summary (reviewer)

F1–F4 are fixed; every new pointer matches its symbol and its callers. The delta keeps the dated text and adds notes. L601 matches its evidence, but its index date differs.

### F5 — low — `docs/lessons/README.md:641`

Evidence: the L601 index row says 2026-12-23; `docs/lessons/L601-no-absence-from-cut-grep.md:3` says 2026-12-24.

Disposition: **accepted.** Cause: `lessons.ts new` writes the UTC date (`.agents/skills/lessons-learned/scripts/lessons.ts:66`, `toISOString`); the local date (WIB) was 2026-12-24, the commit date. The index row now says 2026-12-24. A scope-limited round 3 checks this one-line fix (`.agents/skills/orchestrator/references/review-loop.md` step 7). Follow-up, not on this branch: `lessons.ts` should write the local date (a `scripts` change needs its own review).

Coverage (reviewer): the whole delta of four docs, every new pointer, the session card composition, the Jabatan rule callers, the act-as routes, the F1–F4 dispositions, and L601 with its index row.

Limitations (reviewer): the move history in `aa917c2a` and the checkout identity (no `git`); no tests or gates.

Candidate lessons: none new.
