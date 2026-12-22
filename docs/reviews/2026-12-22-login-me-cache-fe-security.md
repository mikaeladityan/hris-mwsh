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

Findings: none

Remediation: none needed

Re-review: `bun run check:security` on the evidence commit: `security-quality: PASS (6 changed files, 1 security scope(s))`

Status: PASS
