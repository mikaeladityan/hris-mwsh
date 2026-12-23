# Review: lessons fold 2026-12-24 — DESIGN round 1

- Reviewed commit: `29e192be` (diff `9965e1ea..29e192be`)
- Reviewer: Codex CLI 0.179.0, model `gpt-6.1-sol`, effort `high`, `codex exec -s read-only`
- Author: claude:sonnet (executor), claude:opus-5-5 (coordinator)
- Stage: DESIGN (workflow docs), one slice of 368 excerpt lines pasted inline (L597)
- Verdict: REVISE (3 medium, 3 low)

The reviewer replied in Indonesian. The reply is kept as received; the dispositions are in English.

## Reply

Verdict: REVISE
Summary: [Certain] Tiga temuan medium masih terbuka: cakupan L594 dan L600 menyempit, sedangkan L599 melewatkan benturan nomor migrasi. Alasan retirement L581 sesuai dengan review-loop dan prompt-review aturan 8.

### F1 — medium — L594 — `docs/ai-development-flow.md:208`

Evidence: the lesson says "any change under apps/api". The owner line covers only Fast changes to production source in `apps/api/internal/` or `apps/web/src/`. A chore that changes only a migration is not covered, but `scripts/check-security-quality.ts` puts `apps/api/migrations/*.sql` in the evidence scope.
Fix: keep the lesson scope and align it with the security checker.

Disposition: **accepted.** Confirmed at `scripts/check-security-quality.ts:80`: the evidence scope also holds `apps/api/migrations/*.sql` and module `queries.sql`. The owner line now names a `chore` branch and both SQL scopes.

### F2 — medium — L600 — `.agents/skills/frontend-dev-flow/references/rules.md:88`

Evidence: FD05 excepts only `AUTH_ME_KEY` at sign-in or logout. The lesson covers any server-hydrated query with no observer. The guard about `MakeQueryClient` is gone, and `frontend-testing/SKILL.md:80` orders `retry: false`, which hides the bug.
Fix: state the general condition and keep the `MakeQueryClient` need.

Disposition: **accepted.** FD05 now states the general rule with `AUTH_ME_KEY` as the example. `frontend-testing` → Query and Router in tests has an exception line for `MakeQueryClient` (`apps/web/src/lib/query.ts:3`).

### F3 — medium — L599 — `.agents/skills/branch-finish/SKILL.md:61`

Evidence: the line selects only files that "sort before the base's newest file". A branch file `00042_z.sql` with a base file `00042_a.sql` sorts after it, but its number is not above the base maximum.
Fix: compare migration numbers, not file names.

Disposition: **accepted.** The bullet now compares goose numbers and renumbers each branch file at or below the PR base maximum.

### F4 — low — L586 — `.agents/skills/branch-finish/SKILL.md:95`

Evidence: item 4 has no exception, but `AGENTS.md` says documentation-only or skill-only changes run no build or tests.
Fix: state the exception.

Disposition: **accepted.** Item 4 now runs only when the branch changes `scripts/` or a script under `.agents/skills/`. Those are the paths that `test:scripts` covers (`package.json` → `test:scripts`).

### F5 — low — L585 — `.agents/skills/feature-design/SKILL.md:139`

Evidence: the fold table names "step 6 part A item 3"; the line sits in step 3 "Find the elements", item 3.
Fix: record the deviation and the reason.

Disposition: **accepted, record only.** The permission matrix is written in step 3 item 3; step 6 part A only checks it. The agent makes the mistake while it writes the matrix, so step 3 is the right owner. The plan ledger records the deviation.

### F6 — low — fold step 4; writing standard — `.agents/skills/feature-plan/SKILL.md:168`

Evidence: new instructions use declarative form ("the lock also runs", "A fix pattern cites").
Fix: use command form.

Disposition: **accepted.** `feature-plan` rule 2 and `orchestrator` O6 now use command form.

Coverage (reviewer): all of excerpt A (261 lines) and B (107 lines), L581–L600, the fold table, `AGENTS.md`, `CLAUDE.md`, Fold and Retire, the owner files, FD05, review-loop Slicing, `prompt-review.md` rule 8, CI config, the security script, and the writing standard.

Limitations (reviewer): no `git` (forbidden); the deleted lesson files were read from the excerpt only.

Candidate lessons: none. Each finding is a fold precision slip that this review loop caught; the fold step 4 text ("keep every condition") already holds the rule.
