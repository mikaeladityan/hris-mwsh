# Security review: login-me-cache

Branch: `bugfix/login-me-cache`. Reviewed diff: `080dcd8..47b1204`.
Reviewer: claude:opus-5.6 (the builder session).

Scope: apps/web/src/features/auth (`use.auth.ts`), apps/web/src/test/auth

Skill: frontend-security-review

## What changed

- `useFormAuth` → `onSuccess` removes the `AUTH_ME_KEY` cache entry. Before, it invalidated the entry and refetched it.

## Checklist coverage

- Authorization: no change to a route guard, `<Can>`, or a permission key. `resolveShell` still asks the server for the account.
- Session and tokens: no change. The cache entry holds the account answer and no token.
- Account change: the removal also drops the `/me` answer of a previous account. A new test covers this case.
- Act-as: the key prefix also matches the entries of act-as targets, as in logout. The next guard reads them again.
- CSRF, CSP, server functions, redirects, `VITE_` env, uploads: no change.
- XSS: no new rendered value.
- Idempotency, race conditions, N+1: no new mutation. The guard sends one `/me` request; the test asserts one call.
- Dependencies: no change.

- In-flight `/me` request: `removeQueries` drops the entry, so the next guard starts its own request. The session generation in `auth.store.ts` refuses a late answer of the earlier session. No test simulates a pending request.

### Coverage (owasp.md)

- Idempotency: n/a: sign-in has no `idempotency_key`; a repeated cache removal has no extra effect
- Race conditions: not found: checked the in-flight case above and `applyMeAnswerAtom`
- N+1: not found: checked that the guard sends one `/me` request (test assertion)
- A01 Access control / API1 / API5 / API7: not found: guards, the `next` check, and the endpoints are unchanged. Tenant isolation: n/a (S09)
- A02 Misconfiguration / API8: not found: CSRF, CSP, and cookie options are unchanged
- A03 Supply chain: n/a: no dependency change
- A04 Cryptography: not found: tokens stay in the BFF; the cache holds the account answer only
- A05 Injection: n/a: no new SQL, HTML, header, or rendered value
- A06 Insecure design / API6: not found: an account change still clears the personal caches
- A07 Authentication / API2: not found: the server still checks the session on each `/me` request
- A08 Data integrity: not found: the change touches the browser cache only
- A09 Logging and alerting: n/a: no logging change
- A10 Exceptional conditions: not found: the guard still rethrows an error that is not a 401
- API3 Object properties: not found: the login body and the answer types are unchanged
- API4 Resource consumption: not found: the failing refetch and its retries are gone
- API9 Inventory: n/a: no route change
- API10 Third-party APIs: n/a: no external integration

Findings: none

Remediation: none needed

Re-review: `bun run check:security` on the evidence commit: `security-quality: PASS (15 changed files, 1 security scope(s))`

Status: PASS
