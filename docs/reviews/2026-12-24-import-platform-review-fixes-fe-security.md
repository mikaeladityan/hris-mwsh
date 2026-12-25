# Security review: import platform review fixes (fe)

Branch: `bugfix/import-platform-review-fixes`. Plan: `docs/plans/2026-12-24-import-platform-review-fixes.md` (T8, T9, T11). Reviewed range: `origin/staging..HEAD` for `apps/web/src` (commits `36ae6929` T8, `15e9b4be` T9, `8e88d702` T11).
Reviewer: claude:claude-sonnet-5-5 (the worker that built the track; self-review). The CODE gate is a separate review by another model family.

Scope: apps/web/src/lib/import-file-route.server.ts, apps/web/src/components/import
Skill: frontend-security-review
Findings: no must-fix and no should-fix finding
Remediation: none needed.
Re-review: first review of the track. The scan `bun run check:security` is not run in this launch (CI only, user decision 2026-12-23, temporary deviation); CI runs it on the pushed branch.
Status: PASS

## What changed

- `handleCsvUpload` accepts a file only when its name ends in `.csv` (case-insensitive). A CSV media type on another name no longer passes (T8).
- A refused text field answers 400 with the code `IMPORT_FILE_INVALID` (T8).
- `ImportProgress` shows "Memproses {total} baris." and the percent; it no longer derives a row count from the percent (T9).
- `CsvUploadPanel` takes an optional `rules.maxRows`; without it the hint shows no row number (T11).
- No new route, no new server function, no new permission key, no dependency, no `VITE_*` value. Two calendar tests and two docs lines that read the old progress text follow the change.

## Checklist result

- **Authorization (FS01):** no screen or guard changed. The API stays the authority (`RequirePerm`).
- **Session and tokens (FS02):** no change. The route still resolves the session before the API call.
- **BFF boundary (FS07, FS08):** the route is stricter, not looser. The order of checks is unchanged: CSRF, session, declared length (411 and 413 before the body is read; test asserts `request.bodyUsed === false`), body, fields, file count, file size, file name, then one call to the API.
- **Rendering (FS03):** the new texts are React text nodes from constants and a formatted number. No `dangerouslySetInnerHTML`.
- **Errors (FS06):** the new refusal code is a fixed string. No stack, no API text added.
- **Client trust (FF05):** the `.csv` name check is UX plus a first filter; the API validates the file content (NUL byte, UTF-8, header) and stays the authority.
- **Env and bundle (FS05):** no `import.meta.env` or `process.env` use added; `import-file-route.server.ts` stays server only.
- **Dependencies:** none changed.

## Coverage (owasp.md)

- Idempotency: n/a: no request shape changed.
- Race conditions: n/a: no shared state added.
- N+1: n/a.
- A01 Access control / API1: not found: no guard change.
- A02 Misconfiguration: not found: no header or env change.
- A03 Supply chain: n/a.
- A04 Cryptography: n/a.
- A05 Injection: not found: checked the new texts (text nodes only).
- A06 Insecure design: not found: checked that the name check does not replace the API check.
- A07 Authentication: not found: session check order unchanged.
- A08 Data integrity: not found: the refusal of undeclared, repeated, and over-long fields is unchanged except for its code.
- A09 Logging: n/a.
- A10 Exceptional conditions: not found: checked 400, 411, and 413 paths in the tests.
- API3 to API10: n/a: no endpoint or contract change.

## Verification run in this launch

- `bun run --cwd apps/web test:logic src/test/lib/import-file-route.test.ts src/test/lib/import-status-poll.test.ts`: exit 0 (42 tests).
- `bun run --cwd apps/web test:logic src/test/schedule/import src/test/calendar/entry-import`: exit 0 (109 tests).
- `bun run --cwd apps/web test:ui src/test/components/import`: exit 0 (92 tests); with the two calendar UI tests: exit 0 (134 tests).
- `bun run --cwd apps/web typecheck:heap`: exit 0.
