# Security review: master data import error text (fe)

Branch: `bugfix/master-data-import-error-text`. Plan: `docs/plans/2026-12-24-master-data-import-error-text.md` (T1). Reviewed range: `origin/staging..HEAD` for `apps/web/src` (commit `8c55cdb8`).
Reviewer: claude:claude-sonnet-5-5 (the worker that built the track; self-review). The CODE gate is a separate review by another model family.

Scope: apps/web
Skill: frontend-security-review
Findings: none
Remediation: none needed.
Re-review: updated after CODE round 2 (commit `303aed88`): the size-only text for a 413 adds no new route, request, or HTML sink; the result is still PASS. Round 1 was commit `44913333`. First review of the track was commit `8c55cdb8`. The scan `bun run check:security` is not run in this launch (CI only, user decision 2026-12-23, temporary deviation). The orchestrator or CI runs it.
Status: PASS

## What changed

- The helper `importFileErrorText` returns a fixed Indonesian text from `IMPORT_FILE_ERROR_MESSAGES` when the API error code is one of four file codes. Otherwise it returns `undefined`. It never returns `error.message`.
- The final message of `importUploadErrorMessage` (the three Data Master screens) is always a constant: the rate limit text for 429, the helper text, the size-only text for a 413, or the generic text. It never shows `error.message`.
- The employee `importErrorMessage` uses the helper too. Its other branches are unchanged, so that caller can still return `error.message` for an unmapped code. The Data Master screens do not use that caller.
- Test files changed. No route, server function, permission key, dependency, `VITE_*` value, or session code changed.

## Checklist result

- Authorization (FS01): no new screen and no new action. `requirePermission` and the API `RequirePerm` are unchanged.
- Session and BFF (FS02, FS07, FS08): no change. No new request leaves the browser.
- Output (XSS): the result is always a constant string now. React renders it as text. No `dangerouslySetInnerHTML`.
- Client trust: the code comes from the API answer. The lookup uses `Object.hasOwn`, so a code such as `__proto__` or `toString` finds no entry. The helper returns `undefined`, and the Data Master function falls back to a constant text.
- Information leak: the change removes the English server detail from the screen. It adds no data.

Section result: PASS, no finding.
