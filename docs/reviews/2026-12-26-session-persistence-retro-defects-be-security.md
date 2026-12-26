# Security review: session persistence retro defects (be)

Branch: `bugfix/session-persistence-retro-defects-be`. Plan: `docs/plans/2026-12-26-session-persistence-retro-defects.md` (T12, the security checkpoint of the be track). Reviewed range: `b90a4023..77c9a11e` for `apps/api` (T7 to T11: `14b9f99f`, `dabbae31`, `05f1d7f5`, `114f0722`, `77c9a11e`).
Reviewer: claude:claude-sonnet-5-5 (the worker that built the track; self-review). The CODE gate is a separate review by another model family.

Scope: apps/api
Skill: backend-security-review
Findings: no must-fix finding; 1 should-fix wording finding (F1, no security impact); 3 observations (O1 to O3)
Remediation: F1 is a contract text fix, outside the be write set. The orchestrator decides. No code fix is needed.
Re-review: first review of this track. This launch fixes nothing.
Section result: review done, the scan result follows below.
Status: PASS

## What changed

- `devicesession` and `rbac`: both `StampAccountRevocation` queries write `GREATEST(stamp + 1 ms, clock_timestamp())` (SR-BR1). New queries `DecisionClock`, `AccountTokenIssuedAtFrom`, `InsertRotatedRefreshToken` (SR-BR2).
- `auth`: refresh reads one decision time under the account lock (SR-BR2). A refresh end, its activity entry, its notification, and its push job commit in one transaction (SR-BR3). A gone token row answers `SESSION_ENDED`; a row of another account or family answers `UNAUTHORIZED` and changes nothing (SR-BR4).
- `me`, `settings`, `httpx`: a wrong password answers 401 `PASSWORD_INCORRECT` on reauth, password change, and the approval answer (SR-BR5).
- No new route, no new permission key, no migration, no contract file change, no new dependency, no new input field.

## Explicit checks of the launch

### (a) A refresh end with a missing account writes no activity entry

Result: not a gap against SR-BR3. [Certain]

- `refresh_tokens.account_id` has `ON DELETE CASCADE` (`00001_hris_init.sql:222`). A token row exists only while its account exists.
- `Refresh` locks the account (`LockAccountSessions`) before `decideRefresh` reads the row again. The account delete holds the same lock (D14), so the delete and the refresh run one after the other.
- When the delete commits first, the second read finds no row and answers through `rowGone`: a missing account gives 401 `UNAUTHORIZED`, with no session left to end (SR-BR4 says the same).
- The `pgx.ErrNoRows` branch of `recordEnd` (`service.go`, `GetAccountEmail`) stays as a defensive branch. It writes nothing and the end still commits. An entry needs an actor email, and none exists for a deleted account.
- Residual: no test reaches that branch. The branch cannot run while the lock order holds.

### (b) The refresh 401 message changed from "Refresh token not recognized" to "Session ended"

Result: F1, should-fix, wording only. [Certain]

- Only the case "readable token, row or session gone" changed. It now uses `endedError("")`: code `SESSION_ENDED`, message `Session ended`. This is the existing text of that code (`me/sessions.go` uses the same text).
- The other unrecognized cases keep `Refresh token not recognized` with `UNAUTHORIZED` (`notRecognized`): row of another account or family, no token, a token that does not decrypt, a missing or inactive account.
- `components/responses.yaml` ends with "The messages keep their text". That sentence is true for every case except the gone row, whose message changes together with its code. A reader can take it as "this case keeps its old message".
- Proposed fix (contract, outside the be write set): change the sentence to "The messages of the existing codes keep their text; the gone-row case answers the message of `SESSION_ENDED`." The tests already assert the new text (`sr_token_row_test.go`).
- Security impact: none. The message carries no account data. A client that matches the code is the only consumer; the BFF reads `code`.
- Oracle check: the gone-row answer needs a token that decrypts (PASETO local). A forged token still answers `UNAUTHORIZED`. No account-existence oracle is added: an existing account with a gone row and a missing account differ (`SESSION_ENDED` vs `UNAUTHORIZED`), but only the holder of a valid token reaches that branch.

### (c) No secret in any new log or activity text

Result: clean. [Certain]

- New activity texts are fixed strings from `endActivity` (reason names only).
- New errors wrap `err` with a fixed prefix; no value of a token, password, cookie, or hash enters a message. The `slog` calls of the range are unchanged (`DEBUG` "refresh token decryption failed" has no attribute).
- The reuse notification body carries `st.label` (the device label, built from the user agent of the session, not a secret). This path existed before the change; only its transaction changed. See O2.
- `PASSWORD_INCORRECT` messages are the old texts. The wrong-password activity text ("Step-up password check failed") is unchanged and holds no password.
- The new tests print no token: they compare codes and messages only.

### (d) The test-only hooks cannot be set in production

Result: clean. [Certain]

- `afterFirstRead` is an unexported field of `service`. The only writer in the module is `RegisterWithRefreshHook`, defined in `export_test.go`. A `_test.go` file is not compiled into the binary.
- `registerAll` is unexported. Its production callers are `register` and `registerWith`, and both pass `nil` for `decide`. `svc.decide` stays `devicesession.DecisionTime` (set in `newService`).
- `DecisionTime` reads `clock_timestamp()` in the transaction: no client input reaches the decision time.
- `grep` over `apps/api` finds `afterFirstRead` and the two `RegisterWith*` helpers only in the service, `routes.go`, and `_test.go` files. No environment variable or config value sets either seam.

## Checklist result

1. Authorization (S01, S05): no route chain changed. `routes.go` adds only the unexported constructor. `/api/auth/refresh` stays public by design (S24) behind the BFF credential and its rate limit. The three password-entry routes keep their chains; only the error code changed. A stale token still answers `UNAUTHORIZED` before the handler runs (SR-BR5).
2. SQL (D04, D05, D09): all SQL is in `queries.sql` with `sqlc.arg`. The three new queries are single-row and bounded; no loop query was added.
3. Integrity and races (D03, D14, J02): every stamp writer keeps the account lock. `+ 1 ms` makes the stamp strictly increase, so a token that was issued after the previous stamp does not survive the next one (SR-BR1). The refresh decision time is read once under the lock (SR-BR2). The end, activity, notification, and push job use `InsertAndPush` on the same `tx` (J02). An error rolls back all of them: the T1 request gets 500 and the family stays live after the rollback. A later presentation of T1 ends the family once the writes succeed. The family stays live until then; no end is lost.
4. Revocation (S25, L276): the stamp comes from the Postgres clock in the revoking transaction. `AccountTokenIssuedAtFrom` reads no clock. A null stamp is ignored by `GREATEST`.
5. Data exposure (S03, E04): errors carry no database text. 500 answers come from `fmt.Errorf` wrapped errors through the standard handler.
6. Input (H02, H03): no new input.
7. Credentials (S20, S25): the refresh route accepts only a refresh token. The password check still uses `platformauth.VerifyPassword` (argon2id).

## Findings

- F1 (should-fix, wording): see check (b). Rule: ADR 0032 (contract text must match behavior). Fix: contract sentence above.

## Observations

- O1: a 500 from `recordEnd` (for example a failing push insert) replaces the 401 of an end. The end is not lost: the next refresh with the same token repeats the end. A client sees one extra 500 before the 401. This is the SR-BR3 design.
- O2: the reuse notification text holds the device label, which derives from the user agent that the client sends. The label is a bounded display name and the notification goes only to the owner of the account. Pre-existing; not changed by this range.
- O3: `GetAccountEmail` inside `recordEnd` reads one extra row per ended session. It runs only on an end, not on every refresh (no N+1).

## Coverage (owasp.md)

- Idempotency: n/a for new effects. The refresh keeps its attempt-hash replay (SP-BR6). The decision-time change keeps the one-effect rule under the lock.
- Race conditions: checked. Account lock before every read-decide-write (D14). The stamp, the decision time, and the end share one transaction. Tests: `sr_decision_test.go`, `sr_end_tx_test.go`, `stamp_test.go` (T07 style).
- N+1: not found. No query inside a loop.
- A01 Broken access control / API1, API3, API5: not found. No route or scope change.
- A02 Misconfiguration / API8: not found. No config change.
- A03 Supply chain: n/a, no dependency change.
- A04 Cryptographic failures: not found. PASETO and argon2id are unchanged.
- A05 Injection: not found. All SQL is sqlc with bound arguments.
- A06 Insecure design: not found. The change closes the stamp tie and the lost-end gaps.
- A07 Authentication failures / API2: not found. Wrong passwords give 401 on the same checks; no new bypass. Rate limits stay.
- A08 Integrity failures: not found. The end and its records commit together.
- A09 Logging failures: not found. Fixed activity texts; no secret in a log. See check (c).
- A10 Exceptional conditions: not found. Errors roll back and answer 500 or the stored 401; fail closed.
- API4 Resource consumption: not found. No new unbounded read.
- API6 Sensitive business flows: not found. Reauth and approval keep their checks.
- API7 SSRF: n/a, no outbound request.
- API9 Inventory: n/a, no new route.
- API10 Unsafe consumption: n/a, no third-party response.

## Abuse-case walk

| Endpoint | 1 tamper | 2 repeat | 3 low-priv | 4 other scope | 5 amount | 6 posted | 7 file/CSV |
|---|---|---|---|---|---|---|---|
| POST /api/auth/refresh | ok (clock and iat are server side) | ok (account lock, attempt hash, one end) | n/a (public, refresh token only) | ok (row of another account or family: 401, no change) | n/a | n/a | n/a |
| POST /api/app/me/reauth | ok | ok (wrong password changes no row) | n/a (self-service, S01 exception) | ok (token account and family only) | n/a | n/a | n/a |
| PATCH /api/app/me/password | ok | ok (account lock) | n/a (self-service) | ok | n/a | n/a | n/a |
| settings approval answer | ok | ok (existing state check) | ok (existing `RequirePerm`) | ok (existing scope) | n/a | ok | n/a |

## Scan

Command (after `git fetch origin main staging`, evidence committed as `0fedfd0a`):
`bun run check:security -- --base "$(git merge-base "$(bun scripts/base-branch.ts)" HEAD)" --head HEAD`

```
$ bun scripts/check-security-quality.ts --base "f88b809edecf1a163fded399aefb444ff748961c" --head HEAD
security-quality: PASS (47 changed files, 1 security scope(s))
```

Exit code: 0.

## Re-review

Re-review: F1 fixed in the code by commit `e88408a2` (`fix(auth): keep the refresh 401 message text (T12 F1)`).

Section result: F1 closed. The orchestrator decided to fix it in the code, not in the contract.

- `rowGone` in `apps/api/internal/modules/auth/service.go` answers the code `SESSION_ENDED` with the message "Refresh token not recognized" again. This covers "row gone before the lock" and "row gone between the two reads". The `endedError` messages are unchanged.
- RED: the assertion of four tests changed to the old message text. All four failed against the old code: `TestSRAC8_RowGoneBeforeTheLockAnswersSessionEnded`, `TestSRAC8_RowGoneBetweenTheTwoReadsAnswersSessionEnded`, `TestRefreshWithAnUnknownRowAnswersSessionEnded`, `TestATokenWhoseRowTheJobDeletedGets401AndNoNewToken`.
- GREEN: the same four tests pass after the code change, with `TestSRAC8_SessionRowGoneWithALiveTokenRowAnswersSessionEnded` still green.
- Track checks after the fix, all exit code 0: `bun run --cwd apps/api gate` (0 issues), `go test -race -count=1` of auth, me, settings, rbac, devicesession, and httpx/..., and `bun run check:parity` (0 error, 0 warn).
- Security impact: none. The code is the same as before; only the message text returns to its older value.

## Re-review (CODE r1 fix 2b)

Re-review: CODE r1 item Q. The fix 2b commits are `c0998977`, `a213c135`, `bda2cc74`, and `b96c8715`. They change test files only; no production code changed.

Section result: the wording of check 3 is corrected. When a write fails, the transaction rolls back. T1 receives 500, and the family remains live. A later presentation of T1 ends the family once the writes succeed. The earlier text said that no session lives longer because of it; that was too strong. Security impact: none, because the code did not change. The final status stays `Status: PASS` above.

## Re-review (post-T12 production commits)

Re-review: range `77c9a11e..HEAD` for `apps/api` and `packages/contract/openapi`. The production commits are `cfd91c61`, `729e710f`, `388ba781` (CODE r1 fix 1), `dbc5f014` (contract text), and `7cb79aba` (CODE branch r2 fix 5). The other commits of the range change test files only.

Section result: no must-fix and no should-fix finding. Status stays `Status: PASS` above.

- `cfd91c61`, `me/sessions.go` `reauth`: a wrong password on a session that ended during the call answers 401 `SESSION_ENDED`. The code reads the session row only after the password check, and the right password also ends in `SESSION_ENDED` through `SetSessionReauth` with 0 rows. The caller cannot use the code as a password oracle (S15, S20). The ended-session answer needs an access token that passed Authenticate.
- `cfd91c61`, `me/profile.go` `changePassword`, `me/sessions.go`, and `settings/service_change_decide.go` `checkPassword`: a hash that fails to parse returns a wrapped error, which becomes a 500 with the generic message. The test of CODE r2 I asserts "Internal Server Error". The hash value never reaches a response (S03, S25). Before this change the same fault counted as a wrong password.
- `729e710f`, `388ba781`, `7cb79aba`, `auth/service.go` `rowGone` and `decideRefresh`: the new reads are `devicesession.Account` through the pool or the transaction. They write nothing, and the transaction rolls back on the 401. An inactive or missing account answers `UNAUTHORIZED` with no session code (SR-BR4). A caller learns `SESSION_ENDED` only with a token that decrypts, so this is no account enumeration (S15). Lock order is unchanged (D14).
- `729e710f`, `devicesession.go` `TimeFromEpochMS`, and `auth/service.go` `refreshState.at`: the end notification time comes from the Postgres decision time, not the host clock (S25, ADR 0010, L276). The rounding helper has its own test.
- `dbc5f014`: contract text only. The 401 description now matches the code. No schema, status, or permission change. `api.gen.go` differs only in the embedded spec text and the generator output.
- Coverage: IDOR, SQL, and input checks have no new surface. The changed routes keep their chains (`/api/app/me/reauth`, `/api/app/me/password`, the settings approval, `/api/auth/refresh`) and no route was added. Idempotency and races: no new write path; the account lock of the refresh stays.

## Re-review scan (post-T12 commits)

Command (after `git fetch origin main staging`, exit code 0):
`bun run check:security -- --base "$(git merge-base "$(bun scripts/base-branch.ts)" HEAD)" --head HEAD`

```
$ bun scripts/check-security-quality.ts --base "f88b809edecf1a163fded399aefb444ff748961c" --head HEAD
security-quality: PASS (63 changed files, 1 security scope(s))
```

Exit code: 0.
