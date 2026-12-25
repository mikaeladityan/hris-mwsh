# Review: session persistence review fixes — CODE round 1

- Reviewed commit: `5ccd6836` (base `origin/staging`)
- Reviewer: Codex CLI 0.179.0, model `gpt-6.2-astra`, effort `high`, `codex exec -s read-only`
- Builder: claude-sonnet-5-5 (worker)
- Stage: CODE, seven slices (`s00` to `s06`)
- Verdict: **REVISE** (4 high, 14 medium, 2 low; all fixed)

The reviewer replied in Indonesian. The replies are summarized in English. Raw output: `/tmp/codecr/sp-r1/s00.out` to `s06.out`.

## Reply (summary)

Verdict: REVISE. The T1 to T8 fixes had concurrency gaps in the Redis session store and weak tests.
After a password change, a late 401 of an old request could still delete the new cookie.
Rotation, logout, and replace were not atomic: an old cookie could come back after a logout.
Several tests passed even when the fixed behavior was removed.

| ID | Severity | Rule | Finding | Disposition |
|---|---|---|---|---|
| sp-r1-r1-s0-F1 | medium | SP-BR3 | An old API rotates without a write to `last_seen_at`, so a refresh on day 8 after a rotation on day 6 ended as `IDLE` | Fixed in `a0f91a49`: the idle end counts from the later of `last_seen_at` and the live row `created_at` |
| sp-r1-r1-s0-F2 | medium | T3 | The batch test passes with one `DELETE` without `LIMIT` | Fixed in `a0f91a49`: one batch call must leave 1,500 rows |
| sp-r1-r1-s0-F3 | medium | T2 | The test calls `graceApplies` only; a `decideRefresh` that ignores the read error passes | Fixed in `a0f91a49`: `decideRefresh` runs on a scripted transaction and must return the error with zero writes |
| sp-r1-r1-s1-F1 | medium | SP-BR10 | The recheck test finishes the password change before the request starts | Fixed in `a0f91a49`: the request waits on the account lock while the caller is live |
| sp-r1-r1-s1-F2 | low | – | The test counts `current` rows only | Fixed in `a0f91a49`: the row id must be the caller session |
| sp-r1-r1-s2-F1 | high | s19-F3 | A parallel 401 `PASSWORD_CHANGED` clears the new cookie | Fixed in `7ebf2cb6` (decision D-R1): no cookie clear for gone, replaced, or password-changed IDs |
| sp-r1-r1-s2-F2 | medium | s19-F3 | `openActAs` throws when the session was replaced after the API success | Fixed in `7ebf2cb6`: a rotation failure is a `BffFailure` with the origin code |
| sp-r1-r1-s2-F3 | low | SP-BR15 | `Max-Age` counts the lock wait | Fixed in `7ebf2cb6`: the clock is read after the rotation |
| sp-r1-r1-s3-F1 | high | T5 / s21-F3 | `destroy(A)` between the read and the write lets a rotation bring A back | Fixed in `c7efd2c1`: rotation, replace, and destroy are Lua scripts (D-R2) |
| sp-r1-r1-s3-F2 | high | T6 / s19-F3 | `replace(A)` leaves the owner behind an alias without a marker | Fixed in `c7efd2c1`: `replace` walks the chain and marks every ID |
| sp-r1-r1-s3-F3 | high | SP-BR24 | Two pointer writes can leave two token owners | Fixed in `c7efd2c1`: one script rewrites the whole chain |
| sp-r1-r1-s3-F4 | medium | T5 / s21-F3 | A refresh after a logout still returns tokens | Fixed in `c7efd2c1`: a failed conditional write answers "ended" |
| sp-r1-r1-s3-F5 | medium | SP-BR24 / T6 | `endedReason` checks two hops only | Fixed in `c7efd2c1`: it walks the chain |
| sp-r1-r1-s3-F6 | medium | T5 / s21-F2 | A rotation through an alias resets its TTL to 15 s | Fixed in `c7efd2c1`: an alias keeps its remaining TTL |
| sp-r1-r1-s4-F1 | medium | T6 / s19-F3 | After 15 s the marker is gone and the guard clears the new cookie | Fixed in `7ebf2cb6` (D-R1): `SESSION_ENDED` keeps the cookie |
| sp-r1-r1-s5-F1 | medium | SP-BR24 | The lock test writes the owner value by hand | Fixed in `c7efd2c1`: call B takes the expired lock through the store |
| sp-r1-r1-s5-F2 | medium | SP-BR24 | The fake `eval` matches text only; asked for a real-Redis test | Fixed in `c7efd2c1` by user decision (option 3): the fake runs a JS mirror per script id. The real-Redis gap is plan row F8 |
| sp-r1-r1-s5-F3 | medium | SP-BR24 | The rotate test supplies its own `...current` | Fixed in `7ebf2cb6`: the test runs through a request context with the old token |
| sp-r1-r1-s6-F1 | medium | H4 / T6 | The plan keeps the cookie only for `SESSION_REPLACED` (15 s) | Fixed in `7ebf2cb6` and `e9dd0c0f`: decision D-R1 in the plan |
| sp-r1-r1-s6-F2 | medium | M9 / T2 | The ledger names only the helper test for T2 | Fixed in `e9dd0c0f`: the ledger names the `decideRefresh` test |

Coverage (reviewer): retention and batch delete, idle limit at refresh, grace read error, caller recheck under the account lock, step-up and list, refresh lock ownership, rotation, logout, replace, cookie `Max-Age`, ended reasons, plan ledger.

Limitations (reviewer): static review in seven slices of commit `5ccd6836`; each slice saw only its excerpt and the plan mini.

Candidate lessons: a Redis state change that follows pointers is one script, never several calls; a late 401 must not clear a cookie that may already be new.
