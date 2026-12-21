---
name: backend-security-review
description: Security gate for backend changes (apps/api, packages/shared) after the tests exist and before the code review — checks requirePerm on every route, scope and IDOR checks, raw SQL and sort whitelists, N+1 as a DoS vector, zod input validation and body limits, fraud and integrity (server-computed fields, idempotency keys, races, posted records, separation of duties, exports, uploads), sensitive data in responses and logs, error leakage, CORS, secrets, job payloads, identity per route group, SSRF, resource limits, third-party responses, credential storage, log and header injection, the OWASP coverage report, and the BSEC checks of check:security. Use when a backend endpoint is implemented, when routes, SQL, stock, money, uploads, imports, jobs, or auth changed, or for "is this secure?", "security review", "cek keamanan", "audit endpoint", "fraud", "kecurangan", "double submit", "race condition", "idempotency".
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
grep -nE '\.(get|post|put|patch|delete)\(' apps/api/src/modules/application/<module>/**/*.route.ts
grep -n '\.route(' apps/api/src/modules/application/<module>/**/*.route.ts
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

- [ ] Every route registration has `requirePerm(key)` or `requireAnyPerm(...)` as its first
      middleware (BSEC001). Public routes are listed in S24.
      The S01 exceptions are `me/` self-service routes and `GLOBAL_LOOKUP_READ_ROUTES` lists
      (`../backend-dev-flow/references/rules/security.md` → S01). For a global lookup list, check
      that it returns only the reference data S01 allows. Check that `GET /:id` and the writes keep their key.
- [ ] The key matches the action: read / create or write / update / delete / restore; sensitive
      actions use their own key. Sub-routes (`/import/*`, `/export`, `/report/*`, `/sheet/*`,
      `/:slug/<action>`) included.
- [ ] Owner-scoped data (import cache and job status, self-service, own account) is checked in
      the service; out of scope returns 404.
- [ ] The actor comes from `c.get("user")`, never from the body or the path (S10).
- [ ] The route tests of each endpoint match T02 (`../backend-dev-flow/references/rules/testing.md`),
      including the S01 exception cases.

### 2. SQL (D04, D05, D09)

- [ ] No `$queryRawUnsafe`/`$executeRawUnsafe`; every raw query is a tagged template or
      `Prisma.sql` (BSEC003). `Prisma.raw` only for code constants.
- [ ] Dynamic `orderBy` columns come from a `z.enum` and a code-side map.
- [ ] `contains` search input is bound (Prisma does it); no hand-built `LIKE` strings.
- [ ] No `await` inside a loop over rows (D09). An N+1 list lets one request with the maximum
      `take` run hundreds of queries: treat it as a DoS vector, 🔴 on list endpoints.
- [ ] `take` has a hard maximum in the Query schema (D10).
- [ ] Give every new list read a hard `take` and a fixed order; an argued bound is no cap (S22, D10, L203).

### 3. Input (H02, H03, S06)

- [ ] Every body goes through `validate("json", Schema)` and `getValidated`; no `c.req.json()`
      in a controller (BSEC002). No `z.coerce.*` (R009).
- [ ] Every string has a max length and every number a range in the shared schema.
- [ ] Params and queries go through `validate("param"|"query", …)` with `zQueryNumber`/`zQueryBool`.
- [ ] Large bodies have `bodyLimit`; uploads go through `GetUploadedFile` or `assertDocumentFile`
      (size and type before parsing), and storage keys come from `generateKey` (S19).

### 4. Data exposure (H04, E04, S03)

- [ ] Responses are mapped DTOs. No `password`, hash, token, internal flag, or column the caller
      should not see; no credential or token field in any schema (BSEC004).
- [ ] RBAC-gated fields are stripped with `hasPerm` in the controller.
- [ ] Error messages carry no Prisma text, paths, or stacks; no hand-thrown 500.
- [ ] Logs carry no secrets. A new secret body field has a `SENSITIVE_WORDS` word in its name,
      within the depth `serializeLogValue` inspects. Otherwise its route is in `OMIT_BODY` (S03).
- [ ] Change rows and activity descriptions carry no secrets.

### 5. Configuration (S04, S07, S08)

- [ ] No secrets in code, tests, fixtures, or committed `.env*` files. New variables are in
      `env.ts` (validated) and `.env.example` (placeholder), and in CI `env:` when tests need them.
- [ ] CORS stays on `CORS_ORIGINS` outside development; `secureHeaders` unchanged.
- [ ] A new dependency: `bun run check:audit` ran and its result is in the report.

### 6. Jobs and integrations (J04, J06, C04)

- [ ] Workers parse `job.data` with the payload schema before use (BSEC005).
- [ ] Payloads carry ids, mode, and actor email only; no secrets or file contents.
- [ ] Redis keys come from validated ids or constants; the import cache stores and checks its owner.
- [ ] Locks are released on every error path; status endpoints check the owner.
- [ ] Outbound calls have timeouts and run outside transactions (C04, D03).
- [ ] Google Sheets writes escape formula characters in user text (S18).

### 7. Organization scope (S09)

- [ ] The change adds no organization or tenant boundary, and does not claim isolation between
      deployments. A design that needs one is an open decision (`AGENTS.md`).

### 8. Fraud and integrity (S10–S19, D12–D14)

Stock, money, and document status are fraud targets. Apply every check that fits the change.

- [ ] Request schemas carry ids, quantities, and user text only. The server computes prices,
      totals, status, document numbers, actor fields, and timestamps (S10).
- [ ] Every request that posts stock, money, or a document carries `idempotency_key`; the service
      stores scope (operation + actor) + key + `request_hash` on the effect row with a unique
      constraint, in the same transaction (S11).
- [ ] Replay returns the first result (200, no second activity log); another payload → 409
      `IDEMPOTENCY_CONFLICT`; a concurrent identical request resolves to the winner (S11, T08).
- [ ] When a change edits a service, check every mutating endpoint in that service for an idempotency key (S11, L222).
- [ ] Quantities and amounts are positive unless zero is valid; `CHECK` constraints exist;
      `Decimal` arithmetic, no float (S12, D13).
      Judge a float risk by the spacing of doubles at the maximum amount, not by 2^53 (L108).
- [ ] No update or delete path on posted movements, condition documents, receipts, approvals,
      or QC events; corrections are reversal or correction rows; period windows hold (S13).
- [ ] Sensitive actions (reverse, approve, cancel, role or permission change) have a dedicated
      key and a required reason, and write a change row with before and after (S14).
- [ ] An actor cannot decide their own document, manage their own account, or grant keys they do
      not hold; access for these checks is read from the database in the transaction (S14).
- [ ] Domain history tables gain no update or delete path (S17).
- [ ] Login, refresh, integration, export, and message endpoints are rate limited; responses do
      not reveal whether an account exists (S15).
- [ ] An inbound callback (none exist today) verifies signature, timestamp, event id, and
      re-reads the provider (S16).
- [ ] Exports check the permission, cap with `count()` before rendering, escape formula cells,
      and log report exports (S18).
- [ ] Uploads check size and magic bytes, use random keys, private storage, and presigned
      downloads (S19).
- [ ] State transitions are conditional writes with a `count` check or a locked check-then-act;
      wrong state → 409; stale `expected_version` → 409 `STALE_VERSION` (D12, D14).
- [ ] Every invariant has a database constraint as well as the service check (D13).
- [ ] Locks follow the documented order (stock ledger, RBAC locks) (D14).
- [ ] Race tests exist for stock, money, and status changes (T07).
- [ ] Each row of the module's Abuse cases table has a test (T11).
- [ ] When a rule relies on a revocation, serialise every path that creates those rows under one lock (L168).

### 9. Identity, outbound calls, cost, surface (S20–S26)

- [ ] `/api/app/*` accepts only a PASETO access token, `/api/integration/v1/*` only an
      integration API key. A credential of the other kind is 401, with a test per group (S20).
      No identity or role is read from a path, header, or body field.
- [ ] No request goes to a URL from a user, a setting, or a job payload without the host and
      scheme allowlist and the private-address block after DNS resolution (S21).
- [ ] New queries stay bounded: `take` has a maximum (D10); arrays and strings in the shared
      request schema have `.max()`; free-text search has an index; large bodies have `bodyLimit`;
      the 60 s Hono `timeout` in `src/app.ts` stays on. No transaction `timeout` longer than the
      request on a request path. The database has no `statement_timeout` today: report a new
      slow or unbounded query as a finding (S22).
- [ ] Third-party responses (BI exchange-rate, Google Sheets) are parsed, validated,
      size-capped, and timed out, and re-checked before they change money or status (S23, C04).
- [ ] No debug, test, or documentation route is served; public routes stay `/health`,
      `modules/auth/`, and `/api/oidc`. A new integration route is in `docs/integration/openapi.v1.json` (S24).
- [ ] Passwords go through `src/lib/password.ts` (argon2id). Integration keys are stored as a
      hash. A password reset, a password change, or a role change revokes the account's refresh
      tokens (S25). A revoked integration key fails with 401.
- [ ] Write a revocation time in the revoking transaction, and take it and every compared time from the Postgres clock (S25, ADR 0010, L276).
- [ ] User values reach logs as winston metadata, not in the message string. Header values carry
      no raw user text. A redirect goes to a fixed or allowlisted target (S26).
- [ ] When a change adds a user value to one activity log, strip control characters in every log of that controller (L139).
- [ ] Pin the connection to the address the SSRF check resolved; never let fetch resolve the host again (L169).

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
- Authorization: N routes gated with T02 tests; M `me/` routes and K global lookup lists (S01 exceptions) with their T02 tests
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

Write the evidence file (`../backend-code-review/references/gate-protocol.md` → Security evidence
file and scan loop). Commit the source and the evidence before the scan (L158). Then run the scan loop.
