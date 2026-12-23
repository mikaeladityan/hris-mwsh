# Frontend security review: session persistence (fe track, T11–T12)

Date: 2026-12-23 · Branch: `feature/session-persistence-fe` · Plan: `docs/plans/2026-12-23-session-persistence.md` (T13)

Scope: `apps/web/src/lib/` (session, session-call, session-guard, session-context, api, bff-result, session-notice, session-redis-policy),
`apps/web/src/features/auth`, `apps/web/src/features/me/sessions`, `apps/web/src/features/me` (password change), `apps/web/src/app/(auth)/login.tsx`
Skill: frontend-security-review

Entry points reviewed: 9
1. Card "Perangkat Aktif" → `useMeSessions` → `sessions.service.list` → `sessionsListFn` → `GET /api/app/me/sessions` (self-service, no key, `forbid-act-as`).
2. Dialog "Akhiri sesi ini?" → `useActionMeSessionEnd` → `sessionEndFn` → `DELETE /api/app/me/sessions/{id}` (self-service, `step-up`, `forbid-act-as`).
3. Dialog "Akhiri semua sesi lain?" → `useActionMeSessionEndOthers` → `sessionsEndOthersFn` → `DELETE /api/app/me/sessions` (same guards).
4. Step-up field → `useFormMeReauth` → `reauthFn` → `POST /api/app/me/reauth` (rate limit `auth-reauth`, `forbid-act-as`).
5. Password change → `meChangePasswordFn` → `changePasswordAsSession` → `PATCH /api/app/me/password` (answers `AuthSession`).
6. Sign-in → `loginFn` → `signIn` → `POST /api/auth/login`.
7. Every server function → `requireSessionMiddleware` → `requireSession` → refresh `POST /api/auth/refresh` (attemptId, lock).
8. 401 of a call → refresh once under the lock → retry once (`withRefreshOnce`).
9. Login page `?notice=` and the shell redirect `session-ended:<notice>`.
Route-side items marked "verify after merge" (the `be` track is a separate branch): the four `me` routes exist in the contract (`x-guards: forbid-act-as`, `step-up`); the whole-branch CODE review checks `RequireRecentAuth` and `ForbidActAs` in `modules/me/routes.go`.

## Checklist result

1. Authorization (FS01): the card is a self-service screen of the own account (`frontend-auth` Checklist B exception): shell guard only, no key, no `<Can>`. The four routes carry no `RequirePerm` by design (S01, S05). Under act-as the card is not rendered and the list is not read (`SessionsCard`, test `sessions-card`); the API answers 403 `ACT_AS_BLOCKED` as the authority. No inline bypass logic.
2. Session and tokens (FS02, FA07): no token reaches the browser. `changePasswordAsSession` returns `{ changed: true }` (test: no token, no user in the result). `signIn` failure values carry a status, a message, and a code, no token (test). The session cookie is written only through `deps.cookies.write` → `writeSessionCookie` → `SESSION_COOKIE_OPTIONS`; no new cookie. The cookie `Max-Age` is `sessionExpiresIn` at sign-in and at the password change; a refresh never writes it. A new session ID is made at sign-in and at the password change; the old key is deleted at once. `attemptId` lives only in the Redis record (128 bits, CSPRNG) and in the server-to-API body; it never goes to the browser or a log. The reason of an ended session is a Redis key under the hash of the ID with a 60 s TTL and holds only the API reason code.
3. BFF boundary (FS07, FS08): every new server function lists `requireSessionMiddleware`. The writes (`sessionEndFn`, `sessionsEndOthersFn`, `reauthFn`, `meChangePasswordFn`) use `method: "POST"`; CSRF runs for them in `start.ts` (unchanged). The end function accepts only a GUID path param (`endInput`); the others take input through `apiInput` or no input. All calls use `bffCall` / `callAsSession` with a contract path. Fail closed: Redis down gives 503 `SESSION_UNAVAILABLE` with no API call, no fallback session, and the cookie stays (tests SP-AC23, SP-AB17). The retry after a 401 runs only for the own token, never for act-as, never for a refused business action (`keepSessionOn401`), and a 401 means the API refused before it ran the action, so the repeat is safe.
4. Env (FS05): no new env variable; no `VITE_` value. The Redis policy check uses the existing `REDIS_URL` and logs no URL, no password, and no Redis error text (test).
5. Rendering (FS03): no `dangerouslySetInnerHTML`, no HTML builder. Device labels render as React text. The user agent is never shown; the API makes the label.
6. Redirects (FS04): the notice is a fixed enum (`SESSION_NOTICES`). The `session-ended:<notice>` outcome accepts only the five values from the body of the 401 (tests: a URL and `inactive` are ignored). `window.location.assign` gets a fixed `/login?notice=<enum>` string. No server text reaches the URL (test).
7. Errors (FS06): dialogs show fixed Indonesian text; the 5xx path shows a generic message; no stack. `SessionError.cause` keeps the Redis error in the server process only; `guardSession` sends `code`, `notice`, and `message` (fixed text), never the cause.
8. Client trust (FF05, FS09–FS12): the password is the only field the browser sends (`RequestMeReauthSchema`); the API checks it. The step-up field state is UX; the API `RequireRecentAuth` is the authority (403 `REAUTH_REQUIRED`, the dialog shows the field). No contract request here has an `idempotency_key`; an end is safe to repeat (a second end answers 404, shown as "Sesi sudah berakhir"), and a lost answer shows "Status belum pasti" with "Kirim Ulang" (DS-M07, test). No personal data in the URL: only the enum notice and the relative `next`.
9. Uploads: none.
10. Dependencies: none added.

## Coverage (owasp.md)

- Access control (A01): self-service own-row scope; the session ID path param is a GUID; another account's ID answers 404 at the API (test `sessions.service` 404 case; route test is a BE task). Act-as blocked at the API; the card hidden in the UI.
- Cryptographic failures (A02): session ID 256 bits and attemptId 128 bits from `node:crypto`; Redis key is the SHA-256 of the ID.
- Injection (A03): no HTML, no SQL; header injection is closed in `cleanUserAgent` (control characters removed, 500 characters; test).
- Insecure design (A04): fail closed on Redis loss; one refresher per session; the grace rule is bound to `attemptId`.
- Authentication failures (A07): the step-up route is rate limited at the API (429 shown in the dialog; QA black box). A wrong password keeps the session (`keepSessionOn401`, test).
- Logging (A09): no token, password, attemptId, or cookie in any log line or warning (tests for the Redis policy warning).
- Idempotency and race conditions: two tabs refresh once (test SP-AC25); the lock has a TTL; a failed release does not hide the result.
- N+1: none; the card makes one list call.

Findings: 2 (F1 should fix, fixed; F2 nit, accepted). Details:

1. `apps/web/src/features/auth/auth-session.server.ts` (`signIn`) and `apps/web/src/lib/session-call.server.ts` (`changePasswordAsSession`), FS02 / SP-BR23: when Redis could not store the new session, the API had already made a session that nobody held. Risk: a live API session (up to 90 days) that is not in the device list of any BFF session and is not used; it only lingers until its limits end it. Severity: should fix.
2. `apps/web/src/features/auth/auth-session.server.ts` (`signOut`), FS02: when Redis is down, `store.read` throws before the cookie is cleared, so "Keluar" answers an error and the session stays. Risk: low. The person sees the failure and can retry; clearing the cookie while the Redis key stays alive would leave a live session that a copied cookie could still use. Severity: nit.

Remediation: F1 fixed test-first; F2 accepted as designed. Details:

1. Accepted and fixed (test first, RED then GREEN): both sites now call `POST /api/auth/logout` with the new refresh token, best effort, and keep the 503 answer when that call fails. Tests: `auth-session.persistence.server` (two cases), `session-call.password.server` (one case).
2. Accepted as designed, no change: fail closed is the rule (SP-BR23). A logout that cannot reach Redis must not pretend to succeed. Recorded for the whole-branch review.

Re-review: after the fix, details:

After the fix: `bun run --cwd apps/web test:logic` on `src/test/lib`, `src/test/auth`, `src/test/me` green; `typecheck:heap`, `check:conventions`, `check:arch` green (see the ledger row `self-review FE`). The `check:security` scan output is recorded in the ledger row after the commit.

Status: PASS
