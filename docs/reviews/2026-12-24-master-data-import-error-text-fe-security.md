# Security review: master data import error text (fe)

Branch: `bugfix/master-data-import-error-text`. Plan: `docs/plans/2026-12-24-master-data-import-error-text.md` (T1). Reviewed range: `origin/staging..HEAD` for `apps/web/src` (commit `8c55cdb8`).
Reviewer: claude:claude-sonnet-5-5 (the worker that built the track; self-review). The CODE gate is a separate review by another model family.

Scope: apps/web
Skill: frontend-security-review
Findings: none
Remediation: none needed.
Re-review: first review of the track. The scan `bun run check:security` is not run in this launch (CI only, user decision 2026-12-23, temporary deviation). The orchestrator or CI runs it.
Status: PASS

## What changed

- `importUploadErrorMessage` returns a fixed Indonesian text from `IMPORT_FILE_ERROR_MESSAGES` when the API error code is one of four file codes. Other errors keep the old result.
- One test file changed. No route, server function, permission key, dependency, `VITE_*` value, or session code changed.

## Checklist result

- Authorization (FS01): no new screen and no new action. `requirePermission` and the API `RequirePerm` are unchanged.
- Session and BFF (FS02, FS07, FS08): no change. No new request leaves the browser.
- Output (XSS): the result is a constant string or `error.message`, as before. React renders it as text. No `dangerouslySetInnerHTML`.
- Client trust: the code comes from the API answer. The lookup uses `Object.hasOwn`, so a code such as `__proto__` or `toString` finds no entry and falls back to `error.message`.
- Information leak: the change removes the English server detail from the screen. It adds no data.

Section result: PASS, no finding.
