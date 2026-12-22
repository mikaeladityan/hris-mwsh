# Settings CODE review, track be, round 1

- Stage: CODE (per-track loop, Full tier)
- Reviewed commit: `23c61b7` (`feature/settings-be`); base `d6d69ec` (contract lock)
- Reviewer: Codex CLI, `gpt-6-luna`, effort `high`, `codex exec -s read-only`, `cli` transport; review worktree `settings-review-be`
- Author: Claude Code (`claude:sonnet` workers)
- Prompt: `/tmp/settings-module/cr-be/common.txt` filled per slice; 11 slices
- Not reviewed: generated `store/*.go`; the security evidence file (record)

## Result

| Slice | Scope | Files | Verdict | High | Medium | Low |
|---|---|---|---|---|---|---|
| b01 | platform settings reader, catalog, and settings key archtest | 6 | REVISE | 0 | 1 | 0 |
| b02 | platform scope, notify, config, jobs, db queries, migrate | 10 | APPROVED | 0 | 0 | 0 |
| b03 | catalog sync and wiring | 8 | APPROVED | 0 | 0 | 0 |
| b04 | security scan exception and archtest fixtures | 7 | REVISE | 0 | 1 | 0 |
| b05 | rbac account company access | 8 | REVISE | 0 | 1 | 0 |
| b06 | settings module core, routes, idempotency, lookups | 10 | APPROVED | 0 | 0 | 0 |
| b07 | settings SQL and test helpers | 3 | APPROVED | 0 | 0 | 0 |
| b08 | parameter versions | 4 | APPROVED | 0 | 0 | 0 |
| b09 | pending changes and approval | 4 | REVISE | 0 | 1 | 1 |
| b10 | workflows, templates, jobs, N+1 tests | 7 | REVISE | 0 | 1 | 0 |
| b11 | master data | 3 | REVISE | 0 | 1 | 0 |

Round verdict: REVISE (0 high, 6 medium, 1 low before disposition).

## Disposition

| Finding | Decision | Reason |
|---|---|---|
| b01-F1 (medium, archtest) | accept | Name-only maps in `settingskeys.go:45` can let a key of one package pass by a variable of another; fix with a failing two-package fixture first |
| b04-F1 (medium, S01) | accept | `check-security-quality.ts:40` tests the middleware names on text that keeps comments; fix with a failing regression case first |
| b05-F1 (medium, H05) | accept | `rbac/response.go:111` can answer `all: true` with a non-zero count |
| b09-F1 (medium, S02) | accept | The decide expiry branch (`service_change.go:765`) commits a state change without an activity log |
| b10-F1 (medium, D09) | accept | `jobs.go:220` notifies per expired change inside the batch |
| b09-F2 (low, structure) | accept | `service_change.go` (966 lines) holds submit, decide, transitions, expiry, and apply; split by responsibility in a refactor commit. `service_version.go` stays (b08 APPROVED) |
| b11-F1 (medium, T02) | reject | `routes_test.go:50` and `:68` test 401 for every master data and lookup route |

## Raw replies

### b01 — platform settings reader, catalog, and settings key archtest

```text
Verdict: REVISE  
Summary: The settings key archtest can treat a key declared in one Go package as declared in another. This can let an undeclared key pass BR35.

Findings:
- id: F1
  severity: medium
  rule: BR35 (archtest)
  path: apps/api/internal/archtest/settingskeys.go:45
  evidence: `keyScan` stores declarations and variable references in maps keyed only by literal or identifier name, while `CheckSettingsKeys` walks files across the whole root. For example, package A declares `settings.NewKey("test.declared")` through variable `key`; package B uses a different `key` initialized as `settings.NewKey("test.undeclared")` in `Parameter{Key: key}`. The global `variables["key"]` references can mark both literals declared, so package B’s use passes without its key being in its catalog.
  fix: Track declarations and variable references per Go package, using package identity alongside identifier names. Add a fixture with two packages that reuse a variable name and verify the undeclared key fails.

Coverage: `docs/modules/settings/api.md`, `docs/modules/settings/data.md`, `docs/modules/settings/flow.md`, `apps/api/internal/platform/settings/catalog.go`, `apps/api/internal/platform/settings/catalog_test.go`, `apps/api/internal/platform/settings/reader.go`, `apps/api/internal/platform/settings/reader_test.go`, `apps/api/internal/archtest/settingskeys.go`, `apps/api/internal/archtest/settingskeys_test.go`, `.agents/skills/backend-dev-flow/references/rules.md`, `.agents/skills/backend-code-review/SKILL.md`  
Limitations: I did not run commands or tests, per the read-only review instruction.
```

### b02 — platform scope, notify, config, jobs, db queries, migrate

```text
Verdict: APPROVED  
Summary: I found no open high or medium findings in the reviewed slice. The review was read-only; I did not run tests or other dynamic checks.

Findings:
- None.

Coverage: `apps/api/internal/platform/rbac/companyscope.go`; `apps/api/internal/platform/rbac/companyscope_test.go`; `apps/api/internal/platform/notify/notify.go`; `apps/api/internal/platform/notify/notify_test.go`; `apps/api/internal/platform/config/config.go`; `apps/api/internal/platform/config/config_test.go`; `apps/api/internal/platform/jobs/jobs.go`; `apps/api/internal/platform/db/dbtest/dbtest.go`; `apps/api/internal/platform/db/queries.sql`; `apps/api/cmd/migrate/main.go`; `.agents/skills/backend-dev-flow/references/rules.md`; `.agents/skills/backend-code-review/SKILL.md`; `docs/modules/settings/api.md`; `docs/modules/settings/data.md`; `docs/modules/settings/flow.md`; `docs/modules/settings/README.md`.

Limitations: Runtime behavior and test results were not checked because this review was restricted to read-only commands.
```

### b03 — catalog sync and wiring

```text
Verdict: APPROVED  
Summary: No high or medium findings in the catalog sync and wiring slice. The implementation matches the reviewed catalog behavior and keeps catalog writes inside one transaction.

Findings:
- None.

Coverage: `apps/api/internal/app/catalog.go`, `apps/api/internal/app/catalog_test.go`, `apps/api/internal/app/app.go`, `apps/api/cmd/worker/jobs.go`, `apps/api/cmd/worker/jobs_test.go`, `apps/api/sqlc.yaml`, `apps/api/go.mod`, `apps/api/.env.example`, `.agents/skills/backend-code-review/SKILL.md`, `.agents/skills/backend-dev-flow/references/rules.md`, `docs/modules/settings/README.md`, `docs/modules/settings/api.md`, `docs/modules/settings/data.md`, `docs/modules/settings/flow.md`.

Limitations: I did not run gates or tests. Review was read-only; generated files and the full track diff were not reviewed, as requested.
```

### b04 — security scan exception and archtest fixtures

```text
Verdict: REVISE  
Summary: The lookup exception can accept a route with no authentication or active-account middleware when comments inside its registration name both middleware. [Certain] This weakens the BSEC001 gate introduced for the Settings lookup routes.

Findings:
- id: F1
  severity: medium
  rule: S01 (BSEC001)
  path: scripts/check-security-quality.ts:40
  evidence: `isNamedLookupException` checks `Authenticate` and `RequireActive` against the original registration text. The registration scan separately blanks `//` comments, but passes the unblanked registration to this exception check. A GET lookup registration whose chain omits both middleware but has `// Authenticate, RequireActive` in its body can therefore bypass the route-level permission check. The module-level check only requires `RequirePerm` somewhere in the file.
  fix: Pass the comment-stripped registration to `isNamedLookupException`, and add a regression test where comments name the middleware but the lookup chain omits it.

Coverage: `scripts/check-security-quality.ts`; `scripts/__tests__/check-security-quality.test.ts`; `apps/api/internal/archtest/testdata/settingskeys/clean/catalog.go`; `apps/api/internal/archtest/testdata/settingskeys/clean/reader.go`; `apps/api/internal/archtest/testdata/settingskeys/dynamic/dynamic.go`; `apps/api/internal/archtest/testdata/settingskeys/unknown/catalog.go`; `apps/api/internal/archtest/testdata/settingskeys/unknown/module.go`; `docs/modules/settings/api.md`; `docs/modules/settings/data.md`; `docs/modules/settings/flow.md`; `.agents/skills/backend-code-review/SKILL.md`; `.agents/skills/backend-dev-flow/references/rules.md`; `apps/api/internal/archtest/settingskeys.go`.

Limitations: I did not run tests or inspect the full track diff.
```

### b05 — rbac account company access

```text
Verdict: REVISE  
Summary: The account list can report a nonzero company count for an account with all-company access. This conflicts with the documented “all, or a count” response semantics.

Findings:
- id: F1
  severity: medium
  rule: H05
  path: apps/api/internal/modules/rbac/response.go:111
  evidence: `toAccountDTO` always copies `row.CompanyCount`, while `ListRbacAccounts` counts stored links even when `company_all` is true. If an account has stored company links and gains `company:access:all`, the response can be `{"all":true,"count":2}`. The docs describe `all` or a count, and `TestAccountListShowsCompanyAccess` expects an all-access account to have count zero.
  fix: Set `count` to zero when `row.CompanyAll` is true, or make the query return zero for `company_count` when `company_all` is true.

Coverage: `apps/api/internal/modules/rbac/handler_account.go`; `apps/api/internal/modules/rbac/queries.sql`; `apps/api/internal/modules/rbac/response.go`; `apps/api/internal/modules/rbac/routes.go`; `apps/api/internal/modules/rbac/service_account_companies.go`; `apps/api/internal/modules/rbac/account_companies_test.go`; `apps/api/internal/modules/rbac/account_test.go`; `apps/api/internal/app/idempotency_cross_test.go`; `docs/modules/settings/README.md`; `docs/modules/settings/api.md`; `docs/modules/settings/data.md`; `docs/modules/settings/flow.md`; `docs/plans/2026-12-22-settings.md`; `.agents/skills/backend-code-review/SKILL.md`; `.agents/skills/backend-dev-flow/references/rules.md`; `docs/architecture/0035-company-access-scope.md`; `apps/api/internal/platform/rbac/companyscope.go`; `apps/api/internal/modules/rbac/service_account.go`.

Limitations: I did not run gates or tests because the review is read-only. Generated files were excluded as instructed.
```

### b06 — settings module core, routes, idempotency, lookups

```text
Verdict: APPROVED  
Summary: [Certain] I found no open high or medium findings in the reviewed slice. The routes, company scope checks, lookup exception, idempotency handling, and documented lock order are consistent with the references reviewed.

Findings:
- None.

Coverage: `apps/api/internal/modules/settings/service.go`; `handler.go`; `routes.go`; `routes_test.go`; `catalog.go`; `idempotency.go`; `idempotency_test.go`; `service_lookup.go`; `lookup_test.go`; `export_test.go`; `.agents/skills/backend-code-review/SKILL.md`; `.agents/skills/backend-dev-flow/references/rules.md`; `docs/modules/settings/README.md`; `api.md`; `data.md`; `flow.md`.

Limitations: I did not run tests or quality gates. I reviewed the listed slice and references; generated files were excluded as requested.
```

### b07 — settings SQL and test helpers

```text
Verdict: APPROVED  
Summary: [Likely] I found no high or medium issues in the SQL and test-helper slice. The reviewed queries and fixtures align with the cited settings rules and documentation.

Findings:
- None.

Coverage: `apps/api/internal/modules/settings/queries.sql`; `apps/api/internal/modules/settings/helpers_test.go`; `apps/api/internal/modules/settings/parameter_helpers_test.go`; `.agents/skills/backend-dev-flow/references/rules.md`; `.agents/skills/backend-code-review/SKILL.md`; `docs/modules/settings/README.md`; `docs/modules/settings/api.md`; `docs/modules/settings/data.md`; `docs/modules/settings/flow.md`

Limitations: I did not run tests or gates. This review covers only the listed slice; generated files and other implementation files were outside scope.
```

### b08 — parameter versions

```text
Verdict: APPROVED  
Summary: No high or medium findings found in the parameter versions slice. The reviewed code matches the relevant scope, version lifecycle, idempotency, history, activity logging, and lock-order requirements.

Findings:
- None.

Coverage: `apps/api/internal/modules/settings/service_version.go`; `apps/api/internal/modules/settings/service_parameter.go`; `apps/api/internal/modules/settings/handler_parameter.go`; `apps/api/internal/modules/settings/version_test.go`; `.agents/skills/backend-code-review/SKILL.md`; `.agents/skills/backend-dev-flow/references/rules.md`; `docs/modules/settings/api.md`; `docs/modules/settings/data.md`; `docs/modules/settings/flow.md`.

Limitations: I did not run gates or tests. I reviewed the requested slice and references only; generated files and the full track diff were not reviewed.
```

### b09 — pending changes and approval

```text
Verdict: REVISE  
Summary: The decision path can expire a change and notify its maker without writing the required activity log. The `decide` function also exceeds the repository’s recommended function size and combines several responsibilities.

Findings:
- id: F1
  severity: medium
  rule: S02
  path: apps/api/internal/modules/settings/service_change.go:765
  evidence: When approval finds that `effective_from` has begun, it marks the change expired and returns after `notifyMaker`. This commits the mutation, then `decide` returns `CHANGE_EXPIRED`; the branch does not call `logActivity`. The flow specifies this transition as a decide-call expiry.
  fix: Write the activity log in the same transaction before returning from the expiry branch.
- id: F2
  severity: low
  rule: G11
  path: apps/api/internal/modules/settings/service_change.go:683
  evidence: `decide` spans the preflight checks, idempotency handling, password verification, transaction, expiry, step transitions, change application, notifications, and response construction. Split the decision transaction and its transition branches into focused helpers.
  fix: Extract the transactional decision flow and expiry handling into small helpers while keeping `decide` as the coordinator.

Coverage: `service_change.go`, `handler_change.go`, `change_test.go`, `change_helpers_test.go`, `backend-code-review/SKILL.md`, `backend-dev-flow/references/rules.md`, `rules/architecture.md`, `rules/security.md`, `rules/testing.md`, `rules/data.md`, `docs/modules/settings/README.md`, `api.md`, `data.md`, `flow.md`, and `docs/plans/2026-12-22-settings.md`.

Limitations: I did not run tests or gates because the review is read-only. I did not inspect generated files or the full track diff, as directed.
```

### b10 — workflows, templates, jobs, N+1 tests

```text
Verdict: REVISE  
Summary: The expiry job performs database work inside a loop over up to 500 expired changes, causing an N+1 pattern in a single transaction. I found no other reportable issue in this slice.

Findings:
- id: F1
  severity: medium
  rule: D09
  path: apps/api/internal/modules/settings/jobs.go:220
  evidence: `expireBatch` loops over the rows returned by `ExpireBegunChanges` and calls `notifyTemplate` for each one. If a batch contains 500 changes, notification rendering and insertion run per change within the transaction.
  fix: Batch notification data and inserts, or restructure expiry so notification work uses a fixed number of database statements per batch.

Coverage: `apps/api/internal/modules/settings/service_workflow.go`, `apps/api/internal/modules/settings/service_template.go`, `apps/api/internal/modules/settings/handler_template.go`, `apps/api/internal/modules/settings/template_test.go`, `apps/api/internal/modules/settings/jobs.go`, `apps/api/internal/modules/settings/jobs_test.go`, `apps/api/internal/modules/settings/n1_test.go`, `.agents/skills/backend-code-review/SKILL.md`, `.agents/skills/backend-dev-flow/references/rules.md`, `docs/modules/settings/api.md`, `docs/modules/settings/data.md`, `docs/modules/settings/flow.md`, `docs/modules/settings/README.md`.

Limitations: I did not run gates or tests. I did not inspect the full track diff; I used only the slice and reference files requested.
```

### b11 — master data

```text
Verdict: REVISE  
Summary: [Certain] The master data paths follow the documented scope and transaction behavior. The slice tests do not assert the required 401 response for the master data or lookup endpoints.

Findings:
- id: F1
  severity: medium
  rule: T02
  path: apps/api/internal/modules/settings/masterdata_test.go:16
  evidence: The endpoint tests use authenticated tokens throughout; none sends a request without a session and asserts 401. For example, `TestCompanyListFiltersAndPages` calls `e.do("GET", ..., admin.Token, nil)` and checks list behavior only. The route chain in `routes.go` places authentication first, but the endpoint test requirement remains unverified.
  fix: Add unauthenticated 401 assertions for each master data and lookup endpoint, or a table-driven test that exercises every registered path.

Coverage: `apps/api/internal/modules/settings/service_masterdata.go`, `apps/api/internal/modules/settings/handler_masterdata.go`, `apps/api/internal/modules/settings/masterdata_test.go`, `.agents/skills/backend-code-review/SKILL.md`, `.agents/skills/backend-dev-flow/references/rules.md`, `docs/modules/settings/api.md`, `docs/modules/settings/data.md`, `docs/modules/settings/flow.md`, `docs/modules/settings/README.md`; `apps/api/internal/modules/settings/routes.go` read to confirm route chains.

Limitations: I did not run gates or tests; this was a read-only review. I did not inspect generated files, per the review instructions.
```

