# Settings CODE review, whole branch, round 1

- Stage: CODE (whole branch, O7), round 1
- Reviewed commit: `b8a0d6e` (`feature/settings`); base `b1255c2` (merge base with `staging`)
- Reviewer: Codex CLI, `gpt-6-luna`, effort `high`, `codex exec -s read-only`, `cli` transport
- Author: Claude Code (`claude:sonnet` workers; records and orchestration `claude:opus-5-5`)
- Prompt: `/tmp/settings-module/cr-br/common.txt` filled per slice; 11 slices
- Scope (user decision 2026-12-22, plan ledger row "decision CODE branch review scope"): the contract lock `d6d69ec`, the records `af2ca52` and `1fe4218`, and be↔fe integration. The be code is identical to `0dbf418` (CODE be r2 APPROVED) and the fe code to `23c1e20` (CODE fe r3 APPROVED), except one fe parity allowlist line. This deviates from `review-loop.md` step 2 "Round 1 sends the whole target"

## Result

| Slice | Scope | Files | Verdict | High | Medium | Low |
|---|---|---|---|---|---|---|
| w01 | goose migration of the contract lock | 2 | REVISE | 0 | 1 | 0 |
| w02 | OpenAPI settings paths and components | 3 | APPROVED | 0 | 0 | 0 |
| w03 | rbac contract, permission catalog, spec entry, guard test | 7 | APPROVED | 0 | 0 | 0 |
| w04 | shared form schemas | 7 | APPROVED | 0 | 0 | 0 |
| w05 | shared form schema tests | 6 | APPROVED | 0 | 0 | 0 |
| w06 | web files of the contract lock | 7 | APPROVED | 0 | 0 | 0 |
| w07 | integration A: spec, Go routes, BFF server functions (parameters, approvals, lookups, scope targets) | 7 | APPROVED | 0 | 0 | 0 |
| w08 | integration B: spec, Go routes, BFF server functions (workflows, templates, master data, company access) | 8 | APPROVED | 0 | 0 | 0 |
| w09 | integration C: permission keys, API guards, web route guards and gating | 8 | APPROVED | 0 | 0 | 0 |
| w10 | records T29: rule catalog, review skill, agent docs, flow, worktree env | 8 | REVISE | 0 | 0 | 1 |
| w11 | records T30: module docs status, PRD row, product context | 8 | REVISE | 0 | 0 | 1 |

Round verdict: REVISE (0 high, 1 medium, 2 low before disposition).

## Disposition

| Finding | Decision | Reason |
|---|---|---|
| w01-F1 (medium, D13) | accept | `00003_settings.sql:284-285` says a workflow change is global or company and a template change is global; no CHECK holds it. Fix in a new goose file `00004` (00003 already ran on the track databases), with a test; two-phase migration review by the orchestrator |
| w10-F1 (low) | accept | `dbtest.go:294` says "slot 0 to 6"; `maxRedisSlot` is 13 (also noted in the T29 ledger row) |
| w11-F1 (low) | accept, fixed `d0d426d` | `docs/modules/README.md:16` kept "(design on `feature/settings`)" |

Also open from the O7 baseline (not a review finding): `apps/api/internal/parity` fails (422 not in the spec for a malformed path id; `ForbidActAs` answered after `RequirePerm` on four routes). Fix dispatch `ctx_13081b502ec8`.

## Raw replies

### w01 — goose migration of the contract lock

```text
Verdict: REVISE  
Summary: The migration leaves target-specific scope invariants unenforced in the database, contrary to the documented model and D13. I found no other confirmed findings in this slice.

Findings:
- id: F1
  severity: medium
  rule: D13
  path: apps/api/migrations/00003_settings.sql:332
  evidence: `settings_changes_scope_check` validates only that the scope columns match `scope_level`. It allows a `target_type = 'template'` change with `scope_level = 'company'`, or a workflow change scoped to a location. The migration’s own comments say workflow changes are global or company-scoped, and template changes are global.
  fix: Add a named `CHECK` that constrains `scope_level` by `target_type`, while preserving the allowed parameter scopes.

Coverage: apps/api/migrations/00003_settings.sql; docs/modules/settings/data.md; .agents/skills/backend-dev-flow/references/rules.md; .agents/skills/frontend-dev-flow/references/rules.md; .agents/skills/backend-code-review/SKILL.md; .agents/skills/frontend-code-review/SKILL.md; .agents/skills/backend-database/SKILL.md  
Limitations: This slice contains no tests, so AC test behavior was not applicable. I did not run gates or inspect files outside the requested slice and references.
```

### w02 — OpenAPI settings paths and components

```text
Verdict: APPROVED  
Summary: No findings in the OpenAPI settings paths, settings components, or settings API documentation. The checks that require comparing these files with implementation or other contract layers remain unverified.

Findings:
- None.

Coverage: `packages/contract/openapi/paths/settings.yaml` (full); `packages/contract/openapi/components/settings.yaml` (full); `docs/modules/settings/api.md` (full); `.agents/skills/backend-dev-flow/references/rules.md` (read through D13).

Limitations: I did not inspect Go routes, web server functions and guards, `permissions.yaml`, shared schemas, migrations, tests, the frontend rule catalog, backend/frontend review skills, the database skill, or the writing standard. Therefore route parity, permission parity, D13 constraints and indexes, enum parity, delete strategy, test assertions, and documentation consistency against those files were not checked.
```

### w03 — rbac contract, permission catalog, spec entry, guard test

```text
Verdict: APPROVED  
Summary: I found no high or medium issue in the requested slice. The listed files show no permission key mismatch or clear contract defect; this review did not establish full Go route and web BFF parity.

Findings:
- None.

Coverage: `packages/contract/openapi/paths/rbac.yaml`; `packages/contract/openapi/components/rbac.yaml`; `packages/contract/openapi/openapi.yaml`; `packages/contract/permissions.yaml`; `packages/contract/src/spec.test.ts`; `apps/api/internal/platform/httpx/middleware/guard_test.go`; `docs/modules/rbac/ui.md`; `.agents/skills/backend-dev-flow/references/rules.md`; `.agents/skills/frontend-dev-flow/references/rules.md`; `.agents/skills/backend-code-review/SKILL.md`; `.agents/skills/frontend-code-review/SKILL.md`; `docs/conventions/writing-standard.md`.

Limitations: I did not inspect migration files, `data.md`, or the Go routes and web server functions needed to verify D13, endpoint parity, and all permission gates. I did not run tests or gates.
```

### w04 — shared form schemas

```text
Verdict: APPROVED  
Summary: [Certain] The seven shared schemas match the request bounds and shapes checked against the OpenAPI definitions. Their tests cover the named acceptance behavior; I found no open high or medium findings in this slice.

Findings:
- None.

Coverage: `packages/shared/src/settings/common.schema.ts`, `packages/shared/src/settings/version.schema.ts`, `packages/shared/src/settings/change.schema.ts`, `packages/shared/src/settings/workflow.schema.ts`, `packages/shared/src/settings/template.schema.ts`, `packages/shared/src/settings/master-data.schema.ts`, `packages/shared/src/settings/company-access.schema.ts`; relevant sections of `.agents/skills/backend-dev-flow/references/rules.md`, `.agents/skills/frontend-dev-flow/references/rules.md`, `.agents/skills/backend-code-review/SKILL.md`, `.agents/skills/frontend-code-review/SKILL.md`, and `packages/contract/openapi/components/settings.yaml`; relevant shared schema tests, including `packages/shared/src/settings/master-data.schema.test.ts`.

Limitations: I did not run tests or gates. I did not inspect the migration, full integration paths and permission parity, records, or the rest of the branch; this review is limited to the shared schemas and their checked contract/test references.
```

### w05 — shared form schema tests

```text
Verdict: APPROVED  
Summary: The six shared schema tests contain no evidenced high or medium findings. They cover accepted and rejected inputs, boundary limits, field paths, and request converters for their schemas.

Findings:
- None.

Coverage: `packages/shared/src/settings/version.schema.test.ts`; `packages/shared/src/settings/change.schema.test.ts`; `packages/shared/src/settings/workflow.schema.test.ts`; `packages/shared/src/settings/template.schema.test.ts`; `packages/shared/src/settings/master-data.schema.test.ts`; `packages/shared/src/settings/company-access.schema.test.ts`; `.agents/skills/backend-dev-flow/references/rules.md`; `packages/shared/src/settings/version.schema.ts`.

Limitations: This slice does not establish contract-to-migration invariants, route and permission parity, company scope, record accuracy, or AC linkage across the branch. I did not independently verify those broader claims or read every requested reference file.
```

### w06 — web files of the contract lock

```text
Verdict: APPROVED  
Summary: No findings for this slice. The API path allowlist, settings BFF calls, route permissions, and sidebar and route guards match the integration checked.

Findings:
- None.

Coverage: `apps/web/src/lib/api-paths.ts`; `apps/web/src/features/rbac/permission/permission-scopes.ts`; `apps/web/src/components/layout/sidebar.config.ts`; `apps/web/src/test/rbac/permission-scopes.test.ts`; `apps/web/src/test/rbac/permission-scope-panel.test.tsx`; `apps/web/src/test/layout/sidebar.permissions.test.ts`; `apps/web/src/test/system-settings/routes.test.ts`; `.agents/skills/backend-dev-flow/references/rules.md`; `.agents/skills/frontend-dev-flow/references/rules.md`; `.agents/skills/backend-code-review/SKILL.md`; `.agents/skills/frontend-code-review/SKILL.md`; `.agents/skills/backend-database/SKILL.md`; `docs/conventions/writing-standard.md`; `apps/api/internal/modules/settings/routes.go`; settings and RBAC server functions; permission definitions; settings migration constraint/index declarations; relevant module docs and plan sections.

Limitations: Tests and database behavior were not executed. This was a read-only static review.
```

### w07 — integration A: spec, Go routes, BFF server functions (parameters, approvals, lookups, scope targets)

```text
Verdict: APPROVED  
Summary: [Certain] The reviewed spec paths and methods match the Go routes, and the BFF functions call the matching paths with the expected methods. I found no supported high or medium findings in this integration slice.

Findings:
- None.

Coverage: `packages/contract/openapi/paths/settings.yaml`; `apps/api/internal/modules/settings/routes.go`; `apps/web/src/lib/api-paths.ts`; `apps/web/src/features/settings/parameter/parameter.functions.ts`; `apps/web/src/features/settings/approval/approval.functions.ts`; `apps/web/src/features/settings/lookup/lookup.functions.ts`; `apps/web/src/features/settings/scope-target/scope-target.functions.ts`; `docs/modules/settings/data.md`; `.agents/skills/backend-dev-flow/references/rules.md`; `.agents/skills/frontend-dev-flow/references/rules.md`; `.agents/skills/backend-code-review/SKILL.md`; `.agents/skills/frontend-code-review/SKILL.md`; `docs/architecture/0035-company-access-scope.md`; `docs/architecture/0036-settings-platform-placement.md`; `docs/plans/2026-12-22-settings.md`.

Limitations: I did not run gates or tests. I did not independently inspect the migration, shared schemas, permission-scope UI, or slice tests, so migration invariants, enum parity, permission parity beyond the route declarations, and test quality remain unverified.
```

### w08 — integration B: spec, Go routes, BFF server functions (workflows, templates, master data, company access)

```text
Verdict: APPROVED  
Summary: The reviewed spec paths, Go registrations, and BFF functions align on paths, methods, and declared permissions. I found no high or medium issues in this integration slice.

Findings:
- None.

Coverage: `packages/contract/openapi/paths/settings.yaml`; `packages/contract/openapi/paths/rbac.yaml`; `apps/api/internal/modules/settings/routes.go`; `apps/api/internal/modules/rbac/routes.go`; `apps/web/src/features/settings/workflow/workflow.functions.ts`; `apps/web/src/features/settings/template/template.functions.ts`; `apps/web/src/features/settings/master-data/master-data.functions.ts`; `apps/web/src/features/rbac/account/account.functions.ts`.

Limitations: I did not inspect the referenced rules, module docs, plan, architecture records, schema components, migration SQL, permission catalog, shared schemas, tests, or other permission gates. Those checks require files outside the listed slice, so this verdict covers the requested spec/routes/BFF integration only.
```

### w09 — integration C: permission keys, API guards, web route guards and gating

```text
Verdict: APPROVED
Summary: **[Certain]** I found no high or medium integration finding in the slice. The settings route and sidebar use the same entry permissions, and the API routes apply the matching permission keys, with the documented lookup exception.

Findings:
- None.

Coverage: `packages/contract/permissions.yaml`; `apps/api/internal/modules/settings/routes.go`; `apps/api/internal/modules/rbac/routes.go`; `apps/web/src/app/(application)/system-settings/route.tsx`; `apps/web/src/features/settings/settings-access.ts`; `apps/web/src/components/layout/sidebar.config.ts`; `apps/web/src/features/rbac/permission/permission-scopes.ts`; `docs/modules/settings/ui.md`; `.agents/skills/backend-dev-flow/references/rules.md`; `.agents/skills/frontend-dev-flow/references/rules.md`; `.agents/skills/backend-code-review/SKILL.md`; `.agents/skills/frontend-code-review/SKILL.md`; `.agents/skills/backend-database/SKILL.md`; `docs/conventions/writing-standard.md`; relevant excerpts from `apps/web/src/features/auth/require-permission.ts`, `packages/contract/openapi/paths/settings.yaml`, and `apps/api/migrations/00003_settings.sql`.

Limitations: I did not inspect the complete OpenAPI contract, migration, shared schemas, data documentation, or test files, so I could not verify all requested schema, parity, and AC-test claims.
```

### w10 — records T29: rule catalog, review skill, agent docs, flow, worktree env

```text
Verdict: REVISE  
Summary: [Certain] One low severity documentation mismatch remains in the test helper. I did not run commands or tests.

Findings:
- id: F1
  severity: low
  rule: T04
  path: apps/api/internal/platform/db/dbtest/dbtest.go:294
  evidence: The `Redis` comment says “slot 0 to 6,” while `maxRedisSlot` is 13 and the package slot list assigns settings slot 13.
  fix: Change the comment to “slot 0 to 13.”

Coverage: `.agents/skills/backend-dev-flow/references/rules.md`; `.agents/skills/backend-dev-flow/references/rules/security.md`; `.agents/skills/backend-code-review/SKILL.md`; `.agents/skills/orchestrator/references/worktree-env.md`; `AGENTS.md`; `docs/ai-development-flow.md`; `scripts/check-security-quality.ts`; `apps/api/internal/platform/db/dbtest/dbtest.go`.

Limitations: I did not run gates or tests. I could not independently inspect the commit diff or verify contract, migration, Go route, and web BFF integration claims under the read-only command restrictions.
```

### w11 — records T30: module docs status, PRD row, product context

```text
Verdict: REVISE  
Summary: The records disagree about whether Settings is implemented. `docs/prd/README.md` and `docs/product-context.md` say it is implemented, while the module index says its docs are still “design on `feature/settings`.”

Findings:
- id: F1
  severity: low
  rule: -
  path: docs/modules/README.md:14
  evidence: The Settings row says “`settings/` (design on `feature/settings`)”. The PRD row says “`settings` | implemented” and the product context lists Settings under “Implemented domains.”
  fix: Update the module index status to match the implemented status.

Coverage: Read `docs/product-context.md`, `docs/prd/README.md`, `docs/modules/README.md`, `docs/modules/settings/README.md`, `docs/modules/settings/data.md`, `docs/modules/settings/ui.md`, `apps/api/internal/platform/settings/reader.go`, and `apps/api/internal/platform/db/queries.sql`.

Limitations: I did not inspect the referenced review skills, rule catalogs, migration, OpenAPI contract, shared schemas, routes, BFF functions, permission gates, or tests. The requested contract, integration, security, and test checks therefore remain incomplete.
```

