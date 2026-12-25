# Security review: Data Master import review fixes (fe)

Branch: `bugfix/master-data-import-review-fixes`. Plan: `docs/plans/2026-12-24-master-data-import-review-fixes.md` (T8). Reviewed range: `origin/staging` (`6c0943cb`)`..HEAD` for `apps/web/src`.
Reviewer: claude:claude-sonnet-5-5 (the worker that built the track; self-review). The CODE gate is a separate review by another model family.

Scope: apps/web/src/features/settings/master-data/import, apps/web/src/test/settings/import
Skill: frontend-security-review
Findings: no must-fix, no should-fix, and no observation
Remediation: none needed.
Re-review: first review of the track. `bun run check:security` was not run in this launch (verification is CI only, user decision 2026-12-23, temporary deviation); CI runs it on the pushed branch.
Status: PASS

## What changed

`import.labels.ts` gains fixed Indonesian texts for the eight issue codes of the settings import. One new logic test file pins them. No route, server function, hook, permission, or dependency changed.

## Checklist result

### 1. Authorization (FS01)
No screen, route, guard, or `<Can>` changed. The API stays the authority.
Section result: PASS, no finding.

### 2. Session, BFF boundary, and env (FS02, FS05, FS07)
No session code, server function, BFF route, or env access in the changed files.
Section result: PASS, no finding.

### 3. Rendering untrusted content (FS03)
The texts are constants. The table fills `{max}` and `{first_row}` from the issue `params` with a text replace and renders the result as a React text node. The API never puts cell text in a param (platform BR26). No `dangerouslySetInnerHTML`.
Section result: PASS, no finding.

### 4. Errors (FS06)
The map only adds texts for known codes. An unknown code still shows the platform fallback text.
Section result: PASS, no finding.

### 5. Dependencies
No package added or changed. `bun run check:audit` is not required.
Section result: PASS, no finding.

## Coverage (owasp.md)
- Idempotency, race conditions, N+1: not found: checked that the change is a constant map and adds no request.
- A01 Access control: n/a: no guard changed.
- A03 Supply chain: n/a: no dependency change.
- A05 Injection: not found: checked the text-node rendering and the parameter fill.
- A08, A09, A10: n/a: no state, log, or error flow changed.

## Checked, no issue
- Rendering: fixed texts; no HTML sink.
- Boundary: no new request, route, or env value.

## Verification run in this launch
- `bun run --cwd apps/web test:logic src/test/settings/import`: exit 0 (7 files, 78 tests; the new file failed 10 of 10 before the fix).
- `bun run --cwd apps/web test:ui src/test/settings/import`: exit 0 (25 tests).
- `bun run --cwd apps/web typecheck:heap`: exit 0.
