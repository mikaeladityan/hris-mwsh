# Security review: attendance punch reads the client user agent (be)

Branch: `bugfix/attendance-punch-client-agent`. Plan: `docs/plans/2026-12-25-attendance-punch-client-agent.md` (T1). Issue: #131. Fix commit: `07d11cd1`.
Reviewer: claude:claude-sonnet-5-5 (the worker that built the fix; self-review). The CODE gate is a separate review by another model family.

Scope: apps/api/internal/modules/attendance
Skill: backend-security-review
Findings: none (no must-fix, no should-fix)
Remediation: none needed
Re-review: the evidence is the first review of the fix. The scan `bun run check:security -- --base <merge-base> --head HEAD` is run after this commit; its PASS output is below the Status line when it differs from the first run.
Status: PASS

Routes reviewed: 2 changed in behavior (`POST /api/app/attendance/me/clock-in`, `POST /api/app/attendance/me/clock-out`). Both keep the chain of `routes.go:57-58` (`self`, `rate`, `punchLimit`). The route table is unchanged.

## What changed

- `punch_handler.go`: the punch takes the user agent from `devicesession.DeviceFrom(r).UserAgent` (header `X-Client-User-Agent`, then `User-Agent`, trimmed, cut at 500 characters). It no longer reads `r.UserAgent()`.
- `punch_handler.go`, `constants.go`: `cutRunes` and `userAgentMaxChars` are removed (unused after the change).
- Tests: the helper sends the BFF header; `TestPunchStoresClientAgentAC51` is new.
- No migration, no query change, no contract change, no new permission key, no new dependency.

## Business rules without a test (L007)

None. AC51 and AC78 map to `TestNonMobileAgentAC51`, `TestNonMobileAgentRefusedAC51`, `TestPunchStoresClientAgentAC51`. The 500-character cut keeps `TestLongUserAgentIsCutNotRefused`.

## Checklist coverage

### 1. Authorization (S01, S05)
- The chain is unchanged: the S01 exception of the attendance self routes (no `RequirePerm`, the employee comes from the token). Their T02 tests are unchanged.
- The actor comes from the token (`requestUser`), not from the body or a header (S10).

### 2. SQL (D04, D05, D09)
- No query is added or changed. No string-built SQL. No loop over rows.

### 3. Input (H02, H03, S06)
- The agent is a header value. It is trimmed and cut at 500 characters by `DeviceFrom`, so the `user_agent` column (500) cannot overflow. A long header is cut, not refused (`TestLongUserAgentIsCutNotRefused`).
- The multipart form, the body limit, and the photo checks are unchanged.

### 4. Data exposure (H04, E04, S03)
- The response is unchanged. The agent is stored as evidence, never returned as a decision input. No new log line.

### 5. Configuration (S04, S07, S08)
- No new variable, secret, or dependency. The API stays behind `middleware.BFFCredential` (`app.go:178`).

### 6. Jobs and integrations (J04, J06, C04)
- n/a: no job, no outbound call.

### 7. Organization scope (S09)
- n/a: no tenant boundary is added.

### 8. Fraud and integrity (S10–S19, D12–D14)
- The client still sends no flag, time, or zone result. The flag NON_MOBILE_AGENT is computed on the server from the stored agent (BR39, BR40).
- Trust rule: a browser cannot forge `X-Client-User-Agent`. The BFF credential middleware runs first in every chain, so only the BFF sets it. This is the rule of `devicesession` (OI3). A client that calls the API directly has no BFF secret and gets 401.
- The idempotency key, the rate limit, and the transaction code are untouched (S11, S15).
- Residual: the agent stays client-reported evidence; a user can spoof the browser agent at the BFF. This is not new and is the reason the flag is a signal, not an authorization (BR39).

### 9. Identity, outbound calls, cost, surface (S20–S26)
- No identity or role is read from a header. The header carries only the agent text.
- No new route, no outbound request, no new unbounded query, no new log value (S26).

## Coverage (owasp.md)

- Integrity: idempotency n/a (no new write path); race conditions n/a (no state change); N+1 not found (no query added).
- OWASP Top 10:2025: A01 not found (chain unchanged); A02 n/a; A03 n/a; A04 not found (flag stays a server signal); A05 not found (no config change); A06 n/a (no dependency); A07 not found (no auth change); A08 not found (header trusted only behind the BFF credential); A09 not found (no log change); A10 n/a.
- API Top 10:2023: API1 not found (self route, token scope); API2 not found; API3 not found (no response change); API4 not found (500-character cut, body limit); API5 not found; API6 n/a; API7 n/a; API8 not found; API9 n/a; API10 n/a.

## Abuse-case walk

| Endpoint | 1 tamper | 2 repeat | 3 low-priv | 4 other scope | 5 amount | 6 posted | 7 file/CSV |
|---|---|---|---|---|---|---|---|
| POST /api/app/attendance/me/clock-in | ok (agent is evidence; flags are server-side) | ok (unchanged, idempotency key) | n/a (self route) | ok (token scope) | n/a | n/a | ok (photo checks unchanged) |
| POST /api/app/attendance/me/clock-out | ok | ok | n/a (self route) | ok | n/a | n/a | ok |
