# DESIGN review r1 — be-golang-bff docs track (T24–T26)

- Stage: DESIGN (agent skills and agent docs rewritten for the Go API and the web BFF)
- Reviewer: `codex:gpt-6-luna`, effort medium, `cli` read-only, review worktree detached at `b253606`
- Author: `claude:sonnet` Orca workers (T24–T25); `claude:opus-5-5` (T26)
- Scope: 160 changed files, 21,440 lines; 33 slices of at most 5 files and 1,000 lines. ADR bodies with only a status line and the PRD row were left out. Each slice had the old text of its files in `/tmp/hris-gobff/docs-review/old/`.
- Slices s21, s29, s31 answered BLOCKED (partial read). Each re-ran as two halves (attempt 2): all six APPROVED.
- Raw outputs: `/tmp/hris-gobff/docs-review/sNN.out`.

## Result

Verdict after dispositions: **REVISE → fixed**. 36 findings (9 high, 24 medium, 3 low). Six accepted and fixed in `refactor/be-golang-bff-docs-fix` (merge `411ec00`). The others are rejected with code evidence. A round 2 on the fix delta follows.

Orchestrator finding outside the reviewer's report: `lessons.ts check` failed with 51 errors. The rewrite deleted folded lesson lines from their owner files. A separate fix branch (`refactor/be-golang-bff-docs-lessons`) restores, moves, or retires each one. Two more errors (L192, L384: `docs/qa/template.md` is missing) predate this branch.

## Findings and dispositions

| Finding | Severity | Path | Disposition | Evidence or fix |
|---|---|---|---|---|
| s01-F1 | medium | `.agents/skills/backend-auth/SKILL.md:5` | rejected | `seed:rbac` exists: `apps/api/package.json:10` |
| s01-F2 | medium | `.agents/prompt-review.md:215` | rejected | author self-check, not a reviewer step (`.agents/prompt-review.md:57-59`) |
| s02-F1 | medium | `.agents/skills/backend-auth/references/rbac.md:37` | rejected | `seed:rbac` exists: `apps/api/package.json:10` |
| s02-F2 | medium | `.agents/skills/backend-database/references/offline-troubleshooting.md:37-44` | rejected | both reset paths gate on the user (lines 37, 44) |
| s03-F1 | medium | `.agents/skills/backend-database/references/soft-delete.md:82` | rejected | FK RESTRICT and 23503 → 409 cover the manual clean trash (lines 54-55, 99) |
| s04-F1 | high | `.agents/skills/backend-dev-flow/references/app-and-state.md:24` | rejected | `GET /health` is the real path: `apps/api/internal/app/app.go:95` |
| s06-F1 | high | `.agents/skills/backend-dev-flow/references/rules/security.md:192` | accepted | fixed in `b57183c` |
| s07-F1 | medium | `.agents/skills/backend-jobs/SKILL.md:5` | rejected | workers run in `cmd/worker`; module code registers there (`apps/api/cmd/worker/jobs.go`) |
| s07-F2 | medium | `.agents/skills/backend-endpoint/references/domain-action-example.md:77` | accepted | fixed in `87f828b` |
| s09-F1 | medium | `.agents/skills/backend-module/templates/05-handlers-routes-mod.md:34` | rejected | the `route` helper chains Authenticate, RequireActive, perm, Validate (lines 55-58) |
| s09-F2 | medium | `.agents/skills/backend-module/templates/06-tests.md:92` | rejected | a one-module run, same as `backend-testing/SKILL.md:101` |
| s10-F1 | medium | `.agents/skills/backend-testing/references/http-helpers.md:7` | rejected | no two-argument call is shown; `NewRequestValidator(doc)` takes one (`validator.go:38`) |
| s10-F2 | medium | `.agents/skills/backend-testing/references/external-io.md:10` | rejected | `fakeStorage` is in `apps/api/internal/modules/me/main_test.go` |
| s11-F1 | medium | `.agents/skills/backend-verify/SKILL.md:45` | rejected | the default run includes `security`; the skip is a choice |
| s11-F2 | medium | `.agents/skills/branch-finish/SKILL.md:52` | accepted | fixed in `63d0673` |
| s12-F1 | medium | `.agents/skills/export-csv/references/table-report-core.md:63-64` | rejected | the limiter already sits after RequirePerm (line 49) |
| s13-F1 | medium | `.agents/skills/feature-context-load/SKILL.md:82` | rejected | `codegraph callers` is a CLI command (`codegraph --help`) |
| s13-F2 | medium | `.agents/skills/feature-discovery/SKILL.md:88` | rejected | the user answered the Ready stop first (line 149) |
| s15-F1 | high | `.agents/skills/file-upload/references/backend.md:1` | rejected | `Put`, `Delete`, `PresignGet` in `deps.go:29-33`; `GenerateKey` in `storage.go:81` |
| s15-F2 | high | `.agents/skills/file-upload/references/backend.md:1` | rejected | `deleteObject` exists: `apps/api/internal/modules/me/service.go:137` |
| s16-F1 | high | `.agents/skills/frontend-auth/references/files.md:28` | rejected | 401 on rejection and 503 on a busy lock: `session.server.ts:147-165` |
| s17-F1 | medium | `.agents/skills/frontend-auth/references/tests.md:21` | rejected | the guard calls `isSuperAdminAtom` (`require-permission.ts:36`) |
| s17-F2 | medium | `.agents/skills/frontend-dev-flow/references/anti-patterns.md:9` | rejected | `setupCSRFToken` has no hit in `apps/web/src`; `unwrapBff` is in `bff-result.ts` |
| s18-F1 | high | `.agents/skills/frontend-dev-flow/references/react.md:12` | accepted | fixed in `33cdb1e` |
| s19-F1 | medium | `.agents/skills/frontend-route/SKILL.md:63` | rejected | `queryClient.query` is used and type-checks: `apps/web/src/app/(application)/me/index.tsx:7` |
| s21-F1 | low | `-` | no action | process note of the BLOCKED run; attempt 2 APPROVED |
| s23-F1 | high | `.agents/skills/frontend-verify/scripts/verify-greps.ts:180-214` | rejected | `git diff <commit> -- <path>` compares with the working tree, staged changes included |
| s24-F1 | high | `.agents/skills/import-pipeline/references/backend.md:66` | rejected | `ByArgs` in `auth/jobs.go:46`; `activitylog/jobs.go:37`; `controller.go:80` |
| s26-F1 | medium | `.agents/skills/module-documentation/templates/data.md:24` | rejected | `packages/contract/openapi/components/<module>.yaml` files exist |
| s27-F1 | medium | `.agents/skills/print-report/SKILL.md:48` | rejected | `vitest run` takes a path filter (`apps/web/package.json:14`) |
| s27-F2 | medium | `.agents/skills/orchestrator/references/transports.md:28` | accepted | fixed in `cff7d9b` |
| s28-F1 | medium | `.agents/skills/print-report/references/frontend.md:30-32` | accepted | fixed in `846f24c` |
| s29-F1 | low | `-` | no action | process note of the BLOCKED run; attempt 2 APPROVED |
| s30-F1 | high | `docs/conventions/discovery.md:58` | rejected | MCP names and CLI names are both real (`codegraph --help`) |
| s31-F1 | low | `-` | no action | process note of the BLOCKED run; attempt 2 APPROVED |
| s32-F1 | medium | `docs/testing/ci.md:74` | rejected | the default command is `up`: `apps/api/cmd/migrate/main.go:30` |
