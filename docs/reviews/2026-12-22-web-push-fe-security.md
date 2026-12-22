# Security review: web-push fe track (T19 to T22), self-review checkpoint T23

Branch: `feature/web-push-fe`. Reviewed diff: `b0dc136..10c555c` (T19 `aefb40e`, T20 `99685a1`, T21 `f09582f`, T22 `689aec6`, fix commit `10c555c`).
Reviewer: claude:sonnet (the fe worker that built the track; self-review, flow §7). The orchestrator set the dispositions (2026-12-22).

Scope: apps/web (`src/features/me/notification`, `src/features/auth` (logout files), `src/lib/csp.ts`, `src/lib/contract-types.ts`, `public/sw.js`)

Skill: frontend-security-review

Section result: no must-fix finding. Three should-fix findings and one nit are fixed in `10c555c`. One nit (F4) is an accepted low risk. None was exploitable for a leak of a token, an endpoint, or a key.

## Entry points reviewed: 5

1. Config read: `PushShellSync` and `PushDeviceControl` → `usePushConfig` → `push.service.config` → `pushConfigFn` (GET, `requireSessionMiddleware`) → `GET /api/app/me/push/config`. No permission key: self-service (S01).
2. Enable: `PushDeviceControl.enable` → `useFormPushRegister` → `push.service.register` → `pushRegisterFn` (POST, `requireSessionMiddleware`) → `PUT /api/app/me/push/subscriptions` (guard `forbid-act-as`, rate limit; verify after the `be` merge).
3. Status: `usePushStatus` and `runPushSync` → `push.service.status` → `pushStatusFn` (GET) → `GET /api/app/me/push/subscriptions/{endpoint_hash}` (own rows; verify after the `be` merge).
4. Disable: `PushDeviceControl.disable` → `useActionPushRemove` → `push.service.remove` → `pushRemoveFn` (POST) → `DELETE /api/app/me/push/subscriptions/{endpoint_hash}` (`forbid-act-as`; verify after the `be` merge).
5. Logout: `useActionAuth` → `dropPushSubscription` → `authService.logout(hash)` → `logoutFn` (POST, no session middleware by design) → `signOut` → `DELETE` push route with the own token, then `POST /api/auth/logout`.

The service worker `public/sw.js` has no entry point to the API: it calls nothing.

## Findings

Severity labels: should-fix, nit. A pre-existing item is marked. The numbered list below is the text as found at `689aec6`. The table gives the disposition (flow §7).

| # | Disposition | Fix commit | What changed |
|---|---|---|---|
| 1 | accepted and fixed | `10c555c` | `signOut` refreshes an expired or near-expiry own token under the store lock (`withFreshTokens`, helper `refreshWith` shared with `loadShellSession`). A 401 from the push route refreshes once and retries once. All inside the 2 second budget. The API logout uses the rotated refresh token. The act-as token is never used. Tests: "signOut refreshes an expired own token once" (7 cases). |
| 2 | accepted and fixed | `10c555c` | `dropPushSubscription` ends after 2 seconds (`settleWithin`, new `src/lib/settle-within.ts`, shared with the BFF). A slow or failed unsubscribe still gives the hash. Tests in `push-browser.drop.test.ts`. |
| 3 | accepted and fixed | `10c555c` | `queryClient.query` replaces `fetchQuery`. `verify-greps.ts --include-ui` exits 0. |
| 4 | accepted, low risk, no fix | – | The 2 second limit stops the wait, not the fetch. `api.server.ts` has its own 30 second timeout and sends only to the API. No data leaves, no state changes after the logout. |
| 5 | accepted and fixed | `10c555c` | `isSafePushLink` moved to `push-link.ts`. The bell row link and the service worker message use the one check. Test: bell row links `"/\t/evil.example"` and `"/a\nb"`. |

Residual note on finding 1: after a refresh on the 401 path, the new tokens are not written back to Redis, because the session is destroyed in the same call. A parallel request of another tab that refreshes in the same moment can race on the refresh token. At a logout this is accepted.

1. **should-fix, `apps/web/src/features/auth/auth-session.server.ts:98-104`, BR40 and AC60 (FS02 neighborhood)**: `signOut` sends `session.accessToken` as it is stored and does no refresh. After the access token expires (about 15 minutes), the push `DELETE` answers 401 and the row stays. The logout still ends the session (AC61 holds), but AC60 ("the row is deleted") fails for an idle session. Mitigation that exists: step 4 of the shell load drops the browser subscription on the next sign-in on that browser (AC73), and the push service then answers 404 or 410 and the worker deletes the row. Risk: a short window with a live row for a browser that the account left. Fix: refresh the token inside the 2 second budget (`store.withFreshTokens`) before the push call.
2. **should-fix, `apps/web/src/features/auth/use.auth.ts:65` and `apps/web/src/features/me/notification/push-browser.ts:105-116`, BR40 (availability)**: the browser step of the logout has no time limit. A failure never blocks the logout, but a slow or hanging `subscription.unsubscribe()` (a network call to the push service) delays `authService.logout` and so the cookie clear. Fix: limit `dropPushSubscription` to 2 seconds in the hook (a race that resolves `undefined`).
3. **should-fix (convention), `apps/web/src/features/me/notification/push.queries.ts:56`, FD05**: `queryClient.fetchQuery` is deprecated. `verify-greps.ts --include-ui` reports it as hit [6d]. Fix: use `queryClient.query(...)`.
4. **nit, `apps/web/src/features/auth/auth-session.server.ts:104`**: the 2 second limit is a `Promise.race`. The fetch is not aborted: `api.server.ts` has no `signal` option and is outside the fe files. The request ends at its own 30 second timeout. No data leaves except to the API. Fix, only with a contract of the owner of `api.server.ts`: add an optional `signal` to `CallOptions`.
5. **nit, pre-existing, `apps/web/src/features/me/notification/components/notification-bell.tsx:31`, FS04**: a row link is checked with `isInternalNavigationUrl` only. It accepts a path with a tab or newline (`"/\t/host"`). `history.push` uses `pushState`, which refuses another origin, so the result is a thrown `SecurityError`, not an open redirect. The push path uses `isSafePushLink`, which also refuses control characters. Fix: reuse `isSafePushLink` here, or add the control-character check to `isInternalNavigationUrl`. This file was touched only to mount the push control.

## Checklist coverage

### 1. Authorization (FS01)
- The control is not a screen with a permission key. It is self-service (S01) in the popover. No `requirePermission`, `<Can>`, or sidebar entry is needed (frontend-auth Checklist B exception for `me/`).
- Act-as: the control is hidden (`deriveRegionState`: act-as first), and the shell steps skip. The API remains the authority: 403 `ACT_AS_BLOCKED` for register and delete (verify after the `be` merge).
- No new bypass logic.

### 2. Session, cookie, and tokens (FS02, FA07)
- No token reaches browser code. The browser holds the endpoint, the push keys (inside the browser object), and the marker `hris:push:account` with the account id. The marker is not a secret and is not a token.
- The four push server functions return the typed summary only: no endpoint, no key, no header.
- `logoutFn` takes only the 64 character lower-case hex hash (`/^[0-9a-f]{64}$/`, checked in `signOut`). The push call uses the own token (`session.accessToken`), never `session.actAs.accessToken` (test: "never sends the act-as token").
- Logout order holds: act-as end, push removal (2 seconds), API revoke, Redis delete, cookie clear. Steps after the push call run on every failure and on a timeout (tests for 404, 500, never answers).
- The warning log of `signOut` names the account id only. A test asserts that it holds no hash.

### 3. BFF boundary and request middleware (FS07, FS08, FD03)
- The four push server functions are exactly: `GET /api/app/me/push/config`, `PUT /api/app/me/push/subscriptions`, `GET /api/app/me/push/subscriptions/{endpoint_hash}`, `DELETE /api/app/me/push/subscriptions/{endpoint_hash}`. Each lists `requireSessionMiddleware`. Each state-changing one uses `method: "POST"` (the CSRF check of `start.ts` applies). `api-paths.ts` (locked, unchanged) already lists them.
- `logoutFn` keeps no `requireSessionMiddleware` (it reads the session by itself, as before). Its new validator drops any value that is not a string.
- Every API call goes through `bffCall` or `deps.api.call` with a contract path. No `fetch` to the API.
- CSP: `worker-src 'self'` is set in `buildCsp` for production and development (test in `csp.test.ts`). The nonce and `script-src` are unchanged. No `blob:` or wildcard in `worker-src`.

### 4. Env and bundle (FS05)
- No `import.meta.env` or `process.env` in the changed files. The VAPID public key comes from the API config at run time. The private key never reaches the web app.

### 5. Rendering untrusted content (FS03)
- No `dangerouslySetInnerHTML`, `innerHTML`, `eval`, or `new Function` in the changed files. The service worker passes `title` and `body` to `showNotification` as text.

### 6. Redirects (FS04)
- A push link is checked twice. First in `public/sw.js` (`safeLink`: one leading `/`, not `//`, no backslash, no control character; otherwise `/`). Then in the page (`isSafePushLink` before `router.history.push`). Tests cover `https://`, `//`, backslash, tab, `javascript:` on both sides.

### 7. Errors (FS06)
- No `error.stack` is rendered. The toasts use fixed Indonesian texts. `console.warn` in `auth.functions.ts` is the existing call and prints no hash.

### 8. Client trust and integrity (FF05, FS09 to FS12)
- No contract request here has `idempotency_key`. The register route is an upsert by endpoint (BR38), so a repeated click is safe; the button is disabled while busy.
- No owner, role, or permission value goes to the API. The browser sends the subscription it made and the key it used; the API checks the key (`PUSH_KEY_MISMATCH`).
- No personal data in a URL. The endpoint hash is in the BFF to API path only (a SHA-256 of a secret endpoint).

### 9. Uploads and downloads
- Not in scope.

### 10. Dependencies
- No `package.json` or lockfile change in the fe track.

### Coverage (owasp.md blocks that apply to the frontend)
- Idempotency and race: double click on enable is safe by upsert; the register error path drops the new browser subscription so no orphan stays.
- Lost answer: not an S11 write with a key; a failed enable leaves the control in `off`, and the user taps again (ui.md, "Lost answer").
- HTTP N+1: none. Status check is one call per page load; the sync runs once per page load (`staleTime: Infinity`).

## Checked, no issue
- Authorization: self-service control; act-as hidden and refused by the API.
- Session: no token in the browser; the act-as token is never sent to the push route; the logout order holds on failure and timeout.
- Integrity: link validated twice; the service worker has no `fetch` listener, no cache call, no import, no network call (test AC70, with a positive control).
- Rendering: no raw HTML.

## Not run
- Browser check of the service worker registration under the production CSP and the iOS install guidance (N8). It needs the user's yes. Visual: bell popover footer in six states — browser run pending user yes.
- Security scan `check:security`: see Re-review.

Findings: 5 found (F1 to F5): 3 should-fix, 2 nit (F5 pre-existing). F1, F2, F3, F5 fixed in `10c555c`. F4 accepted as low risk. No finding is open. No must-fix.

Remediation: see the disposition table under "Findings". All fixes are in `10c555c`.

## Verification

Commands run in this worktree on `10c555c`, all exit 0:

- `bun run --cwd apps/web test:logic src/test/me/notification src/test/auth src/test/lib`: 55 files, 502 tests.
- `bun run --cwd apps/web test:ui src/test/me/notification`: 3 files, 52 tests.
- `NODE_OPTIONS=--max-old-space-size=8192 bun run --cwd apps/web typecheck`.
- `NODE_OPTIONS=--max-old-space-size=8192 bun run --cwd apps/web gate`: conventions 0 error 0 warn, arch 15 tests, typecheck, 145 files, 1,249 tests.
- `bun .agents/skills/frontend-verify/scripts/verify-greps.ts --include-ui`: no hit (6a-6i, 2,543 added lines). Before the fix it had one hit, `[6d] FD05`.
- `bun run check:parity` (no `--strict`, plan note N7): exit 0, 0 error, 0 warn (run at `689aec6`; the fix touches no contract file).

Expected scan error: the diff from the merge base includes the contract lock `b0dc136` (an `apps/api` migration). The scan then asks for `backend-security-review` evidence. That file belongs to the `be` and `ARC` tracks and does not exist yet. The fe track writes no backend evidence. The error disappears when the `be` evidence exists.

Re-review: `bun run check:security -- --base 2d47231 --head HEAD` on `49f2fce` (after `git fetch origin main staging`) printed:

```
EVIDENCE Evidence is missing backend-security-review
security-quality: FAIL (0 finding(s), 1 evidence error(s))
```

The scan has 0 source findings (FSEC rules) and no fe evidence error. The one error is the expected missing backend evidence (see "Expected scan error" above); it is not written here. The fe evidence file passes its own checks: Scope names `apps/web`, the skill name is present, and the last `Status:` line is `Status: PASS`.

Status: PASS
