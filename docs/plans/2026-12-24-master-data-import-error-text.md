# Plan: master data import error text

Date: 2026-12-24 · Branch: `bugfix/master-data-import-error-text` (flow §2.0) · Tier: Bug · Job: bugfix
Modules: [settings](../modules/settings/README.md), [organization](../modules/organization/README.md), [rbac](../modules/rbac/README.md)

## Brief

- Goal: Data Master import screens show the English server text for the four file codes of `csvimport`.
- Expected result: each upload error with `IMPORT_FILE_INVALID`, `IMPORT_HEADER_INVALID`, `IMPORT_FILE_TOO_LARGE`, or `IMPORT_ROW_LIMIT` shows the Indonesian text of `IMPORT_FILE_ERROR_MESSAGES`.
- Non-goals: the execute error text, the issue codes, the API messages, and the employee import screen.

## Design

Symptom: the upload step of the contract type, master data, and RBAC import screens shows the API message of a file error. That message is English.
Trigger: upload a file with a wrong header, a size over the limit, a bad encoding, or too many rows.
Expected result: the shared map `IMPORT_FILE_ERROR_MESSAGES` (PRD row 74; user decision 2026-12-24, employee import adoption, Q3). The employee screen already uses it (`apps/web/src/features/employee/import/use.import-form.ts:36`).
Root cause: `importUploadErrorMessage` handles only status 429 and returns `error.message` for every other status (`apps/web/src/components/import/import-error-messages.ts:31-33`). The three pages call it (`master-data-import-page.tsx:58`, `contract-type-import-page.tsx:56`, `rbac-import-page.tsx:53`). A test pins the old behavior (`import-page-parts.test.tsx:71`).
Fix: in `importUploadErrorMessage`, return the map text when `apiErrorCode(error)` is one of the four codes. Use `Object.hasOwn`, as the employee hook does. No new map and no page change.
The shared file `import-error-messages.ts` and its test need the orchestrator's approval before the edit.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | fe | FE | logic | `apps/web/src/components/import/import-error-messages.ts`, `apps/web/src/test/components/import/import-page-parts.test.tsx` | `frontend-testing`, `frontend-design` (wording only) | `bun run --cwd apps/web test:logic src/test/components/import/import-page-parts.test.tsx` (fails first) | – |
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

## Record

Bug: Data Master import screens (master data, contract type, RBAC) show the English API message for `IMPORT_FILE_INVALID`, `IMPORT_HEADER_INVALID`, `IMPORT_FILE_TOO_LARGE`, and `IMPORT_ROW_LIMIT`.
Root cause: `importUploadErrorMessage` returned `error.message` for every status except 429 — evidence: `apps/web/src/components/import/import-error-messages.ts:31-33` before the fix; test `import-page-parts.test.tsx` pinned that behavior.
Fix: `importUploadErrorMessage` returns the `IMPORT_FILE_ERROR_MESSAGES` text for the four codes; the stale doc comment is corrected (8c55cdb8).
Test: `importUploadErrorMessage › shows the Indonesian text, not the English server message, for <code>` (four cases) — failed before, passes after.
Verification: CI only (user decision 2026-12-23, temporary deviation). Targeted checks run: the test file above (21 passed), `typecheck:heap` (exit 0), `verify-greps` (no hit).
Security: none — checked: client-side text mapping only, `Object.hasOwn` lookup, no new route, request, or HTML sink (`docs/reviews/2026-12-24-master-data-import-error-text-fe-security.md`).
Review: pending — CODE review by cli codex gpt-6.2-astra, run by the orchestrator.
Related risks: the old English text still exists in historical design records (`docs/modules/employee/README.md`); they stay as records.

QA report: n/a — Bug tier; no QA position job in solo mode.

Lessons: none — a one-step gap left on purpose by the employee import decision (Q3), now closed.
