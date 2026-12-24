# Plan: Employee import term mismatch

Date: 2026-12-24 · Branch: `bugfix/employee-import-term-mismatch` (flow §2.0) · Tier: Bug · Job: bugfix
Modules: [employee](../modules/employee/README.md)

## Brief

- Goal: Step 2 of the employee import shows "Mode Kerja: Pola kerja tidak ditemukan". The column and its message use two terms.
- Expected result: The column label and every import text for `work_arrangement` use one term.
- Non-goals: API message text, other features. History: the first draft also listed the `packages/shared` schema messages as a non-goal; the user moved them into the scope at the Plan stop (see Design).

## Design

- Symptom: the column label `work_arrangement` is "Mode Kerja" (`import.labels.ts:35`). The message of `WORK_ARRANGEMENT_NOT_FOUND` is "Pola kerja tidak ditemukan" (`import.labels.ts:138`, `docs/modules/employee/ui.md:409`).
- Same field, other texts: `use.import-form.ts:22` ("pola kerja") and the test mirror `elements.test.tsx:63`.
- Expected result, source: `docs/product-context.md:39,42` and `docs/DESIGN.md:811,817`. "Pola Kerja" is a named weekly work-hours pattern (`schedule`). "Mode Kerja" is the work arrangement of a person (`work_arrangement`).
- Recommended term: **Mode Kerja**. The employee form, the upload panel, and the valid-values list already use it.
- Root cause: the message text used the schedule term for a `work_arrangement` field. It is a copy error. Evidence: `import.labels.ts:138`.
- History (out of scope at first, then approved by the user at the Plan stop): `packages/shared/src/employee/employee-import.schema.ts:33` held two validation messages of the same field: "Pola kerja harus berupa teks" and "Pola kerja maksimal 100 karakter". Both are now in scope and say "Mode kerja"; the shared schema test pins both.
- Fix: change the texts to "Mode kerja" (sentence case, DS-W02) in `import.labels.ts`, `use.import-form.ts`, `ui.md`, and the test mirror.
- Failing test (T1): column label and message share one term; no import text says "pola kerja".

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | fe | FE | labels, logic test | `apps/web/src/features/employee/import/import.labels.ts`, `apps/web/src/features/employee/import/use.import-form.ts`, `apps/web/src/test/employee/import/import-term.test.ts`, `apps/web/src/test/employee/import/elements.test.tsx`, `apps/web/src/test/employee/import/import-step-upload.test.tsx`, `docs/modules/employee/ui.md`, `packages/shared/src/employee/employee-import.schema.ts` (user-approved side fix) | `bug-fix`, `frontend-testing`, `frontend-design` | `bun run --cwd apps/web test:logic apps/web/src/test/employee/import/import-term.test.ts` (fails first) | – |

## Execution Context

- Plan approved: user, 2026-12-24 (Plan stop, answer 1 = Mode Kerja; the user also approved the `packages/shared` side fix)
- Execution mode: 1 (after the Plan stop; flow §5)
- Transport: inline
- Main executor: claude:claude-sonnet-5-5 (user answer 2026-12-24)
- Code reviewer: cli codex gpt-6.2-astra, effort high (run by the orchestrator)
- Review cap: 5
- Finish: stop before push; the orchestrator pushes and opens the draft PR
- Team mode: solo
- Positions: SA=all; ARC=all; BE=n/a; FE=all; QA=all

## Ledger

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| build | T1 | claude:claude-sonnet-5-5 | 64a15cdb → 95ac2067 | `bun run --cwd apps/web test:logic src/test/employee/import/import-term.test.ts` | 1 → 0 | RED 2 of 3, GREEN 3 of 3 |
| security | T1 | claude:claude-sonnet-5-5 | 95ac2067 | `frontend-security-review` | n/a | `docs/reviews/2026-12-24-employee-import-term-mismatch-fe-security.md`, PASS |
| review CODE r1 | T1 | cli codex gpt-6.2-astra, effort high | 95ac2067 | `codex exec -s read-only` | n/a | APPROVED, 3 low (F1–F3): `docs/reviews/2026-12-24-employee-import-term-mismatch-code-r1.md` |
| fix r1 | T1 | claude:claude-sonnet-5-5 | 95ac2067 → 135c9045 | `bun test packages/shared/src/employee/employee-import.schema.test.ts` | 0 | 10 tests; F1 (shared part), F2, F3 fixed |
| review CODE r2 | T1 | cli codex gpt-6.2-astra, effort high | 135c9045 | `codex exec -s read-only` | n/a | APPROVED, 2 low open as accepted risks (F1 test name, F4 PRD sentence length): `docs/reviews/2026-12-24-employee-import-term-mismatch-code-r2.md` |

## Record

Bug: Step 2 shows "Mode Kerja: Pola kerja tidak ditemukan".
Root cause: the message used the schedule term for `work_arrangement` — evidence: `import.labels.ts:138`, `use.import-form.ts:22`, `employee-import.schema.ts:33`; `docs/product-context.md:39,42`.
Fix: the texts say "Mode kerja" (T1).
Test: `import-term.test.ts` — failed before (2 of 3), passes after (3 of 3).
Verification: CI only (user decision 2026-12-23, temporary deviation). Cheap targeted checks run: `test:logic` import-term (exit 0), `test:ui` elements and import-step-upload (exit 0, 43 tests), `bun test` employee-import.schema.test.ts (exit 0, 9 tests), `typecheck:heap` (exit 0), `verify-greps.ts --include-ui` (no hit).
Security: none — checked: `docs/reviews/2026-12-24-employee-import-term-mismatch-fe-security.md` (PASS).
Review: `docs/reviews/2026-12-24-employee-import-term-mismatch-code-r1.md` (APPROVED, 3 low, fixed in `135c9045`) and `docs/reviews/2026-12-24-employee-import-term-mismatch-code-r2.md` (APPROVED; F1 test name and F4 PRD sentence length stay open as accepted low risks). Cap 5, loop ended at round 2.
Review verification: after the round 1 fixes, `bun test packages/shared/src/employee/employee-import.schema.test.ts` exit 0 (10 tests). The rest is CI only.
Related risks: the Indonesian "mode kerja" in `IMPORT_TALENTA_PARAMS_REASON` already matched; schedule "Pola Kerja" untouched.
Lessons: none — a one-step wording slip, no new rule.

QA report: n/a — low-risk text fix; the QA report `2026-12-24-employee-import-platform` Q4 is the input.
