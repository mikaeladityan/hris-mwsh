# Review: employee home page, DESIGN and PLAN, round 2

Reviewed commit: `587552e1` · Reviewer: agy 1.6.2 · Model: gemini-4-neon-high · Effort: high (in the model) · Author: claude:opus-5.6

The author added the `disposition` lines. The rest is the reply of the reviewer.

Verdict: REVISE
Summary: Accepted findings F1, F4–F11, and the approval/mode rejection in F3 are cleanly resolved, and F2's contradiction across `BR27`, `BR64`, `AC160`, and `T1` is closed. Two medium issues remain in the plan delta: `T4` (`self-review FE`) runs `frontend-code-review` after `T3` (`ARC` records) instead of `frontend-security-review` after `T2`, and F3's rejection of `QA` rows leaves the required `docs/qa/2026-12-25-employee-home.md` report with no task or owner. Two low-severity doc gaps (`T3` verification/PRD scope and `ui.md` missing the F2 redirect note) are also noted.

Findings:
- id: F12
  disposition: accepted and fixed in the next commit. No round 3 (Standard cap).
  severity: medium
  rule: flow §7, feature-plan Task rule 0, docs/team.md Ownership per position
  path: docs/plans/2026-12-25-employee-home.md:33-34
  evidence: The delta adds `T4` (`Owner: FE`, `Layer: self-review`, `REQUIRED SKILL: frontend-code-review`, `Depends: T3`) after `T3` (`Owner: ARC`, `Layer: records`, `Depends: T2`). First, `docs/ai-development-flow.md:531-532` and `AGENTS.md` forbid the builder from running the code review gate on its own code ("The builder never runs the code review gate on its own code. The security gates (`*-security-review`) run in the building session before it"), and `docs/team.md:107` / `.agents/skills/feature-plan/templates/plan.md:44` define `self-review FE` as running `frontend-security-review` (with the security evidence file, affected tests, and typecheck). Second, making `T4` depend on `T3` inverts `FE → ARC (records)` from `.agents/skills/feature-plan/SKILL.md:111-117` and `.agents/skills/feature-execute/SKILL.md:129-150`, where `FE` security/self-review runs after `T2` and before `ARC` records (`T3`).
  fix: Move `FE` self-review before `ARC` records (`Depends: T2`, with `ARC` records depending on it), change its `REQUIRED SKILL` to `frontend-security-review`, and set its Verification to affected tests, `bun run --cwd apps/web typecheck`, the security evidence file (`docs/reviews/2026-12-25-employee-home-fe-security.md`), and the `self-review FE` ledger row.

- id: F13
  disposition: accepted and fixed in the next commit. No round 3 (Standard cap).
  severity: medium
  rule: feature-plan Task rules 0/6, docs/qa/README.md
  path: docs/plans/2026-12-25-employee-home.md:31-42,66
  evidence: F3's disposition (`docs/reviews/2026-12-25-employee-home-design-r1.md:27`) rejected `QA` rows "because solo mode has no hand-off." While omitting inter-person `hand-off` rows in solo mode matches `docs/team.md`, `QA` report tasks are not hand-offs: `docs/qa/README.md:10` requires a QA report in `solo` mode on Standard tier whenever a screen changes, `Execution Context` (`docs/plans/2026-12-25-employee-home.md:66`) requires `docs/qa/2026-12-25-employee-home.md`, `.agents/skills/feature-plan/SKILL.md:118-124` requires the `QA` task group (black box, white box, QA self-review) whenever `QA report` is not `n/a`, and Task rule 6 (`SKILL.md:173`) explicitly keeps the `QA` group as tasks. Removing `docs/qa/2026-12-25-employee-home.md` from `T3` without adding `QA` rows leaves this required `branch-finish` §1 artifact with no task and no entry in `## Ownership`.
  fix: Add the `QA` task group rows (`Owner: QA`, depending on `ARC` records) for black box (`docs/qa/2026-12-25-employee-home.md` → Black box), white box (`docs/qa/2026-12-25-employee-home.md` → White box), and `QA` self-review (`none (QA checklist: docs/qa/README.md)`), and name `QA` as the sole writer of `docs/qa/2026-12-25-employee-home.md` in `## Ownership` (plus `## Per position` per `.agents/skills/feature-plan/SKILL.md:128`).

- id: F14
  disposition: accepted and fixed in the next commit. No round 3 (Standard cap).
  severity: low
  rule: feature-plan Task rule 5, Checklist
  path: docs/plans/2026-12-25-employee-home.md:33
  evidence: `T3` (`ARC` records) edits `docs/modules/schedule/{README,ui}.md` and `docs/prd/README.md`, with Verification `bun run check:workflow; lands before the CODE review`. However, `scripts/check-workflow.ts:70-185` inspects only `.agents/skills/`, `.claude/skills`, `docs/ai-development-flow.md`, `docs/team.md`, `docs/qa/README.md`, `.gemini/settings.json`, and `AGENTS.md` — it never checks `docs/modules/schedule/*` or `docs/prd/README.md`. In addition, `docs/prd/README.md:97,108,111,134` already marks all `schedule` and `announcement` rows `implemented | -` and has no Beranda row, yet `T3` lists `docs/prd/README.md` without specifying what change it makes there (or removing it per `feature-plan` step 9: "Change only rows that exist. A Standard change without a row skips this").
  fix: Replace `bun run check:workflow` in `T3` Verification with a real records check (`links resolve; BR64 and Beranda statuses set to implemented; committed before the CODE review`), and either specify the exact `docs/prd/README.md` edit (e.g., linking this plan on the `schedule` row) or remove `docs/prd/README.md` from `T3` and `## Ownership`.

- id: F15
  disposition: accepted and fixed in the next commit. No round 3 (Standard cap).
  severity: low
  rule: "-"
  path: docs/modules/schedule/ui.md:425-452
  evidence: F2's disposition (`docs/reviews/2026-12-25-employee-home-design-r1.md:19`) states "`BR27`, `BR64`, and `ui.md` now say so." `BR27` (`docs/modules/schedule/README.md:161`), `BR64` (`:198`), and `AC160` (`:380`) now all state that an account without an `employee_id` opening `/me/home` redirects to `/account`, so no contradiction remains, but `docs/modules/schedule/ui.md:425-452` (`### Beranda /me/home`) does not mention the `/account` redirect.
  fix: Add one line under `### Beranda /me/home` (`docs/modules/schedule/ui.md:450-452`) stating that an account without an `employee_id` redirects to `/account` (BR64, AC160).

Coverage:
- Pasted round-2 delta excerpt (all 5 modified files): `docs/modules/announcement/README.md`, `docs/modules/attendance/DESIGN.md`, `docs/modules/schedule/README.md`, `docs/modules/schedule/ui.md`, `docs/plans/2026-12-25-employee-home.md`.
- Round-1 findings and dispositions: `docs/reviews/2026-12-25-employee-home-design-r1.md` (all 11 findings F1–F11 checked against the delta).
- Full updated plan and edited doc sections: `docs/plans/2026-12-25-employee-home.md` (lines 1–82), `docs/modules/schedule/README.md` (lines 1–30, 150–210, 370–395), `docs/modules/schedule/ui.md` (lines 1–30, 390–470), `docs/modules/attendance/DESIGN.md` (lines 1–100), `docs/prd/README.md` (lines 1–162).
- Workflow/rule verification for F3 rejections and new `T3`/`T4` tasks: `.agents/prompt-review.md`, `.agents/skills/feature-plan/SKILL.md`, `.agents/skills/feature-plan/templates/plan.md`, `.agents/skills/feature-execute/SKILL.md`, `.agents/skills/branch-finish/SKILL.md`, `.agents/skills/frontend-code-review/SKILL.md`, `docs/ai-development-flow.md` (full), `docs/team.md` (full), `docs/qa/README.md` (full), `scripts/check-workflow.ts` (full), `docs/plans/2026-12-25-attendance-mobile-redesign.md`.
- Code verification for F5, F7, F8, and F9 claims: `apps/web/src/app/(employee)/me/index.tsx`, `apps/web/src/app/(employee)/route.tsx`, `apps/web/src/router.tsx`, `apps/web/src/components/employee-shell/{employee-shell.tsx,bottom-nav.tsx}`, `apps/web/src/features/me/{me.queries.ts,components/index.tsx,components/account-hub.tsx,signature/components/signature-card.tsx,announcement/components/required-card.tsx}`, `apps/web/src/features/attendance/today.logic.ts`, `apps/web/src/features/privacy-notice/components/employee-notice-banner.tsx`, `apps/web/{vitest.logic.config.ts,vitest.ui.config.ts}`, `apps/web/src/test/arch/{feature-folders.arch.test.ts,layers.arch.test.ts}`.

Limitations:
- Read-only file viewing only; no shell, terminal, git, test, typecheck, or script commands were executed.
- Per round-2 review instructions, only the delta and files needed to verify R1 dispositions and delta claims were read; files outside the delta were not re-read in full.
