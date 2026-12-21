# Review round 2 — be-golang-bff docs track (T24–T26) and QA-F1

- Reviewer: `codex:gpt-6-luna`, effort medium, `cli` read-only, review worktree detached at `84da160`
- Delta: `983cafc..84da160` (base: the commit before the round 1 fixes)
- Raw outputs: `/tmp/hris-gobff/docs-review/r2/{code,docs,lessons}.out`

| Part | Stage | Input | Verdict |
|---|---|---|---|
| QA-F1 fix (`973c96e`) | CODE | `apps/` diff, 131 lines | APPROVED, no finding |
| Docs fixes and 29 restored lesson rules | DESIGN | docs diff, 509 lines | REVISE (2 medium) |
| 22 retired lesson entries | DESIGN | `docs/lessons/L*` diff, 704 lines | REVISE (1 medium) |

## Findings and dispositions

| Finding | Severity | Path | Disposition | Evidence or fix |
|---|---|---|---|---|
| docs-F1 | medium | `.agents/skills/export-csv/SKILL.md:97` | rejected | The report routes are `POST` with a body of up to 50,000 `selected_ids` (`table-report-core.md:20-24`); S06 bounds every request body (`backend-dev-flow/references/rules.md:158`). The 16 MiB `BodyLimit` applies |
| docs-F2 | medium → low | `.agents/skills/export-csv/references/table-report-core.md:25` | accepted as low, wording fixed | The rule matched L189 but read as a contradiction with `total`. New text: a summary row goes in its own response field, never in `rows` |
| lessons-F1 | medium | `docs/lessons/L489-test-database-localhost-5432.md:3` | rejected | The Retired reason is true: `dbtest` refuses only a template without `_test` (`apps/api/internal/platform/db/dbtest/dbtest.go:102-103`) and has no host or port guard. The reviewer's own evidence says the same |

Loop closed: APPROVED. No high or medium finding stays open. The wording fix lands with this record; the final CODE branch review covers it.
