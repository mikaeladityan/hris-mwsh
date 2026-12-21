# Security review: be-golang-bff, track fe (T21 checkpoint)

Branch: `refactor/be-golang-bff-fe`. Reviewed commits: `f85de40..4077066` (T17 to T20).
Skill: frontend-security-review. Reviewer: the FE worker (session of T21). This is the review of the track checkpoint.
The visual check of T21 is not part of this record. The orchestrator runs it in O7 against a running Go API.

Scope: apps/web (diff `git diff f85de40..HEAD -- apps/web`: 177 files; production source under `apps/web/src/lib`, `apps/web/src/features/auth`, `apps/web/src/features/me`, `apps/web/src/app`, `apps/web/src/start.ts`, `apps/web/vite.config.ts`)
Skill: frontend-security-review

## Verification run

| Command | Exit code | Last output |
| --- | --- | --- |
| `NODE_OPTIONS=--max-old-space-size=8192 bun run --cwd apps/web gate` | 0 | conventions, arch, `tsc --noEmit` clean; logic suite: Test Files 116 passed, Tests 855 passed |
| `bun run --cwd apps/web test:ui` | 0 | Test Files 61 passed, Tests 335 passed |

## Method

The review read every server-side file of the BFF (`start.ts`, `csrf.ts`, `session.server.ts`, `session.middleware.ts`,
`session-context.server.ts`, `session-call.server.ts`, `api.server.ts`, `api-paths.ts`, `bff-input.ts`, `bff-result.ts`,
`auth-session.server.ts`, `auth.functions.ts`, `file-route.server.ts`, `app/api/files/*`, `store.ts`). It listed every
`createServerFn` file and checked the middleware and the HTTP method of each. It searched the client source for tokens,
Web Storage, `document.cookie`, `dangerouslySetInnerHTML`, `eval`, `window.location`, and `import.meta.env`.

## Findings

Order: most severe first. Rule IDs: FS = frontend-dev-flow security rules; BR and X from the plan.

1. **Medium (availability, BR4): a wrong current password ends the session.** `apps/web/src/lib/session-call.server.ts:53-59`
   (`settleFailure`) treats every 401 for the own token as a dead session. It deletes the Redis session and clears the cookie.
   The contract says `PATCH /api/app/me/password` answers 401 for `Current password is incorrect`
   (`openapi.bundled.yaml:489`). A user who mistypes the current password is signed out. The browser then runs
   `onSessionEnded` through `unwrapBff`. Confidence: **[Pasti]** (code and contract text).
   Rule: FS07/FS08 (a refused business action is not an invalid session).
2. **Medium (X6, BR16): no CSP and no other security response header.** No file under `apps/web` sets
   `Content-Security-Policy`, `X-Content-Type-Options`, `Referrer-Policy`, or `frame-ancestors` (search of `apps/web/src`,
   `vite.config.ts`: no match). X6 says a BFF does not stop XSS, so CSP stays required (RFC 10017 §5.1.4). Today an XSS
   can call every server function with the victim cookie. Confidence: **[Pasti]** nothing is set; **[Kemungkinan Besar]**
   a later task (T22 to T27 or the deploy docs) owns the header. Rule: FS03, X6.
3. **Medium (BR4, AC19): `requirePermission` and `requireUserManagementAccess` still skip on the server.**
   `apps/web/src/features/auth/require-permission.ts:34` and `apps/web/src/features/user/user-access.ts:44` return at
   `if (isServer)`. The comment still says the shell is `ssr: false`. The shell now renders on the server and the
   per-request store holds the user, so the skip is no longer needed. A signed-in user without the key gets the server
   HTML of the restricted page (shell, page chrome, dehydrated `me`) and the redirect only after hydration. Data stays
   safe because the API checks the permission. The guard is UX only (BR4), so this is not a bypass. Confidence: **[Pasti]**.
   Rule: FS01.
4. **Medium (BR16): the store falls back to a process-wide instance on the server.** `apps/web/src/lib/store.ts:31`
   returns `browserStore` when `getRequest()` throws. On the server that store is shared by all requests. A write outside
   a request context (a lost async context, a module-level call) would put a user into a store that the next request
   reads. Today no code path is known to do this. Confidence: **[Menebak]** that a path exists; **[Pasti]** the fallback exists.
   Rule: FS02.
5. **Medium (AC19): data server functions set no `Cache-Control` on success.** `noStore` exists only in
   `auth.functions.ts`. `requireSessionMiddleware` (`session.middleware.ts`) adds `private, no-store` only to its 401.
   A `GET` server function (for example `meProfileFn`, `userListFn`) answers with user data and no cache header.
   A shared cache that keys on URL could store it. Confidence: **[Kemungkinan Besar]** (depends on the deployed cache layer).
   Rule: FS02, BR16.
6. **Medium (dev only, BR6/X2): the Vite and Nitro dev proxy forwards `/api/**` to the Go API port.**
   `apps/web/vite.config.ts:18` and the `devProxy` entry send every `/api/*` request to `localhost:3000`. This includes
   the new server routes `/api/files/avatar` and `/api/files/signature`. In dev the browser upload skips the BFF.
   `apps/web/.env.example` also keeps `VITE_API_URL` and `VITE_API_PREFIX`, which no code reads any more. Confidence:
   **[Pasti]** for the proxy entry; **[Kemungkinan Besar]** the avatar upload fails or reaches the API without the BFF in dev.
   Rule: FS05, X2.
7. **Low (availability, A1, BR12): the old session ID dies at once at rotation.** `session.server.ts:119` deletes the old
   key in `rotate`. A request that the browser sent before the new cookie arrived (notification polling during act-as
   start or end) carries the old ID and gets 401. `unwrapBff` then calls `onSessionEnded` and the tab signs out.
   Confidence: **[Kemungkinan Besar]** (a race, not shown by a test). Rule: FS02.
8. **Low (availability): a lock-wait timeout clears the cookie of a live session.** `session.server.ts:136` throws
   `SessionError(401)` when the refresh lock stays busy for 10 s. `session.middleware.ts:24` then clears the cookie, but the
   Redis session is still valid. The user must sign in again. Confidence: **[Pasti]** (code path); the event is rare.
9. **Low (config, BR3, BR7): two settings fail in a way that is easy to miss.** `app-env.ts:90` keeps `APP_ORIGIN` as typed
   (only the trailing slash is cut), so an uppercase host, a default port, or a path makes every POST fail with 403 (closed,
   safe). `TRUSTED_PROXY=false` behind a reverse proxy gives every user the proxy IP, so the API rate limit hits all users.
   `X-Client-IP` is not checked for IP syntax before it goes to the API. Confidence: **[Pasti]**.
10. **Low (data at rest, BR12): the Redis session holds the access and refresh tokens in plain JSON.** The key is the SHA-256 of
    the ID, so a key listing gives no cookie. A Redis read access gives live tokens. ADR 0033 §3 accepts this; the deploy
    needs Redis auth, a private network, and no persistence snapshot with open access. Confidence: **[Pasti]**.
11. **Verify after the Go API merge (not decidable on this track):**
    - X2/BR3: the API refuses a call without `X-BFF-Secret` (test in the `be` track).
    - BR7: the API reads `X-Client-IP` only after the secret check.
    - File routes: `file.type` is declared by the browser. The API must check the real image type (magic bytes) and size.
    - The act-as token and the own token expire as the contract says; the API enforces `ACT_AS_BLOCKED`.

## Checked, no finding

- **BR2, AC3:** no token reaches the browser. The only matches for `accessToken` and `refreshToken` are under `*.server.ts`
  and `auth-session.server.ts`. `localStorage` holds only the sidebar state and the column pinning (`use-column-pinning.ts`,
  `route.tsx`, `use-local-storage.ts`). No `sessionStorage`, no `document.cookie`. Login and `actAsMeFn` return a user, never a token.
- **BR12, AC14:** the ID is `randomBytes(32)` (256 bits). The key is a hash of the ID. `read` and `destroy` check a 64-hex format.
  `signIn` creates or rotates; act-as start, resume, end, and the act-as 401 rotate the ID (`session-call.server.ts:rotate`).
  The cookie is `__Host-hris_session`, `HttpOnly`, `Secure`, `Path=/`, `SameSite=Lax`, no `Domain`.
- **BR4, AC5:** all 15 server-function files use `requireSessionMiddleware`, except `loginFn` (public by design), `logoutFn`,
  and `shellSessionFn`; these read the cookie themselves. `loadShellSession` checks the session itself. The middleware throws
  401 before any API call. The two file routes call `resolveContext` before they read the body.
- **BR5, AC6, X1:** `start.ts` registers the CSRF middleware as `requestMiddleware`, so it covers server functions and server
  routes. `isCsrfAllowed` checks `Sec-Fetch-Site === same-origin`, then an exact `Origin`; no `Referer` fallback; a request with
  neither header is refused; only `GET`, `HEAD`, `OPTIONS` pass. The file routes repeat the check. No `GET` server function calls
  a mutating API verb.
- **BR6, AC7, X3:** `api.server.ts` takes only a key of `paths` (`API_PATH_METHODS`, typed one entry per contract path), checks the
  method, encodes path params, refuses `.`/`..`/empty, checks `url.origin === apiOrigin`, uses `redirect: "error"` and a 30 s timeout.
  `apiInput` keeps only `params`, `query`, and `body`, so the browser cannot choose `tokenKind` or `formData`.
- **BR7, X4:** `resolveClientIp` ignores `X-Forwarded-For` unless `TRUSTED_PROXY=true`, and then uses the last address.
- **BR16, AC18:** the `(application)` route `beforeLoad` runs `resolveShell` on the server and throws `redirect` before the shell
  renders. The `(application)` and `/login` routes set `Cache-Control: private, no-store` (`userDataHeaders`). File route answers carry it too.
- **X5:** `signOut` revokes the refresh family at the API, deletes the Redis key, and clears the cookie, also when the API call fails.
  After that the cookie ID has no key, so a replay gets 401.
- **Act-as flow:** start uses the own token and a GUID-checked target; the act-as token stays in Redis; status and targets use the
  own token; logout ends act-as first (best effort); a 401 for the act-as token drops only the act-as state and rotates the ID.
- **File routes:** CSRF, then session, then `Content-Length` (411 if missing, 413 if over the limit), then exactly one `file`
  field, size limit, and MIME allowlist; only `file` goes to the API.
- **Rendering and redirects (FS03, FS04):** no `dangerouslySetInnerHTML`, `eval`, or `new Function` in `apps/web/src`. The `next`
  check in `login-form.tsx:40` is unchanged. The two `window.location.assign` calls use fixed paths.
- **Env (FS05):** server values (`API_URL`, `BFF_SECRET` of 32 characters or more, `REDIS_URL`, `APP_ORIGIN`, `TRUSTED_PROXY`)
  have no `VITE_` prefix and live in `*.server.ts` or in code that the compiler removes from the client bundle. Error messages
  name the variable and print no value.
- **Dependencies:** the diff adds `@hris/contract` (workspace) and `ioredis` 5.11. `bun run check:audit` is not run in this launch.

## Remediation

Proposed fixes. Nothing is fixed in this launch (Outcome: checkpoint).

1. Add a per-call option, for example `keepSessionOn401: true`, to `callAsSession`. `meChangePasswordFn` sets it. For that call
   `settleFailure` returns the failure and does not delete the session. A test (RED first): a 401 for `/api/app/me/password` keeps the
   Redis key and the cookie. `unwrapBff` must also skip `onSessionEnded` for that call: carry a code such as `body.code` or a
   flag in `BffFailure`.
2. Set the headers in one place: a global response middleware in `start.ts` (or Nitro `routeRules`) with a CSP
   (`default-src 'self'`, `frame-ancestors 'none'`, `base-uri 'self'`, `form-action 'self'`, script nonce or hash as TanStack Start
   supports), `X-Content-Type-Options: nosniff`, `Referrer-Policy: strict-origin-when-cross-origin`. Add a header test
   (T29 names a CSP header check for X6). Ask the orchestrator if a later task owns this.
3. Remove the `isServer` return in `requirePermission` and `requireUserManagementAccess`. Keep the "no user yet" return. Update
   the comment. Test: on the server a user without the key gets the redirect before HTML.
4. In `store.ts`, when `isServer` and `requestOf()` is null, throw an error (or use a throwaway store that is never shared) and
   keep `browserStore` only when `typeof window !== "undefined"`. Check that the Vitest environments (jsdom) still pass.
5. Add `private, no-store` to the success path of `requireSessionMiddleware` through `setResponseHeader` (the `noStore` middleware
   of `auth.functions.ts` moves into `session.middleware.ts`). Test: a data server function answer has the header.
6. In `vite.config.ts` remove the `/api` proxy and the Nitro `devProxy` (the browser no longer calls the API). Remove `VITE_API_URL`
   and `VITE_API_PREFIX` from `.env.example`. Check that nothing reads them.
7. In `rotate`, keep the old key for a short grace time (for example `EXPIRE` 15 s, same data) instead of `DEL`, or make
   `unwrapBff` retry once after a 401 when the cookie changed. Pick the grace key: it is simple and the old ID is not guessable.
8. In the lock-wait timeout, throw a 503-style error that does not clear the cookie. `requireSessionMiddleware` clears the cookie
   only for "no session" and "rejected refresh".
9. In `readServerEnv`, store `new URL(value).origin` for `APP_ORIGIN` and `API_URL` and refuse a path. Check `X-Client-IP`
   with `node:net` `isIP`. Add a deploy note: `TRUSTED_PROXY=true` behind a proxy.
10. Deploy note in `docs/`: Redis needs a password, a private network, and no open snapshot. Owner: ARC / deploy docs.
11. Run the "verify after merge" items in the whole-branch CODE review of O7.

## Re-review:

Not done in this launch. The launch ends at the checkpoint and fixes nothing. The scan `bun run check:security` is not run:
the orchestrator runs it after the evidence commit and after the fixes. Verification of this review: `apps/web` gate exit 0 and
`test:ui` exit 0 (table above). Source commit reviewed: `4077066`.

Status: OPEN (11 findings, 0 fixed; PASS needs fixes of findings 1 to 9 or a recorded rejection with evidence)
