# Security review: session persistence (be)

Branch: `feature/session-persistence-be`. Plan: `docs/plans/2026-12-23-session-persistence.md` (tasks T7, T8, T9). Reviewed range: `5f95fde2..HEAD` (contract SHA to the T8 commit `a2b071e0`).
Reviewer: claude:sonnet-5-5 (the worker that built the change; self-review). The CODE gate is a separate review by another model family.

Scope: apps/api/internal/modules/auth, apps/api/internal/modules/me, apps/api/internal/modules/user, apps/api/internal/modules/rbac, apps/api/internal/modules/settings, apps/api/internal/platform/devicesession, apps/api/internal/platform/authsettings, apps/api/internal/platform/auth, apps/api/internal/platform/accountadmin, apps/api/internal/platform/httpx/middleware
Skill: backend-security-review

Routes reviewed: `POST /api/auth/login`, `POST /api/auth/refresh`, `POST /api/auth/logout`, `GET /api/auth/me`; `PATCH /api/app/me/password` (new answer); `GET /api/app/me/sessions`, `DELETE /api/app/me/sessions`, `DELETE /api/app/me/sessions/{id}`, `POST /api/app/me/reauth`; `POST /api/app/me/act-as/session` (new step-up guard). The revoke sites of `user` (role, status, reset), `rbac` (assign), `employee` (deactivate), `placement`, and `organization` (Jabatan) were read too. Workers reviewed: the cleanup job (`auth.Cleanup`).

## Findings

One should-fix finding was fixed (F1, task T8b). One should-fix finding is accepted (F2). One nit (F3).

1. **should-fix, fixed in `4b284bcc`, F1 (L007, SP-BR3, SP-AC5)**: at first review, no code or test enforced the cross-key rule of the two Settings keys. `docs/modules/auth/data.md` → Settings keys says: idle is at most the *current* absolute value, and a save or an approval that breaks it answers 422 (SP-AC5: idle 120 refused; absolute 91 refused; absolute 30 with idle 45 refused). The catalog gives each key only its own range (idle 1–90, absolute 7–90). `modules/settings` holds no check of one key against the other. No task of T7 to T10 owns it (the plan lists `settings` as a touched module but gives it no task). Impact: **no security impact**, because the reader clamps (`authsettings.ReadLimits`: absolute to 7–90, idle to 1 up to the absolute value), so no value can lengthen a session beyond 90 days or make idle longer than absolute. The gap is a business rule with no test (SP-AC5), and the admin sees a saved value that the clamp then changes. Disposition: accepted and fixed in task T8b (ARC decision: SP-AC5 is not waived), commit `4b284bcc`. `modules/settings/service_session_limits.go` reads the other key on the day the new version starts (`GlobalValueAt`, the code default when no version covers the day) and answers 422 with the issue `session_idle_exceeds_absolute` or `session_absolute_below_idle` at path `value`. It runs in `prepareParameter` (the save, under the scope lock) and in `applyChange` (the approval, which rolls back and leaves the change pending), for create and correct. Equal values pass; a cancel and any other key are not checked. Tests (`session_limits_test.go`, written first, red output kept in `/tmp/next/sess-be/t8b-red.txt`): refused idle above absolute, refused absolute below idle, the equal case and the default-based pairs accepted, the day-of-start read (before and after a shortening), the correct path, the approval refused after another change lowered the absolute limit (change stays pending, no version written), a compatible approval writes the version, and another key is unaffected.
2. **should-fix, accepted, F2 (S02, A09)**: the reuse notification (`afterEnd`) and the activity entry of an end by refresh are written after the commit, best effort. A failure is logged at `error` level and the 401 stays. The owner then misses one notification, but the session is ended already and the end is recorded in `auth_sessions.end_reason`. Reason: the design says the end must not depend on them (a failed insert inside the transaction would roll back the revoke). Accepted.
3. **nit, F3 (docs)**: `docs/modules/auth/api.md` says the list shortens "the last block of an IPv4 address" and gives `103.10.x.x` as the example, which hides two blocks. The code follows the example (two blocks; IPv6 keeps two groups: `2001:db8:x:x`). ARC aligns the sentence with the example. No code change.

## Checklist coverage

### 0. Business rules
- SP-BR1, BR2, BR4, BR5, BR6, BR7, BR8, BR9, BR10, BR11, BR12, BR13, BR14, BR19 (code), BR20, BR21, BR22: each has a named test (`devicesession_test.go`, `cleanup_session_test.go`, `sessions_test.go`, `password_test.go`, `guard_test.go`, accountadmin and user tests). BR19 limits are code constants; the 429 case is a QA black-box case because the limiter is off in test (L190).
- SP-BR3 / SP-AC5: tests in `modules/settings/session_limits_test.go` (F1, T8b). SP-BR15 to SP-BR17, SP-BR23, SP-BR24 belong to the BFF (T11). SP-BR18 is ops (T15).

### 1. Authorization (S01, S05)
- The four session routes have no `RequirePerm`: the S01 exception of `me/` (own account only). Each query takes `account_id` of the token (`ListLiveSessions`, `GetOtherLiveSession`, `EndSessionRow`, `EndOtherLiveSessions`, `RevokeFamiliesOfAccount`, `SetSessionReauth`), so an id of another account matches no row. Tests: 401 on all four (`TestSessionRoutesNeedAToken`); IDOR, unknown id, ended session, and current session all answer the same 404 (`TestSPAC14_*`); own-row scope of list and end-all (`TestSPAC13_*`, `TestEndOtherSessionsKeepsTheCurrentOne`).
- Order of the chain: Authenticate, RequireActive, `ForbidActAs`, the limiter, `RequireRecentAuth`, the validator. An act-as token is refused first with 403 `ACT_AS_BLOCKED` (`TestGuards` in `internal/parity`, green).
- `RequireRecentAuth` fails closed: no family, no session row, ended session, session of another account, never entered, and 1 ms past the window all answer 403 `REAUTH_REQUIRED` (`TestRequireRecentAuth`, `TestSPAC15_*`). The step-up of another device does not count (`TestTheStepUpOfAnotherDeviceDoesNotCount`). The browser sends no proof; the API reads `auth_sessions.reauth_at` of the token's family.
- Starting act-as now needs the step-up (SP-BR13, Q4): `TestSPBR13_ActAsStartNeedsAStepUp`.
- The actor comes from `auth.UserFrom(ctx)` (S10). Role changes keep the session and stamp the account (`accountadmin.StampSessions`): the stamp ends the access tokens, the BFF refreshes once (SP-BR12).

### 2. SQL (D04, D05, D09)
- All SQL is in `queries.sql` (`devicesession`, `auth`, `me`, `accountadmin`, `db`); `sqlc diff` is clean. No string-built SQL.
- No query in a loop. The list has `LIMIT 100`. End-all is one `UPDATE ... RETURNING` and one revoke.

### 3. Input (H02, H03, S06)
- `attemptId` is checked by the validator (32 lower-case hexadecimal characters: `TestRefreshRefusesABadAttemptID`). `RequestMeReauth.password` has `minLength 1`, `maxLength 128` and a body limit of 4 KiB. The `{id}` path is a GUID (422 otherwise).
- The user agent is cut at 500 characters. The forwarded `X-Client-User-Agent` is read only on a request that passed `BFFCredential` (it is first in the chain). The label is a fixed phrase chosen from a list, never user text (`TestLabelNeverEchoesTheUserAgent`).

### 4. Data exposure (H04, E04, S03)
- The list shows the shortened IP only, the label, and times. No token, hash, or user agent is in any answer. `rotation_attempt_hash` and `reauth_at` never leave the API (the list shows only the end of the window of the current session).
- The activity texts are fixed phrases plus the device label; no password, token, or user agent (S26, L139). The reauth body is never logged (the credential paths omit bodies).
- The refresh 401 body carries a stable `code` and a fixed message.

### 5. Configuration (S04, S07, S08)
- No new variable, secret, or dependency (`go.mod` and `go.sum` unchanged), so `vulncheck` and `check:audit` do not apply.
- New limits are code invariants: grace 60 s, step-up 5 min, reauth 5 per 300 s per session, end 10 per 60 s per account. They are off only under `Env test` and fail closed on a Redis error.

### 6. Jobs and integrations (J04, J06, C04)
- The cleanup job takes no payload. It marks expired sessions (one statement) before it deletes expired refresh rows and ended session rows, both with a cutoff computed once. No outbound call.

### 7. Organization scope (S09)
- No organization or tenant boundary added.

### 8. Fraud and integrity (S10 to S19, D12 to D14)
- Tampering: the client sends no actor, no family, no end reason, no time. The `attemptId` is the only client value in the refresh decision, and only as a hash compare.
- Replay and races: every rotation, end, step-up, and password change runs under the account session lock (D14). Race tests: two parallel refreshes with the same `attemptId` give one rotation and one replacement; with different ones, one rotation and a revoked session (`TestSPAB12_*`). Ending the same session twice gives 200 then 404.
- The grace rule is not "accept the previous token": it needs the attempt hash on the replacement row, a live and unrotated replacement, and at most 60 s on one clock (`TestSPAC6_*`, `TestSPAC7_*`, `TestSPAC7a_*`, `TestSPAC26_*`, `TestSPAC8_*`, `TestSPAC24_*`). The compare is constant time.
- Reuse ends the whole session with a reason; every token of an ended session answers its reason and nothing is forgiven (`TestGraceRow5_*`).
- Password change: the old path left the caller with no session; now one transaction ends every session (reason `PASSWORD_CHANGED`), revokes every refresh row, stamps, and opens one new session with `iat` after the stamp (`TestChangePasswordKeepsCurrentDevice`).
- Constraints back the service: `auth_sessions` checks (end reason list, `ended_at` and `end_reason` pair, lengths), unique `family_id`, FK with cascade.
- Locks follow the documented order (account session lock first).

### 9. Identity, outbound calls, cost, surface (S20 to S26)
- `/api/app/*` takes only an access token; refresh takes only a refresh token (`ReadRefresh` checks the `type` claim; `TestRefreshRefusesAnAccessToken`). `ReadRefresh` skips only the `exp` check so the answer can name the reason; the row decides idle and absolute.
- Passwords go through `platform/auth` (argon2id). The step-up and the password change verify against the stored hash.
- Revocation time and `iat` come from the Postgres clock under the lock; the decision times (idle, absolute, grace) use one service clock so the compared times are consistent (documented deviation of the plan text "Postgres clock", see the T7 report).
- Public routes are unchanged (`/health` and the auth routes).

## Abuse-case walk

| Endpoint | 1 tamper | 2 repeat | 3 low-priv | 4 other scope | 5 amount | 6 posted | 7 file/CSV |
|---|---|---|---|---|---|---|---|
| `POST /auth/refresh` | ok: no client value except the attempt hash compare | ok: one rotation (race test) | n/a (credential route) | ok: row of the token only | n/a | n/a | n/a |
| `DELETE /me/sessions/{id}` | ok: id only | ok: second call 404 | ok: step-up and ForbidActAs | ok: 404 for another account | n/a | n/a | n/a |
| `DELETE /me/sessions` | ok | ok: second call 200 with 0 | ok | ok: account-scoped | n/a | n/a | n/a |
| `POST /me/reauth` | ok: password only | ok: limiter (QA 429) | ok: ForbidActAs | ok: family and account of the token | n/a | n/a | n/a |
| `PATCH /me/password` | ok | ok: second call needs the new password | ok | ok | n/a | n/a | n/a |
| `POST /me/act-as/session` | ok | ok | ok: capability then step-up | ok | n/a | n/a | n/a |

## Coverage (owasp.md)
- Idempotency: n/a, no balance, money, or document is posted. End and reauth routes are idempotent by state (404 or a fresh window).
- Race conditions: checked, see 8 (account lock, parallel refresh tests, constraint backing).
- N+1: not found, all new reads are single statements with a `LIMIT`; reviewed by hand (no statement counter, T09).
- A01 Access control / API1 / API5 / API7: checked, see 1; no user URL.
- A02 Misconfiguration / API8: not found; no new route group, no debug route.
- A03 Supply chain: n/a, no dependency change.
- A04 Cryptography: not found; PASETO and argon2id unchanged; the attempt hash is SHA-256 of a 128-bit value; the compare is constant time.
- A05 Injection: not found; sqlc only; fixed activity phrases; the label is chosen from a list.
- A06 Insecure design / API6: checked by the abuse-case walk; limits on the step-up and the end routes.
- A07 Authentication / API2: checked; rotation with reuse detection, idle and absolute limits on the server, password change ends other sessions, step-up for sensitive actions.
- A08 Data integrity: checked; every end writes the revoke and the session row in one transaction; activity entries for end, reuse, step-up success and failure.
- A09 Logging and alerting: checked; reuse writes an activity entry and a notification (best effort, F2). Alerting on auth failures has no rule here.
- A10 Exceptional conditions: not found; `AppError` only; a Redis error in the limiter fails closed.
- API3 Object properties: checked, see 4.
- API4 Resource consumption: checked, see 2 and 3; list `LIMIT 100`; limiters; 4 KiB body limit.
- API9 Inventory: four routes added to the spec and to `docs/modules/auth/api.md`; F3 is a wording nit.
- API10 Third-party APIs: n/a.

## Checked, no issue
- Authorization, scope, and IDOR: all four session routes and the act-as start.
- Session lifecycle: idle, absolute, grace, reuse, ended-session answers, password change, role change.
- SQL and N+1: new queries.

## Not run
- The BFF side (T11, T12) and the 429 limiter case (QA black box, L190).
- `vulncheck` and `check:audit`: no dependency changed.
- Dev database `migrate`: not needed for the Go tests (the test template was migrated).

Findings: F1 fixed (should-fix), F2 accepted, F3 nit.

Remediation: F1 fixed in T8b (`4b284bcc`): cross-key validation of the two session keys at the save and at the approval, with the SP-AC5 tests. F2 and F3: none needed.

Re-review: scan on the committed range after the fix (`bun run check:security -- --base c5337ded --head HEAD`, 2026-12-23): `security-quality: FAIL (0 finding(s), 1 evidence error(s))`. The code scan (BSEC001 to BSEC004) has no finding. The one evidence error is `Evidence is missing frontend-security-review`. It is expected on the `be` track: the range holds the contract commit `5f95fde2`, which changed generated `apps/web` types, so the scan asks for the `frontend-security-review` record of the `fe` track. That record is not written here and is not faked. It clears at integration, when the `fe` evidence file merges. The earlier error `Status: PASS` is closed by this file. Test evidence of this review (local, exit 0 each): `go test -race -count=1` for `modules/auth`, `modules/me`, `modules/user`, `modules/rbac`, `modules/organization`, `modules/employee`, `platform/devicesession`, `platform/authsettings`, `platform/auth`, `platform/accountadmin`, `platform/placement`, `platform/db`, `platform/httpx/middleware`; `go test` of `internal/parity` and `internal/app`; `gofmt`, `golangci-lint`, `sqlc diff`, `check:arch`.

Status: PASS
