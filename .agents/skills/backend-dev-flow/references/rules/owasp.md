# OWASP coverage

Every security review (`backend-security-review`, `frontend-security-review`), every backend code
review (`backend-code-review`), and every CODE review (`.agents/prompt-review.md`) reports each
row below as **found** (with findings), **not found** (with what you checked), or **n/a** (with
the reason, for example "the change adds no outbound call"). Never drop a row. This file owns
the mapping; the review skills link here.

Sources: [OWASP Top 10:2025](https://owasp.org/Top10/2025/) and
[OWASP API Security Top 10:2023](https://owasp.org/API-Security/editions/2023/en/0x11-t10/).

HRIS has no tenant (S09). Rows that depend on it say so. Do not report tenant isolation as checked;
report it as n/a with S09. River inserts a job in the transaction of the data (J02), so a lost job after a commit is not a gap.

## Integrity classes (always first)

| Class | Rules | Check |
|---|---|---|
| Idempotency | S11, T08, FS10, FS12 | A balance, money, or document POST carries `idempotency_key`; the key, scope, and `request_hash` are stored with a unique constraint in the effect's transaction; replay, conflict, and parallel tests exist; forms send one key per dialog open and keep it while an outcome is uncertain (FS12) |
| Race conditions | D12–D14, T07 | One conditional write with a `count` check, or a locked check-then-act in one transaction, backed by a database constraint; a test with parallel calls or a held lock |
| N+1 | D09, T09, FD06, FQ07 | No query or API call per row or in a loop. Backend: HRIS has no statement-count helper (T09), so record the hand review. Frontend: the service test asserts the exact `apiFetch` calls |

## OWASP Top 10:2025 (web application)

| OWASP | Rules in this repo | Check |
|---|---|---|
| A01 Broken Access Control (includes SSRF) | S01, S05, S14, S20, S21, FS01, FS04 | Every module route has `RequirePerm`, except the S01 exception (self-service `me`, public `auth`); scope checks return 404; the BFF credential first; one identity per route group; no fetch of a user-supplied URL; `next` redirect checked. Tenant isolation: n/a (S09) |
| A02 Security Misconfiguration | S06, S07, S24, FS07, FS08 | Body limits; the API listens on `127.0.0.1` and sets no CORS; browser headers come from the BFF; no debug or documentation route. Gap: check the CSP of the web app (FS08) |
| A03 Software Supply Chain Failures | S08, G15 | `go.sum` committed; `vulncheck` on a Go dependency change; `bun install --frozen-lockfile` and `bun run check:audit` on a JS dependency change; the package added only to the workspace that uses it |
| A04 Cryptographic Failures | S04, S25, FS02 | Secrets from `config.Load()`; `PASETO_LOCAL_KEY` is 64 hex characters; argon2id passwords; a future API key stored as a hash; the BFF session cookie `__Host-hris_session` holds only a random id. TLS ends at the proxy (outside this repo) |
| A05 Injection | D04, D05, S18, S26, FS03 | SQL only in `queries.sql` (BSEC003, `sqlc diff`); sort from an enum; CSV and sheet formula escaping; no user text in a log message string or a header; no `dangerouslySetInnerHTML`; print HTML escaped |
| A06 Insecure Design | T11, S10, S12–S14 | Abuse-case walk done; server-computed money, status, and actor; invariants with constraints; separation of duties |
| A07 Authentication Failures | S15, S20, S25, FS02 | Login and refresh rate limits; equal response for an unknown account; one credential type per route group; refresh rotation and revocation |
| A08 Software or Data Integrity Failures | S02, S13, S16, S17, J02 | Activity log on every mutation; posted records immutable; history tables append-only; inbound callbacks verified (none today); a job that must not be lost is inserted in the same transaction (J02) |
| A09 Security Logging and Alerting Failures | S02, S03, S26 (logging); no rule for alerting | Activity log; no secrets or bodies in logs; request id; user values in `slog` attributes. Alerting on 5xx and auth failures has no rule; report what exists |
| A10 Mishandling of Exceptional Conditions | E01–E05, C03, FS06 | `AppError` subclasses; only `errorHandler` renders; no internal text to the client; no fire-and-forget of required work; no stack trace in the web app |

## OWASP API Security Top 10:2023

| OWASP | Rules in this repo | Check |
|---|---|---|
| API1 Broken Object Level Authorization | S05, T11 | An id or slug out of the actor's scope → 404 (import cache owner, `/me/*`, own account). Tenant: n/a (S09) |
| API2 Broken Authentication | S15, S20, S25 | As A07 |
| API3 Broken Object Property Level Authorization | H02, H04, S10, FS09 | Bodies through the request validator (`d.Validate`); mapped contract types with no credential field (BSEC004); `rbac.HasPerm` strips gated fields; no client-set owner, status, or price |
| API4 Unrestricted Resource Consumption | S06, S15, S18, S22, D10, C05 | Body, `take`, array, and string caps in the spec; list window `page × take` ≤ 10,000 (`httpx.CheckListWindow`, D10); report row cap; 60 s request context; rate limits on costly calls. Gap: no database `statement_timeout` or pool timeout (S22) |
| API5 Broken Function Level Authorization | S01, S14, S20 | A permission key per action; system-only routes use `middleware.RequireSystem`; no role read from the request |
| API6 Unrestricted Access to Sensitive Business Flows | S15, S14, T11 | Rate limit on flows a script can abuse (login, export, message send) |
| API7 Server Side Request Forgery | S21 | No user-supplied URL today; a new one needs the allowlist and the private-address block |
| API8 Security Misconfiguration | As A02 | As A02 |
| API9 Improper Inventory Management | S24 | Public routes: the S24 list; no documentation, debug, or job-board route; the module `api.md` updated |
| API10 Unsafe Consumption of APIs | S23, C04 | Every third-party response (for example a future Google Sheets client) parsed, validated, timed out, and size-capped |

## Report block

Copy this into the review report and fill every line:

```markdown
### Coverage (owasp.md)
- Idempotency: <found: … | not found: checked … | n/a: …>
- Race conditions: <…>
- N+1: <…>
- A01 Access control / API1 / API5 / API7: <…>
- A02 Misconfiguration / API8: <…>
- A03 Supply chain: <…>
- A04 Cryptography: <…>
- A05 Injection: <…>
- A06 Insecure design / API6: <…>
- A07 Authentication / API2: <…>
- A08 Data integrity: <…>
- A09 Logging and alerting: <…>
- A10 Exceptional conditions: <…>
- API3 Object properties: <…>
- API4 Resource consumption: <…>
- API9 Inventory: <…>
- API10 Third-party APIs: <…>
```
