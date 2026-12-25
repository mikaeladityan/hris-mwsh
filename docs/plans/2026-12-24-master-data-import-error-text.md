# Plan: master data import error text

Date: 2026-12-24 · Branch: `bugfix/master-data-import-error-text` (flow §2.0) · Tier: Bug · Job: bugfix
Modules: [settings](../modules/settings/README.md), [organization](../modules/organization/README.md), [rbac](../modules/rbac/README.md)

## Brief

- Goal: Data Master import screens show Indonesian text for every upload error.
- Current behavior: an upload error with `IMPORT_FILE_INVALID`, `IMPORT_HEADER_INVALID`, `IMPORT_FILE_TOO_LARGE`, or `IMPORT_ROW_LIMIT` shows the Indonesian text of `IMPORT_FILE_ERROR_MESSAGES`. A 413 without a file code shows `IMPORT_UPLOAD_SIZE_MESSAGE` (size only). Another answer shows `IMPORT_UPLOAD_FAILED_MESSAGE`.
- Symptom (fixed): the screens showed the English API message of the four file codes of `csvimport`.
- Non-goals: the execute error text, the issue codes, and the API messages.

## Design

Symptom: the upload step of the contract type, master data, and RBAC import screens shows the API message of a file error. That message is English.
Trigger: upload a file with a wrong header, a size over the limit, a bad encoding, or too many rows.
Expected result: the shared map `IMPORT_FILE_ERROR_MESSAGES` (PRD row 74; user decision 2026-12-24, employee import adoption, Q3). The employee screen already uses it (`apps/web/src/features/employee/import/use.import-form.ts:36`).
Root cause: `importUploadErrorMessage` handles only status 429 and returns `error.message` for every other status (`apps/web/src/components/import/import-error-messages.ts:31-33`). The three pages call it (`master-data-import-page.tsx:58`, `contract-type-import-page.tsx:56`, `rbac-import-page.tsx:53`). A test pins the old behavior (`import-page-parts.test.tsx:71`).
Fix: `importFileErrorText(error)` (new, shared) returns the map text for the four codes with `Object.hasOwn`. `importUploadErrorMessage` uses it after the 429 check, then maps a 413 without a file code to the size-only text `IMPORT_UPLOAD_SIZE_MESSAGE`, then returns `IMPORT_UPLOAD_FAILED_MESSAGE`. The employee `importErrorMessage` uses the same helper. No new map and no page change.
Review round 1 (F2): other answers of the three upload endpoints can carry an English message: 500 `Internal Server Error` (`apps/api/internal/platform/httpx/errors.go:113`), 403 `Permission required: <key>` (`middleware/perm.go:19`), 401 `Invalid or expired access token` (`middleware/guard.go:102`), 403 `Account is not active` (`middleware/guard.go:277`). So an unknown code shows the generic text (DS-W09). Messages that are Indonesian today (`Daftar tidak ditemukan`, `import_columns.go:95`; the body limit `Ukuran berkas impor melebihi batas`, `settings/routes.go:120`; the BFF refusals, `import-file-route.server.ts:48-82`) change as follows.
- 413 `PAYLOAD_TOO_LARGE` and `FILE_TOO_LARGE` (body limit, BFF) refuse by the byte size only. They show the size-only text, not the text of `IMPORT_FILE_TOO_LARGE`, which names 100 columns and 4,096 bytes per cell (round 2, F5, DS-W03). `IMPORT_FILE_TOO_LARGE` and `IMPORT_ROW_LIMIT` keep their own texts.
- 400 `UNSUPPORTED_FILE_TYPE` (`import-file-route.server.ts:82`) and 404 `NOT_FOUND` (`import_columns.go:95`) now show the generic upload message `IMPORT_UPLOAD_FAILED_MESSAGE`. Their Indonesian API message is no longer shown (round 2, F6). A refused permission is a guard case, not an upload case.
The shared file `import-error-messages.ts` and its test were approved by the user at the Plan stop.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | fe | FE | logic | `apps/web/src/components/import/import-error-messages.ts`, `apps/web/src/features/employee/import/use.import-form.ts`, `apps/web/src/test/components/import/import-error-messages.test.ts`, `apps/web/src/test/components/import/import-page-parts.test.tsx` | `frontend-testing`, `frontend-design` (wording only) | `bun run --cwd apps/web test:logic src/test/components/import/import-error-messages.test.ts` (fails first) | – |
| T2 | fe | FE | docs | `docs/reviews/2026-12-24-master-data-import-error-text-fe-security.md`, `docs/prd/README.md` (row 74) | `frontend-security-review` | `bun run --cwd apps/web typecheck:heap` | T1 |

## Execution Context

- Plan approved: user, 2026-12-24 (Plan stop, flow §5; also the edit of the two shared files and the stale doc comment)
- Execution mode: 1 (after the Plan stop; flow §5)
- Transport: inline
- Main executor: claude:claude-sonnet-5-5 (user answer 2026-12-24)
- Code reviewer: cli codex gpt-6.2-astra high (run by the orchestrator)
- Review cap: 5
- Finish: stop before push (the orchestrator pushes and opens the draft PR)
- Team mode: solo
- Positions: SA=solo; ARC=solo; BE=n/a; FE=solo; QA=solo

## Ledger

Format: `docs/ai-development-flow.md` §7.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| T1 RED | T1 | claude:claude-sonnet-5-5 | 542873e4 → 542873e4 (uncommitted test) | `bun run --cwd apps/web test:ui src/test/components/import/import-page-parts.test.tsx` | 1 | 4 failed (one per file code), 17 passed |
| T1 GREEN | T1 | claude:claude-sonnet-5-5 | 542873e4 → 8c55cdb8 | same command | 0 | 21 passed |
| T1 typecheck | T1 | claude:claude-sonnet-5-5 | 8c55cdb8 | `bun run --cwd apps/web typecheck:heap` | 0 | no output |
| T1 greps | T1 | claude:claude-sonnet-5-5 | 8c55cdb8 | `bun .agents/skills/frontend-verify/scripts/verify-greps.ts --include-ui` | 0 | no hit |
| self-review FE | T1, T2 | claude:claude-sonnet-5-5 | 8c55cdb8 | `docs/reviews/2026-12-24-master-data-import-error-text-fe-security.md` | – | Status: PASS, no finding |
| CODE r1 fix | T1 | claude:claude-sonnet-5-5 | 1341929a → 44913333 | `bun run --cwd apps/web test:logic src/test/components/import/import-error-messages.test.ts src/test/employee/import/use.import-form.test.tsx` | 0 | 38 passed |
| CODE r1 fix | T1 | claude:claude-sonnet-5-5 | 44913333 | `bun run --cwd apps/web test:ui src/test/components/import/import-page-parts.test.tsx src/test/employee/import` | 0 | 135 passed |
| CODE r1 fix | T1 | claude:claude-sonnet-5-5 | 44913333 | `bun run --cwd apps/web typecheck:heap` | 0 | no output |
| CODE r2 fix | T1 | claude:claude-sonnet-5-5 | 4db16580 → 303aed88 | `bun run --cwd apps/web test:logic src/test/components/import/import-error-messages.test.ts` | 0 | 20 passed |
| CODE r2 fix | T1 | claude:claude-sonnet-5-5 | 303aed88 | `bun run --cwd apps/web typecheck:heap` | 0 | no output |
| CODE r1 | T1, T2 | cli codex gpt-6.2-astra high | 1341929a | `codex exec -s read-only` | – | REVISE: F1, F2 medium; F3, F4 low. `docs/reviews/2026-12-24-master-data-import-error-text-code-r1.md` |
| CODE r2 | T1, T2 | cli codex gpt-6.2-astra high | 4db16580 | `codex exec -s read-only` | – | REVISE: F5 medium; F6, F7 low. `docs/reviews/2026-12-24-master-data-import-error-text-code-r2.md` |
| CODE r3 | T1, T2 | cli codex gpt-6.2-astra high | 27c11865 | `codex exec -s read-only` | – | APPROVED; F8 low open, accepted. `docs/reviews/2026-12-24-master-data-import-error-text-code-r3.md` |

## Record

Bug: Data Master import screens (master data, contract type, RBAC) show the English API message for `IMPORT_FILE_INVALID`, `IMPORT_HEADER_INVALID`, `IMPORT_FILE_TOO_LARGE`, and `IMPORT_ROW_LIMIT`.
Root cause: `importUploadErrorMessage` returned `error.message` for every status except 429 — evidence: `apps/web/src/components/import/import-error-messages.ts:31-33` before the fix; test `import-page-parts.test.tsx` pinned that behavior.
Fix: `importUploadErrorMessage` returns the `IMPORT_FILE_ERROR_MESSAGES` text for the four codes; the stale doc comment is corrected (8c55cdb8). Review round 1: the real status per code (400 or 413), the 413 mapping, the generic text for other answers, and the shared helper `importFileErrorText` (44913333).
Test: `importUploadErrorMessage (Data Master import screens) › shows the Indonesian text, not the English API message, for <code> with status <status>` (four cases, real status pairs) — failed before, passes after. Also the 413, English 500/403/401, and unknown-code cases, and `importFileErrorText`, in `import-error-messages.test.ts`.
Verification: CI only (user decision 2026-12-23, temporary deviation). Targeted checks run: `import-error-messages.test.ts` and `use.import-form.test.tsx` (38 passed), `test:ui` of `import-page-parts.test.tsx` and `src/test/employee/import` (135 passed), `typecheck:heap` (exit 0). After round 2: `import-error-messages.test.ts` (20 passed) and `typecheck:heap` (exit 0). Branch checks after the code review loop are in the final worker report.
Security: none — checked: client-side text mapping only, `Object.hasOwn` lookup, no new route, request, or HTML sink (`docs/reviews/2026-12-24-master-data-import-error-text-fe-security.md`).
Review: round 1 REVISE (F1 to F4, fixed in 44913333 and 4db16580); round 2 REVISE (F5 to F7, fixed in 303aed88 and the doc commit that follows); round 3 APPROVED on `27c11865` (cli codex gpt-6.2-astra, effort high, run by the orchestrator). Open low: F8, `import-error-messages.test.ts:50` asserts `not.toContain("byte")`, broader than F5 needs. Accepted low risk; the loop ended at the first APPROVED. Records: `docs/reviews/2026-12-24-master-data-import-error-text-code-r1.md`, `-code-r2.md`, `-code-r3.md`.
Related risks: the old English text still exists in historical design records (`docs/modules/employee/README.md`); they stay as records.

QA report: n/a — Bug tier; no QA position job in solo mode.

Lessons: none — a one-step gap left on purpose by the employee import decision (Q3), now closed.
