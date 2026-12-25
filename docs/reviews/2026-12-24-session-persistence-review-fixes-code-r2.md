# Review: session persistence review fixes — CODE round 2

- Reviewed commit: `e9dd0c0f` (delta `5ccd6836..e9dd0c0f`)
- Reviewer: Codex CLI 0.179.0, model `gpt-6.2-astra`, effort `high`, `codex exec -s read-only`
- Builder: claude-sonnet-5-5 (worker)
- Stage: CODE, six slices (`s00` to `s05`)
- Verdict: **REVISE** (1 high, 3 medium, 2 low; all fixed)

The reviewer replied in Indonesian. The replies are summarized in English. Raw output: `/tmp/codecr/sp-r2/s00.out` to `s05.out`.

## Reply (summary)

Verdict: REVISE. The round-1 fixes match their findings, but one race remains in the refresh write-back.
A late refresh can overwrite the pointer that a rotation made, so two IDs hold the token again.
Two edge cases remain: an alias TTL at the last millisecond, and a chain over the walk limit.
Slices `s01`, `s04`, and `s05` found no problem. Slice `s03` gave two low test findings.

| ID | Severity | Rule | Finding | Disposition |
|---|---|---|---|---|
| sp-r2-r2-s0-F1 | medium | – | The test polls `pg_locks` for any advisory wait in the cluster | Fixed in `2926f1c5`: it waits on `pg_blocking_pids` of the lock holder PID |
| sp-r2-r2-s2-F1 | high | SP-BR24 / T5 | A refresh that outlived its lock overwrites the pointer (`SET ... XX` checks existence only) | Fixed in `63524fe9`: `REFRESH_WRITE_SCRIPT` compares lock owner and raw value (decision D-R4) |
| sp-r2-r2-s2-F2 | medium | T5 / s3-F6 | `PTTL` 0 sends an alias to the `EX` branch | Fixed in `63524fe9`: aliases use `SET ... KEEPTTL` |
| sp-r2-r2-s2-F3 | medium | D-R2 / T6 | A chain over the walk limit is half deleted, or replaced before the check | Fixed in `63524fe9`: destroy and replace walk first and change nothing past the limit |
| sp-r2-r2-s3-F1 | low | D-R2 | The failure counter starts too early | Fixed in `63524fe9`: it arms after B exists |
| sp-r2-r2-s3-F2 | low | D-R2 | The test does not check that A is rewritten | Fixed in `63524fe9`: `movedTo` of A and B must equal C |

Coverage (reviewer): the five round-1 findings of the API slice; the cookie policy and rotation failure handling; the Redis store (rotation, conditional refresh, ended reasons, alias TTL); the rotation tests; the fake Redis; the ledger.

Limitations (reviewer): static review of the delta in six slices. Real-Redis execution of the Lua text follows decision D-R3 and follow-up F8.

Candidate lessons: a conditional write must compare the value and the lock owner, not only the existence of the key.
