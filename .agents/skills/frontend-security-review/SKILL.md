---
name: frontend-security-review
description: 'Security gate for apps/web (TanStack Start + PASETO Bearer) after the track tasks pass their Verification; its evidence scan runs after commit. Checks the three permission layers against the backend requirePerm, token storage (in-memory access token, httpOnly refresh cookie, no Web Storage), the jotai store on the server, the refresh and 401/429 contract, redirect safety for next, XSS and print HTML escaping, VITE_ env exposure, error leakage, client-trust and integrity (no owner, status, or totals as authority, idempotency_key lifecycle, no personal data in URLs), uploads and downloads, and bun audit; then writes the evidence file that check:security reads. Use when a frontend feature is done, when auth, tokens, redirects, guards, or env vars changed, or for "aman tidak?" about apps/web, "security review frontend", "cek XSS", "audit halaman", "double submit".'
---

# Frontend Security Review (Gate)

Gate position, tiers, team mode, and the evidence and scan loop:
`../backend-code-review/references/gate-protocol.md`.

Position in the flow: route + forms + UI + auth tasks, after each task passes its `Verification` →
**security review** → code review → verify (flow §3, `feature-execute` §4). Rules: FS01–FS12, FA02, FA07, FD03, FF05, FF07, FF08
(`../frontend-dev-flow/references/rules.md`).

The backend is the authorization boundary (`requirePerm` on every route, `backend-auth`). S01
exceptions: `../backend-dev-flow/references/rules/security.md` → S01 (their tests: `../backend-dev-flow/references/rules/testing.md` → T02). This
gate covers what exists only in the browser: the token and the session bootstrap, what the
page stores and renders, redirects, and what the client sends as an authority.

Three facts drive most findings:

- **The API is public to the browser.** Anyone with a valid token can call every `/api/app/*`
  route directly. Route guards, `<Can>`, hidden buttons, and the sidebar protect nothing.
- **Anything in the bundle or in Web Storage is readable.** Every `VITE_*` value ships to every
  visitor. Any XSS reads `localStorage`, `sessionStorage`, and non-httpOnly cookies.
- **Anything the browser sends can be forged.** Hidden inputs, disabled fields, totals in
  state, and the order of requests are under the user's control.

## Scope

Review the changed files plus the services, hooks, routes, and auth files they use. List them
first:

```bash
# --fetch updates the PR base ref first; a failed fetch or a missing ref stops the chain.
base=$(bun scripts/base-branch.ts --fetch --require) && git diff --name-only "$base"...HEAD -- apps/web/src
grep -rnE 'apiFetch|apiFetchBlob|requirePermission|<Can|localStorage|sessionStorage|navigate\(|window\.location|dangerouslySetInnerHTML|import\.meta\.env' \
  apps/web/src/features/<module> apps/web/src/app/\(application\)/<module>
```

For each mutation, read the whole chain: component → `useForm<X>` / `useAction<X>` →
`<feature>.service.ts` → the backend route (`validate(...)`, `requirePerm(...)`). On an `fe`
track worktree before the `be` merge, the route may not exist yet: check the service against the
planned route in `docs/modules/<module>/api.md` or the plan, and mark the route-side items
"verify after merge". The whole-branch CODE review after the merge (`orchestrator` O7, or
`feature-execute` §4 → Whole-branch CODE review) checks them against the real routes.

## Checklist

### 1. Authorization (FS01) — details in `frontend-auth` Checklist B

- [ ] Every new or changed screen that needs a permission has all three UI layers:
  - route `beforeLoad` with `requirePermission(context.store, PERMISSIONS.<module>.<key>)`;
  - `<Can perm={...}>` around every write control;
  - `perm:` on its `sidebar.config.ts` entry.

  A missing layer means read-only users see pages or buttons that always 403. The `me/` screen
  and the global lookup control are exceptions (`frontend-auth` Checklist B).
- [ ] Every permission key comes from `PERMISSIONS` (`@/shared/permissions`); no raw string.
- [ ] The matching backend route calls `requirePerm(...)` with the same key, also on sub-routes
      (preview, status, export). The S01 exceptions have no key (`backend-dev-flow/references/rules/security.md` → S01). The UI layers are not the boundary. Before the `be` merge,
      compare with the key in `api.md` or the plan and mark the item "verify after merge".
- [ ] No new super-admin logic inline: every bypass derives from `isSuperAdminAtom`.

### 2. Tokens and session (FS02, FA07)

- [ ] The access token lives only in `accessTokenAtom` (memory). The refresh token lives only
      in the httpOnly `REFRESH-TOKEN` cookie. Neither goes to `localStorage`,
      `sessionStorage`, a URL, a log, or a query key.
- [ ] Session survival after reload uses only `resolveAuthToken` (`auth.guard.ts`). No new
      persistence layer "for F5".
- [ ] `useLocalStorage` (`@/hooks/use-local-storage`) holds non-sensitive UI state only.
- [ ] Server code never writes a token or a user into `jotaiStore` (one instance per process).
      New guards follow the `if (!isServer)` pattern of `resolveAuthToken`.

### 3. Transport and auth errors (FS07, FS08, FD03)

- [ ] Every API call goes through a service and `apiFetch` / `apiFetchBlob` (FA02). No new
      `fetch` with its own `Authorization` header outside `auth.service.ts`.
- [ ] 401 → refresh once → retry once (`requestWithAuth`). No per-component refresh call, no
      loop.
- [ ] 429 from `/api/auth/refresh` is not an invalid session: no session clear, no silent
      logout (`api.ts`, `auth.guard.ts`, `/login?notice=rate_limited`).
- [ ] 403 `Account is not active` clears the session and goes to `/login?notice=inactive`; a
      permission 403 never logs the user out.
- [ ] The query client still skips retries for 401 / 403 / 429 (`@/lib/query`).
- [ ] No cookie-only authentication for `/api/app/*` without CSRF review (FS07).

### 4. Env and bundle (FS05)

- [ ] No secret in `import.meta.env.VITE_*`. Allowed public values are the ones in
      `apps/web/.env.example`. A new `VITE_*` value is public by design and is added there.
- [ ] Server-only values (`API_URL`) are read per call through `backendOrigin()`, never in
      client code.

### 5. Rendering untrusted content (FS03)

- [ ] No `dangerouslySetInnerHTML`. DOMPurify is not installed; adding HTML rendering needs a
      sanitizer with an allowlist in the same change.
- [ ] Print HTML builders (`*-print.ts`, `@/lib/utils/print-report`) pass every interpolated
      value through `escapeHtml`, including names, notes, and addresses typed by other users.
- [ ] `href` and `src` built from user data are checked for `http:` / `https:`. External links
      with `target="_blank"` have `rel="noopener noreferrer"`.
- [ ] No `eval`, `new Function`, or a string passed to `setTimeout`.

### 6. Redirects (FS04)

- [ ] Every `next` value and every redirect target from a search param passes the
      same-origin relative check from `login-form.tsx`:
      `next.startsWith("/") && !next.startsWith("//") && !next.startsWith("/login")`.
- [ ] No `window.location.assign(...)` or `navigate(...)` with an unchecked user value.

### 7. Errors (FS06)

- [ ] No component renders `error.stack`. Unknown errors show a generic Indonesian message.
- [ ] `console.*` calls do not print tokens, cookies, or full request or response bodies.
- [ ] Error toasts show `ApiClientError.message` (backend text) or a generic message, never an
      internal object dump.

### 8. Client trust and integrity (FF05, FS09, FS10, FS11, FS12)

- [ ] Form validation is UX only. Every mutation still handles its error response (FF05).
- [ ] No owner, role, permission, approval status, or computed total goes to the API as an
      authority. Browser totals are display only; the response is the saved value (FD09).
- [ ] Hidden inputs, `disabled` or `readOnly` fields, and hidden buttons protect nothing. A
      value the user may not change is not in the request body.
- [ ] Every mutation whose shared request schema has `idempotency_key` sends one: a new key per
      dialog open, a new key when the payload changes, a reset after success
      (`useFormFGStockAdjust`); while an outcome is uncertain the key stays (FS12). A key per click or per
      `mutate` call is a finding. Build the
      body from user input and fixed values only, never `new Date()` per render (L035).
- [ ] A disabled submit button is not double-submit protection. The backend check is.
- [ ] A write on the outcome layer (FS12) never sends a new key for a command whose first attempt may have
      committed: the form stays read-only while uncertain; a resend reuses the key and payload; only the listed
      post-replay codes unlock the form. The identity is read at each send, so a resend never goes out as
      another account (the backend scopes the key per actor). A refresh failure never shows as a failed save.
- [ ] Search params, path segments, and query keys hold ids, slugs, filters, sort, and paging
      only. No names, phone numbers, emails, or addresses in a URL (FS11).
- [ ] Destructive actions go through `ConfirmDialog` and an action hook (FF08). Posted or
      locked records offer no edit or delete control unless the backend allows it.

### 9. Uploads and downloads

- [ ] File inputs are hidden and triggered by a shadcn `Button` (DS-N03). The upload goes
      through a service with `formData`; the backend limits size and type.
- [ ] The file name from the client is never used as a path or a storage key in the browser.
- [ ] CSV exports come from a backend endpoint as a `Blob` (`apiFetchBlob` in a service, then
      `useActionTableReport` in `@/hooks/use-table-report-actions`). The backend owns the
      export permission and formula escaping. `exportToCSV` (`@/components/ui/table/export`)
      builds CSV in the browser with quote escaping only and no formula guard; no feature uses
      it today. A new use of it is a finding.

### 10. Dependencies

- [ ] New packages: `bun run check:audit` has no high or critical advisory. No package duplicates an
      existing one (UI kits, HTTP clients, date, state, form, or table libraries).

## Report format

```markdown
## Frontend Security Review — <feature or change>

Entry points reviewed: N
(list: route or component → hook → service → backend route + permission key)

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
- Authorization: guard + <Can> + sidebar perm for N screens; keys match the backend requirePerm
- Tokens: no Web Storage, no server-side store writes
- Integrity: no authority fields in requests; idempotency_key lifecycle; no personal data in URLs
- Rendering: no dangerouslySetInnerHTML; print builders escape values
```

If there are no findings, say so in one line and list what was checked.

## Evidence file (every run)

Write `docs/reviews/YYYY-MM-DD-<topic>-fe-security.md`. Then run the scan loop of
`../backend-code-review/references/gate-protocol.md` → Security evidence file and scan loop. The
CI job `SECURITY QUALITY` (`bun run check:security`) fails a change to `apps/web/src/` without it.
