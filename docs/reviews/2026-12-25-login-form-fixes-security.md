# Security review: login form fixes (fe)

Branch: `bugfix/login-form-fixes`. Plan: `docs/plans/2026-12-25-login-form-fixes.md` (T1, T2). Reviewed range: `origin/staging..HEAD` for `apps/web/src` and `packages/shared/src` (commit `37d001d3`).
Reviewer: claude:claude-sonnet-5-5 (the worker that built the track; self-review). The CODE gate is a separate review by another model family.

Scope: apps/web, packages/shared
Skill: frontend-security-review
Findings: none
Remediation: none needed. The fix itself closes a leak: before it, a submit before hydration put the typed identifier and password in the URL, so into the history and the server access logs (issue #133). The user checks the old access logs and changes a found password; this is an operations step, not code.
Re-review: first review of the track. The scan `bun run check:security` is not run in this launch (CI only, user decision 2026-12-23, temporary deviation). The orchestrator or CI runs it.
Status: PASS

## What changed

- `RequestLoginSchema` refuses white space inside the identifier with a field message. It only adds a format check on the client. The API check and the generic 401 (BR43) are unchanged. The message names no account and does not show whether an account exists.
- `LoginForm` sets `method="post"` and keeps the submit button disabled until the page is ready (`useEffect`). `Form` takes an optional `method` prop and passes it to `<form>`.
- Test files and module docs changed. No route, server function, permission key, dependency, `VITE_*` value, or session code changed.

## Checklist result

- Authorization (FS01): no new screen and no new action. The API `RequirePerm` and the route guards are unchanged.
- Session, BFF, and CSRF (FS02, FS07, FS08): no change. No new request leaves the browser. A POST of the native form before hydration goes to the `/login` page route, which has no handler; it carries no session token and the CSRF middleware in `src/start.ts` still runs for every request. The disabled button also blocks the Enter key, so this case needs a script-less client that posts on purpose.
- Credential exposure: with `method="post"` the typed password and identifier never go in the URL, the history, the `Referer`, or the access log. This is the aim of the fix.
- Output (XSS): the new message is a constant string rendered as text. No `dangerouslySetInnerHTML`.
- Client trust: the new rule is a UX check only. The API still validates the request (FF05).
- Information leak: the new message reveals only that the typed text holds white space. It does not tell whether an account exists. The rate limit counts fewer useless requests.

Section result: PASS, no finding.
