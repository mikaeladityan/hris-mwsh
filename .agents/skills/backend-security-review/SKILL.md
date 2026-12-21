---
name: backend-security-review
description: 'Backend security gate after the tests: RequirePerm, scope and IDOR, SQL, input limits, integrity (idempotency, races), sensitive data, secrets, OWASP coverage, and the BSEC checks of check:security. Use when a backend change is built, or for "cek keamanan", "race condition".'
---

# Backend Security Review (Gate)

Gate position, tiers, team mode, and the evidence and scan loop:
`../backend-code-review/references/gate-protocol.md`.

Position in the flow: implementation (module/endpoint + auth) → tests written → **security review**
completed → code review → verify.

Rules: S01–S26 (`../backend-dev-flow/references/rules/security.md`), D04, D05, D09, D10,
D12–D14, E04, H02–H05, J04, J06, C04, T07–T11. The S20–S26 rows cover the OWASP API Security
Top 10 (2023) items that the earlier rules did not. `../backend-dev-flow/references/rules/owasp.md`
maps every OWASP item to these rules.

## Scope

Review the changed files plus every route of every touched module (a missing gate on an
untouched sibling route is still a finding). List the routes first:

```bash
grep -n 'mux.Handle\|route(' apps/api/internal/modules/<module>/routes.go
grep -n 'x-permission' packages/contract/openapi/paths/<module>.yaml
```

For inline work, run
`base=$(bun scripts/base-branch.ts --fetch --require) && mb=$(git merge-base "$base" HEAD) && bun run check:security -- --base "$mb" --head HEAD`.
`--fetch` updates the PR base ref first. A failed fetch or a missing ref stops the chain.
Under the `orchestrator`, skip that scan in the worker; O7 runs it and checks the evidence.

`check:security` sees committed changes only. Fetch `origin/main` and `origin/staging` before calculating
the merge base when the PR base may have advanced. On uncommitted work, read the BSEC rules below by hand.

## Checklist

### 0. Business rules

- [ ] Every business rule of the module docs names at least one test. A rule with no test is
      not implemented (L007). List the gaps before the walk.

### 1. Authorization (S01, S05)

- [ ] Every route chain has `middleware.RequirePerm(key)` or `RequireAnyPerm(...)` after `Guard.Authenticate` and
      `Guard.RequireActive` (BSEC001). Public routes are listed in S24.
      The S01 exception is the self-service routes of `apps/api/internal/modules/me/`
      (`../backend-dev-flow/references/rules/security.md` → S01). HRIS has no global lookup route.
- [ ] The key matches the action: read / create or write / update / delete / restore; sensitive
      actions use their own key. Sub-routes (`/import/*`, `/export`, `/report/*`, `/sheet/*`,
      `/{slug}/<action>`) included.
- [ ] Owner-scoped data (import cache and job status, self-service, own account) is checked in
      the service; out of scope returns 404.
- [ ] The actor comes from `auth.UserFrom(ctx)`, never from the body or the path (S10).
- [ ] The route tests of each endpoint match T02 (`../backend-dev-flow/references/rules/testing.md`),
      including the S01 exception cases.

### 2. SQL (D04, D05, D09)

- [ ] SQL lives only in `queries.sql` (sqlc). No `fmt.Sprintf` or string concatenation into SQL, no `database/sql` (BSEC003).
- [ ] Dynamic `ORDER BY` columns come from a spec enum and a fixed `CASE` in the query.
- [ ] Search input is a bound parameter. `%`, `_`, and `\` are escaped before an `ILIKE` pattern.
- [ ] No query inside a loop over rows (D09). An N+1 list lets one request with the maximum
      page size run hundreds of queries: treat it as a DoS vector, 🔴 on list endpoints.
- [ ] The page size has a hard maximum in the spec, and the handler calls `httpx.CheckListWindow` (D10).
- [ ] Give every new list read a hard `LIMIT` and a fixed order; an argued bound is no cap (S22, D10, L203).

### 3. Input (H02, H03, S06)

- [ ] Every route chain has `d.Validate` (the spec request check) before the handler. A body is decoded once (BSEC002).
- [ ] Every string has `maxLength`, every array `maxItems`, and every number a range in the spec.
- [ ] Path and query values are typed and bounded in the spec.
- [ ] Large bodies have `middleware.BodyLimit`; uploads check size and type before parsing,
      and storage keys are random (S19).

### 4. Data exposure (H04, E04, S03)

- [ ] Responses are mapped generated types. No `password`, hash, token, internal flag, or column the caller
      should not see; no credential or token field in any schema (BSEC004).
- [ ] RBAC-gated fields are stripped with `rbac.HasPerm` in the handler.
- [ ] Error messages carry no database text, paths, or stacks; no hand-built 500.
- [ ] Logs carry no secrets. A log call passes user values as `slog` attributes. No token, password, or cookie
      reaches a log (S03).
- [ ] Change rows and activity descriptions carry no secrets.

### 5. Configuration (S04, S07, S08)

- [ ] No secrets in code, tests, fixtures, or committed `.env*` files. New variables are in
      `apps/api/internal/platform/config/config.go` (a missing value stops the process) and `.env.example`
      (placeholder), and in CI `env:` when tests need them.
- [ ] The API stays bound to `127.0.0.1` and behind the BFF credential (`middleware.BFFCredential`, ADR 0033).
- [ ] A new dependency: `bun run --cwd apps/api vulncheck` and `bun run check:audit` ran and their result is in the report.

### 6. Jobs and integrations (J04, J06, C04)

- [ ] River workers validate their args before use.
- [ ] Args carry ids, mode, and actor email only; no secrets or file contents.
- [ ] Redis keys come from validated ids or constants.
- [ ] Unique jobs stop overlap; status endpoints check the owner.
- [ ] Outbound calls have a context and a timeout, and run outside transactions (C04, D03).
- [ ] Google Sheets writes escape formula characters in user text (S18).

### 7. Organization scope (S09)

- [ ] The change adds no organization or tenant boundary, and does not claim isolation between
      deployments. A design that needs one is an open decision (`AGENTS.md`).

### 8. Fraud and integrity (S10–S19, D12–D14)

Balances, money, and document status are fraud targets. Apply every check that fits the change.

- [ ] Request schemas carry ids, quantities, and user text only. The server computes prices,
      totals, status, document numbers, actor fields, and timestamps (S10).
- [ ] Every request that posts a balance, money, or a document carries `idempotency_key`; the service
      stores scope (operation + actor) + key + `request_hash` on the effect row with a unique
      constraint, in the same transaction (S11).
- [ ] Replay returns the first result (200, no second activity log); another payload → 409
      `IDEMPOTENCY_CONFLICT`; a concurrent identical request resolves to the winner (S11, T08).
- [ ] When a change edits a service, check every mutating endpoint in that service for an idempotency key (S11, L222).
- [ ] Quantities and amounts are positive unless zero is valid; `CHECK` constraints exist;
      exact decimal math, no float (S12, D13).
      Judge a float risk by the spacing of doubles at the maximum amount, not by 2^53 (L108).
- [ ] No update or delete path on posted balance changes, approved documents, approvals, or
      audit events; corrections are reversal or correction rows; period windows hold (S13).
- [ ] Sensitive actions (reverse, approve, cancel, role or permission change) have a dedicated
      key and a required reason, and write a change row with before and after (S14).
- [ ] An actor cannot decide their own document, manage their own account, or grant keys they do
      not hold (`rbac.MissingPermissions`, S2-F2); access for these checks is read from the database in the transaction (S14).
- [ ] Domain history tables gain no update or delete path (S17).
- [ ] Login, refresh, export, and message endpoints are rate limited (`middleware.RateLimit`); responses do
      not reveal whether an account exists (S15).
- [ ] An inbound callback (none exist today) verifies signature, timestamp, event id, and
      re-reads the provider (S16).
- [ ] Exports check the permission, cap with a count before rendering, escape formula cells,
      and log report exports (S18).
- [ ] Uploads check size and magic bytes, use random keys, private storage, and presigned
      downloads (S19).
- [ ] State transitions are conditional writes with a row-count check or a locked check-then-act;
      wrong state → 409; stale `expected_version` → 409 `STALE_VERSION` (D12, D14).
- [ ] Every invariant has a database constraint as well as the service check (D13).
- [ ] Locks follow the documented order (account session lock, RBAC locks) (D14).
- [ ] Race tests exist for balance, money, and status changes (T07).
- [ ] Each row of the module's Abuse cases table has a test (T11).
- [ ] When a rule relies on a revocation, serialise every path that creates those rows under one lock (L168).

### 9. Identity, outbound calls, cost, surface (S20–S26)

- [ ] `/api/app/*` accepts only a PASETO access token as Bearer. `/api/auth/refresh` accepts only a
      refresh token (`apps/api/internal/modules/auth/`). A new route group has its own credential.
      Each group has a wrong-credential test: a refresh token as Bearer on one `/api/app/*` route → 401;
      an access token in the refresh body → 401 (S20).
      No identity or role is read from a path, header, or body field.
- [ ] No request goes to a URL from a user, a setting, or a job payload without the host and
      scheme allowlist and the private-address block after DNS resolution (S21).
- [ ] New queries stay bounded: the page size has a maximum (D10); arrays and strings in the spec
      have `maxItems` and `maxLength`; free-text search has an index; large bodies have a body limit;
      the 60 s `middleware.Timeout` of `apps/api/internal/app/app.go` stays on. No transaction longer than the
      request on a request path. The database has no `statement_timeout` today: report a new
      slow or unbounded query as a finding (S22).
- [ ] Third-party responses (for example a future Google Sheets client) are parsed, validated,
      size-capped, and timed out, and re-checked before they change money or status (S23, C04).
- [ ] No debug, test, or documentation route is served; public routes stay `/health` and
      `apps/api/internal/modules/auth/` (S24).
- [ ] Passwords go through `apps/api/internal/platform/auth/password.go` (argon2id). A future API key is stored as a
      hash, and a revoked key fails with 401. A password reset, a password change, or a role
      change revokes the account's refresh tokens (S25).
- [ ] Write a revocation time in the revoking transaction, and take it and every compared time from the Postgres clock (S25, ADR 0010, L276).
- [ ] User values reach logs as `slog` attributes, not in the message string. Header values carry
      no raw user text. A redirect goes to a fixed or allowlisted target (S26).
- [ ] When a change adds a user value to one activity log, strip control characters in every log of that handler (L139).
- [ ] Pin the connection to the address the SSRF check resolved; never let the client resolve the host again (L169).

## Coverage report (always)

Fill the report block of `../backend-dev-flow/references/rules/owasp.md`: the three integrity
classes (idempotency, race conditions, N+1), then every OWASP Top 10:2025 and API Top 10:2023
row. Each line is found (with findings), not found (with what you checked), or n/a (with the
reason). Never drop a line, even when the change looks unrelated.

## Abuse-case walk

Do this for every mutating endpoint in scope. Write one line per question in the report.

1. The client sends a different price, amount, owner, actor, or status. Does the server ignore
   or reject it? (S10)
2. The same request arrives twice, or 10 times in parallel. Is there exactly one effect?
   (S11, D12, D14, T07, T08)
3. A low-privilege actor calls it. Is it 403? Can the actor decide their own document or grant
   themselves a key? (S01, S14)
4. The slug or id belongs to another user's scope. Is it 404? (S05)
5. The quantity or amount is negative, zero, or huge. Is it 422 or 400, with no state change? (S12, D13)
6. The target is a posted record. Is the change refused, with a reversal as the only path? (S13)
7. The input is a CSV formula or a malicious file. Is it escaped or rejected? (S18, S19)

Every answer "no" is a 🔴 finding. Add each new abuse case to the module's Abuse cases table so
T11 turns it into a test.

## Report format

```markdown
## Security Review — <module or change>

Routes reviewed: N (list)

### 🔴 Must fix
1. **<file>:<line> — <issue> (S01, sec:BSEC001)**
   Risk: <what an attacker can do>. Fix: <specific change>.

### 🟡 Should fix
1. ...

### Coverage (owasp.md)
<the report block from `owasp.md`, every line filled>

### ✅ Checked, no issue
- Authorization: N routes gated with T02 tests; M `me/` routes (S01 exception) with their T02 tests
- SQL and N+1: ...
- Fraud and integrity: ...

### Abuse-case walk
| Endpoint | 1 tamper | 2 repeat | 3 low-priv | 4 other scope | 5 amount | 6 posted | 7 file/CSV |
|---|---|---|---|---|---|---|---|
| POST /… | ok (S10) | 🔴 no key (S11) | ok | ok | n/a | n/a | n/a |
```

Every finding cites a rule ID (and the checker code when one fired). If there are no findings, say
so in one line and list what was checked.

## Evidence file

Write the evidence file `docs/reviews/*-security.md` (`../backend-code-review/references/gate-protocol.md` → Security evidence
file and scan loop). The format is unchanged. Commit the source and the evidence before the scan (L158). Then run the scan loop.
