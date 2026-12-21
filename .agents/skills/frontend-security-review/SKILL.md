---
name: frontend-security-review
description: 'Frontend security gate for apps/web (BFF): permission layers, session cookie, CSRF middleware, CSP nonce, server functions, redirects, XSS, VITE_ env, client trust, uploads, and the evidence file for check:security. Use when a frontend track passes, or auth or env changed; "security review frontend", "cek XSS".'
---

# Frontend Security Review (Gate)

Gate position, tiers, team mode, and the evidence and scan loop:
`../backend-code-review/references/gate-protocol.md`.

Position in the flow: route + forms + UI + auth tasks, after each task passes its `Verification` →
**security review** → code review → verify (flow §3, `feature-execute` §4). Rules: FS01–FS12, FA02, FA07, FD03, FF05, FF07, FF08
(`../frontend-dev-flow/references/rules.md`).

The Go API is the authorization boundary (`RequirePerm` on every route, `backend-auth`). The S01
exception is the self-service group `me/`
(`../backend-dev-flow/references/rules/security.md` → S01). This gate covers the BFF and the browser:
the session cookie, the server functions, the request middleware, what the page stores and renders,
redirects, and what the client sends as an authority.

Four facts drive most findings:

- **The BFF is the only caller of the Go API** (`docs/architecture/0033-bff-session.md`). A server
  function is a public URL: anyone with a cookie, or a forged request, can POST to it. Route guards,
  `<Can>`, hidden buttons, and the sidebar protect nothing.
- **Anything in the bundle or in Web Storage is readable.** Every `VITE_*` value ships to every
  visitor. Any XSS reads `localStorage` and `sessionStorage`, and acts through the BFF in the user's name.
- **Anything the browser sends can be forged.** Hidden inputs, disabled fields, totals in
  state, and the order of requests are under the user's control.
- **A cookie is sent by the browser on its own.** CSRF protection and the cookie flags are the
  defense. A BFF does not stop XSS: the CSP stays required.

## Scope

Review the changed files plus the services, server functions, hooks, routes, and auth files they use.
List them first:

```bash
# --fetch updates the PR base ref first; a failed fetch or a missing ref stops the chain.
base=$(bun scripts/base-branch.ts --fetch --require) && git diff --name-only "$base"...HEAD -- apps/web/src
grep -rnE 'createServerFn|requireSessionMiddleware|bffCall|requirePermission|<Can|localStorage|sessionStorage|navigate\(|window\.location|dangerouslySetInnerHTML|import\.meta\.env|process\.env' \
  apps/web/src/features/<module> apps/web/src/app/\(application\)/<module>
```

For each mutation, read the whole chain: component → `useForm<X>` / `useAction<X>` →
`<feature>.service.ts` → `<feature>.functions.ts` → the Go route (`Validate`, `RequirePerm`). On an `fe`
track worktree before the `be` merge, the route may not exist yet: check the server function against the
operation in `packages/contract/openapi/` and the plan, and mark the route-side items
"verify after merge". The whole-branch CODE review after the merge (`orchestrator` O7, or
`feature-execute` §4 → Whole-branch CODE review) checks them against the real routes.

## Checklist

### 1. Authorization (FS01) — details in `frontend-auth` Checklist B

- [ ] Every new or changed screen that needs a permission has all three UI layers:
  - route `beforeLoad` with `requirePermission(context.store, PERMISSIONS.<module>.<key>)`;
  - `<Can perm={...}>` around every write control;
  - `perm:` on its `sidebar.config.ts` entry.

  A missing layer means read-only users see pages or buttons that always 403. The `me/` screen
  is the exception (`frontend-auth` Checklist B).
- [ ] Every permission key comes from `PERMISSIONS` (`@/shared/permissions`); no raw string.
- [ ] The matching Go route calls `RequirePerm(...)` with the same key, also on sub-routes
      (preview, status, export). The S01 exception has no key. The UI layers are not the boundary. Before the `be` merge,
      compare with the contract or the plan and mark the item "verify after merge".
- [ ] No new super-admin logic inline: every bypass derives from `isSuperAdminAtom`.

### 2. Session, cookie, and tokens (FS02, FA07)

- [ ] No access, refresh, or act-as token reaches browser code: not in an atom, a query key or cache,
      `localStorage`, `sessionStorage`, a URL, a log, or a server function result.
- [ ] The only cookie that carries the session is `__Host-hris_session`, set only by
      `SESSION_COOKIE_OPTIONS` (`apps/web/src/lib/session.server.ts`): `Secure`, `HttpOnly`, `Path=/`, no `Domain`,
      `SameSite=Lax`. No new cookie holds session data. No code sets the session cookie by another path.
- [ ] The session ID is 256 bits from a CSPRNG. Redis holds only the SHA-256 hash of it as the key.
- [ ] Sign-in, act-as start, and act-as end create a new session ID and delete the old key.
- [ ] Logout order: the API revokes the refresh family, then the BFF deletes the key and clears the cookie,
      also when the API call fails. The warning log names the account ID and no token.
- [ ] `useLocalStorage` (`@/hooks/use-local-storage`) holds non-sensitive UI state only.
- [ ] The server never writes request or user data into module-level state. `jotaiStore` is per request on the
      server (FA07).

### 3. BFF boundary and request middleware (FS07, FS08, FD03)

- [ ] CSRF: `apps/web/src/start.ts` lists `createCsrfMiddleware` in `requestMiddleware`, with the options of
      `csrfMiddlewareOptions` (`apps/web/src/lib/csrf.ts`). The check reads `Sec-Fetch-Site`, then an exact `Origin`,
      and refuses a request with neither. No `Referer` fallback. `apps/web/src/test/lib/start.wiring.test.ts` passes.
- [ ] A state-changing server function uses `method: "POST"`. A `GET` server function only reads.
- [ ] CSP: `securityHeaders` in `start.ts` sets `Content-Security-Policy`, `X-Content-Type-Options`, and
      `Referrer-Policy` on every answer (pages, server functions, server routes), also on a refused request.
      Production `script-src` is `'self'` and the nonce of the request: no `'unsafe-inline'`, no `'unsafe-eval'`.
      A change to `apps/web/src/lib/csp.ts` keeps `apps/web/src/test/lib/csp.test.ts` green.
- [ ] Every server function lists `requireSessionMiddleware`, except the ones that create or read the session
      by themselves (`loginFn`, `logoutFn`, `shellSessionFn` in `auth.functions.ts`).
- [ ] Every call to the API goes through `bffCall` / `createApiClient` (`apps/web/src/lib/api.server.ts`) with a
      path that is a key of the contract. No `fetch` to the API in a server function, a server route, or a loader.
      No generic proxy route that forwards a path from the request.
- [ ] No API response header reaches the browser. A server function returns only the typed result. A server route
      builds its own `Response` and its own headers.
- [ ] A server function takes input only through `apiInput` or a Zod form schema. The browser cannot set the token
      kind, the client IP, or another call option.
- [ ] `TRUSTED_PROXY` is `true` only behind a reverse proxy that sets `X-Forwarded-For`. With `false`, the BFF
      ignores that header (`resolveClientIp`). A wrong value either lets a browser choose its IP or gives every user the
      proxy IP, so the API rate limit hits all users.
- [ ] `API_URL` points to the Go API bind address (`127.0.0.1` in production). The API is not reachable from the browser.
- [ ] A 403 `Account is not active` ends the session and goes to `/login?notice=inactive`; a permission 403
      never logs the user out. A 429 is never a logout.
- [ ] The query client still skips retries for 401 / 403 / 429 (`@/lib/query`).

### 4. Env and bundle (FS05)

- [ ] No secret in `import.meta.env.VITE_*`. The BFF secret (`BFF_SECRET`), `REDIS_URL`, `API_URL`, `APP_ORIGIN`,
      and `TRUSTED_PROXY` have no `VITE_` prefix and are read only in `.server.ts` files through `serverEnv()`.
- [ ] Allowed public values are the ones in `apps/web/.env.example`. A new `VITE_*` value is public by design and is
      added there. `readServerEnv` (`apps/web/src/lib/app-env.ts`) still checks `BFF_SECRET` length (32 or more) and
      the origin format.
- [ ] A file named `*.server.ts` is not imported by client code. `process.env` appears only in server code.

### 5. Rendering untrusted content (FS03)

- [ ] No `dangerouslySetInnerHTML`. DOMPurify is not installed; adding HTML rendering needs a
      sanitizer with an allowlist in the same change.
- [ ] Print HTML builders (`*-print.ts`, `@/lib/utils/print-report`) pass every interpolated
      value through `escapeHtml`, including names, notes, and addresses typed by other users.
- [ ] `href` and `src` built from user data are checked for `http:` / `https:`. External links
      with `target="_blank"` have `rel="noopener noreferrer"`.
- [ ] No `eval`, `new Function`, or a string passed to `setTimeout`. No new inline script: the CSP blocks it.

### 6. Redirects (FS04)

- [ ] Every `next` value and every redirect target from a search param passes the
      same-origin relative check from `login-form.tsx`:
      `next.startsWith("/") && !next.startsWith("//") && !next.startsWith("/login")`.
- [ ] No `window.location.assign(...)` or `navigate(...)` with an unchecked user value.

### 7. Errors (FS06)

- [ ] No component renders `error.stack`. Unknown errors show a generic Indonesian message.
- [ ] `console.*` calls do not print tokens, cookies, session IDs, or full request or response bodies.
- [ ] Error toasts show `ApiClientError.message` (API text) or a generic message, never an
      internal object dump.

### 8. Client trust and integrity (FF05, FS09, FS10, FS11, FS12)

- [ ] Form validation is UX only. Every mutation still handles its error response (FF05).
- [ ] No owner, role, permission, approval status, or computed total goes to the API as an
      authority. Browser totals are display only; the response is the saved value (FD09).
- [ ] Hidden inputs, `disabled` or `readOnly` fields, and hidden buttons protect nothing. A
      value the user may not change is not in the request body.
- [ ] Every mutation whose contract request has `idempotency_key` sends one: a new key per
      dialog open, a new key when the payload changes, a reset after success
      (`frontend-api-client/references/client.md` → Idempotency key); while an outcome is uncertain the key stays (FS12). A key per click or per
      `mutate` call is a finding. Build the
      body from user input and fixed values only, never `new Date()` per render (L035).
- [ ] A disabled submit button is not double-submit protection. The Go API check is.
- [ ] A write on the outcome layer (FS12) never sends a new key for a command whose first attempt may have
      committed: the form stays read-only while uncertain; a resend reuses the key and payload; only the listed
      post-replay codes unlock the form. The identity is read at each send, so a resend never goes out as
      another account (the API scopes the key per actor). A refresh failure never shows as a failed save.
- [ ] Search params, path segments, and query keys hold ids, slugs, filters, sort, and paging
      only. No names, phone numbers, emails, or addresses in a URL (FS11).
- [ ] Destructive actions go through `ConfirmDialog` and an action hook (FF08). Posted or
      locked records offer no edit or delete control unless the API allows it.

### 9. Uploads and downloads

- [ ] File inputs are hidden and triggered by a shadcn `Button` (DS-N03). The upload goes
      through `postFile` to one server route under `apps/web/src/app/api/files/`. The route checks CSRF, the session,
      the body size, the file size, and the image type before it calls the API (`handleFileUpload`).
- [ ] The file name from the client is never used as a path or a storage key in the browser.
- [ ] CSV exports come from an API endpoint through a server function (`useActionTableReport` in
      `@/hooks/use-table-report-actions`). The API owns the export permission and formula escaping.
      `exportToCSV` (`@/components/ui/table/export`) builds CSV in the browser with quote escaping only and no
      formula guard; no feature uses it today. A new use of it is a finding.

### 10. Dependencies

- [ ] New packages: `bun run check:audit` has no high or critical advisory. No package duplicates an
      existing one (UI kits, HTTP clients, date, state, form, or table libraries).

## Report format

```markdown
## Frontend Security Review — <feature or change>

Entry points reviewed: N
(list: route or component → hook → service → server function → Go route + permission key)

### 🔴 Must fix
1. **<file>:<line> — <issue> (FS01)**
   Risk: <what an attacker or another user can do>. Fix: <specific change>.

### 🟡 Should fix
1. ...

### Coverage (owasp.md)
<the report block from `../backend-dev-flow/references/rules/owasp.md`, every line filled.
For the frontend: under Idempotency and Race conditions, report double submit (one
`idempotency_key` per dialog open, FS10; a disabled button alone is not the guard) and the lost-answer
path (the uncertain state keeps the key and payload, FS12); under N+1,
report HTTP N+1 (no API call per row or in a loop, FD06; exact call assertions, FQ07)>

### ✅ Checked, no issue
- Authorization: guard + <Can> + sidebar perm for N screens; keys match the Go RequirePerm
- Session: no token in the browser; cookie flags; CSRF and CSP wiring; server functions list the session middleware
- Integrity: no authority fields in requests; idempotency_key lifecycle; no personal data in URLs
- Rendering: no dangerouslySetInnerHTML; print builders escape values
```

If there are no findings, say so in one line and list what was checked.

## Evidence file (every run)

Write `docs/reviews/YYYY-MM-DD-<topic>-fe-security.md`. Then run the scan loop of
`../backend-code-review/references/gate-protocol.md` → Security evidence file and scan loop. The
CI job `SECURITY QUALITY` (`bun run check:security`) fails a change to `apps/web/src/` without it.
The scan rules FSEC001–FSEC004 of `scripts/check-security-quality.ts` cover Web Storage tokens, raw HTML,
`VITE_` secrets, and unchecked redirects. They do not cover the BFF items of section 2 and section 3; review those by hand.
