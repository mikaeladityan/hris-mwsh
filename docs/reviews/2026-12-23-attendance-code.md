# CODE review — feature/attendance, all rounds

- Reviewer: codex:gpt-6-luna, effort medium, `codex exec -s read-only` in detached review worktrees. Author: claude:sonnet workers. Orchestrator: claude:opus.
- Method: each round pastes the diff inline in slices of at most 400 lines and runs the slices in parallel (lesson L597).
- Raw replies: `/tmp/next/rv-attc*-r1.out`, `/tmp/next/rv-attfe-*.out`, `/tmp/next/rv-attbe-*.out` (scratch; not kept after a restart).

## Contract

| Round | Head | Verdict | Findings and dispositions |
|---|---|---|---|
| 1 | `98da0689` | REVISE | 1 high, 7 medium: BSEC001 listed the `/me/` prefix, not the eight routes; S01 exception wording; exception `mode` default; account delete policy. Fixed in `db79801c` and `41d3dd28`. cq5-F2 (low) rejected: the spec states one 404 for a foreign or missing punch, and T14 tests it |
| 2 | `41d3dd28` | REVISE | The 23503 to 409 mapping is BE work. Moved to the be track (N11). The be track found that RESTRICT raises 23001; it maps both |
| 3 | `e09f0733` | REVISE | 1 medium: the 422 test did not fail when 422 was removed from an existing Guid operation. Fixed in `c1d21777` (reads the source spec, names the eight operations) |
| — | `d766bb37`, `0e2900e9` | — | `time_zone` on the history day, record row, and anomaly row (fe deviation 2, ARC decision). Schema-only additions |

## fe track

| Round | Head | Verdict | Findings and dispositions |
|---|---|---|---|
| 1 | `5cf37321` (33 slices) | REVISE | 3 high, 12 medium. Fixed: punch on the shared FS12 outcome layer, same key on retry for HR writes, BR22 gating, one capture at a time, form reset per record, strict date validation, month clamp, anomaly count from the Query cache, the query test mock layer, print parameters. Rejected with evidence: s0-F1 (the loader id is not an authority; the BFF and API derive the account) |
| 2 | `cc81439d` (11 slices) | REVISE | r2-01 to r2-05 and r2-09 rejected: they read an earlier commit; the final AC68 test asserts the same key and challenge, and the record column renders with the row `time_zone`. Fixed: read-only fields while uncertain, the zone label from the same instant, the year 0 to 99 bound, the s7 clamp test |
| 3 | `86396b4c` | REVISE | Fixed: `instantToLocal` refuses an invalid instant; the year-end clamp test; the resend key and payload assertion. Rejected: r2-06 (tzdb has Asia/Jakarta at +07:00 since 1964) |
| 4 | `27d575ee` | APPROVED | — |

## be track

| Round | Head | Verdict | Findings and dispositions |
|---|---|---|---|
| 1 | `dd9e6c23` (45 slices) | REVISE | 1 high, 12 medium. Fixed: End Break closed every open break of the employee (s32-F1, F3). Rejected with evidence: s11, s14, s2, s21, s26 F1 and F2, s32-F2, s34, s41, s43, s6 |
| 2 | `274924f1` | REVISE | The reviewer agreed with all ten rejections. 1 medium: End Break took the record lock before the employee lock. Fixed in `eb78eee2` |
| 3 | `eb78eee2` | APPROVED | — |

## QA fixes

| Round | Head | Verdict | Findings and dispositions |
|---|---|---|---|
| 1 | six commits `bb625152` to `e01e6001` | REVISE | Fixed in `edfdaf5a`: only a missing work mode maps to WFO, an unknown mode is an error; the tomorrow fallback returns a read error; every refusal carries the work date; a rebuild failure rolls back the punch. Rejected: "the rebuild skips its own lock" (a row lock of the same transaction never blocks it; the Q4 test shows the rebuild found the record) |
| 2 | `edfdaf5a` | REVISE | Rejected: NOTE_REQUIRED is not a refusal and writes no attempt row (AC68). No other finding |

## Result

Every high and medium finding is fixed or rejected with evidence. The last round on each part has no open high or medium finding.
