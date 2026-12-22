# Settings CODE review, track fe, round 1

- Stage: CODE (per-track loop, Full tier)
- Reviewed commit: `a03864d` (`feature/settings-fe`); base `d6d69ec` (contract lock)
- Reviewer: Codex CLI, `gpt-6-luna`, effort `high` (user choice 2026-12-22, L557), `codex exec -s read-only`, `cli` transport
- Author: Claude Code (`claude:sonnet` workers)
- Prompt: `/tmp/settings-module/cr-fe/common.txt` filled per slice; 16 slices of at most 10 files
- Not reviewed: `apps/web/src/routeTree.gen.ts` (generated), `docs/reviews/2026-12-22-settings-fe-security.md` (record)

## Result

| Slice | Scope | Files | Verdict | High | Medium | Low |
|---|---|---|---|---|---|---|
| s01 | approval logic | 8 | APPROVED | 0 | 0 | 0 |
| s02 | approval screens | 7 | APPROVED | 0 | 0 | 0 |
| s03 | parameter logic and shared settings helpers | 10 | REVISE | 1 | 0 | 0 |
| s04 | parameter list and detail screens | 8 | REVISE | 0 | 0 | 1 |
| s05 | parameter version form and routes | 8 | REVISE | 2 | 1 | 0 |
| s06 | shared settings components and scope targets | 9 | REVISE | 0 | 1 | 0 |
| s07 | lookups, route shell, sidebar, contract types, URL schemas | 9 | APPROVED | 0 | 0 | 0 |
| s08 | master data logic and forms | 10 | APPROVED | 0 | 0 | 0 |
| s09 | master data screens | 7 | APPROVED | 0 | 0 | 0 |
| s10 | workflow logic and screens | 10 | APPROVED | 0 | 0 | 0 |
| s11 | workflow form, workflow routes, template logic | 9 | APPROVED | 0 | 0 | 0 |
| s12 | template screens and account company access data layer | 9 | APPROVED | 0 | 0 | 0 |
| s13 | company access dialog and its tests | 7 | APPROVED | 0 | 0 | 0 |
| s14 | approval tests | 9 | APPROVED | 0 | 0 | 0 |
| s15 | parameter and settings tests | 10 | APPROVED | 0 | 0 | 0 |
| s16 | master data, workflow, template, route tests | 10 | APPROVED | 0 | 0 | 0 |

Round verdict: REVISE (3 high, 2 medium, 1 low before disposition).

## Disposition

| Finding | Decision | Reason |
|---|---|---|
| s03-F1 (high, FS12) | accept | `frontend-dev-flow/references/rules.md:142` FS12 is a MUST: a write with `idempotency_key` uses `@/hooks/use-command-outcome`. `use.parameter.ts` and every other settings and rbac write use the local `useUncertainWrite` (`apps/web/src/features/settings/components/uncertain-outcome.tsx:46`), which has no attempt slot, identity check, saving state, or refresh-failed state |
| s06-F1 (medium, FS12) | accept, merged into s03-F1 | Same cause: the local helper replaces the shared outcome layer. Fix: remove `useUncertainWrite` and move every idempotent write to `useCommandOutcome` |
| s05-F1 (high, FS12, DS-M07) | accept | `cancel-version-dialog.tsx:36` passes `onOpenChange` straight to `Dialog`; Escape or a backdrop click closes the form while uncertain and drops the key. Same pattern to check in every write dialog |
| s05-F2 (high, FS12, DS-M07) | accept | The route blocker of `parameter-version-form.tsx` lets "Buang" proceed while the outcome is uncertain |
| s05-F3 (medium, T22) | reject | The tests exist outside this slice: `apps/web/src/test/settings/parameter-version-form.test.tsx` (s15) and `cancel-version-dialog.test.tsx` (s14); both slices APPROVED |
| s04-F1 (low, FU04) | accept | `scope-target-filter.tsx:39` shows "Target tidak ditemukan" on a failed request; add an error state with retry |

Orchestrator error (lesson candidate): the T27 disposition F3 told the fe worker to copy `useUncertainWrite`, without a check of FS12. A disposition that names a pattern must cite the rule row that owns it.

Slices s01, s02, s08, s10, s12, s13 approved writes that use the same local helper. Their reviewers did not apply FS12; the fix covers those files too.

## Raw replies

### s01 — approval logic

```text
Verdict: APPROVED  
Summary: No high or medium findings found in the approval slice. The reviewed files follow the documented contract, permission, and decision flow; tests cover the main approval and rejection scenarios.

Findings:
- None.

Coverage: `apps/web/src/features/settings/approval/approval.functions.ts`; `approval.service.ts`; `approval.queries.ts`; `use.approval.ts`; `approval-form.schema.ts`; `approval-tabs.ts`; `approval.labels.ts`; `components/decision-error.ts`; approval tests `approval.service.test.ts`, `approval-tabs.test.ts`, `use.approval.test.tsx`, `approval-dialogs.test.tsx`, `approval-detail.test.tsx`, `approval-worklist.test.tsx`, `approval-fixtures.ts`; supporting `approve-dialog.tsx`, `reject-dialog.tsx`, `settings-keys.ts`; relevant sections of `.agents/skills/frontend-dev-flow/references/rules.md`, `docs/modules/settings/README.md`, `docs/modules/settings/ui.md`, `docs/plans/2026-12-22-settings.md`, and approval paths in `packages/contract/openapi/paths/settings.yaml`.

Limitations: I did not inspect the full track diff, generated route tree, deleted file, or backend implementation. I did not run tests or gates.
```

### s02 — approval screens

```text
Verdict: APPROVED  
Summary: [Certain] I found no high or medium issues in the approval-screen slice. The routes, permission-filtered tabs, decision controls, and dialog behavior match the documented design and contract.

Findings:
- None.

Coverage: `apps/web/src/features/settings/approval/components/approval-columns.tsx`; `apps/web/src/features/settings/approval/components/approval-detail.tsx`; `apps/web/src/features/settings/approval/components/approval-worklist.tsx`; `apps/web/src/features/settings/approval/components/approve-dialog.tsx`; `apps/web/src/features/settings/approval/components/reject-dialog.tsx`; `apps/web/src/app/(application)/system-settings/approvals/$changeId.tsx`; `apps/web/src/app/(application)/system-settings/approvals/index.tsx`; `apps/web/src/test/settings/approval-dialogs.test.tsx`; `apps/web/src/test/settings/approval-detail.test.tsx`; `apps/web/src/test/settings/approval-worklist.test.tsx`; `apps/web/src/test/settings/approval-tabs.test.ts`; `apps/web/src/test/settings/approval.service.test.ts`; `apps/web/src/test/settings/use.approval.test.tsx`; `.agents/skills/frontend-dev-flow/references/rules.md`; `docs/modules/settings/ui.md`; `docs/modules/settings/README.md`; `docs/plans/2026-12-22-settings.md`; `packages/contract/openapi/paths/settings.yaml`.

Limitations: I did not run tests or inspect the backend track. The deleted route and generated route tree were excluded as instructed.
```

### s03 — parameter logic and shared settings helpers

```text
Verdict: REVISE  
Summary: The parameter write hooks do not implement the required uncertain-outcome handling. If a write commits but its response is lost, the form can allow edits or a new attempt without preserving the original payload and key.

Findings:
- id: F1
  severity: high
  rule: FS12
  path: apps/web/src/features/settings/parameter/use.parameter.ts:76
  evidence: The create, update, and cancel mutations use `useMutation` and `commandKey.send` without the shared outcome layer. If the API commits a write but the response is lost, then the user edits and resubmits, `useCommandKey` creates a new key for the changed payload; the same effect can be applied twice. The required uncertain state must keep the form read-only and retry with the same key and payload.
  fix: Move these writes to `useCommandOutcome` with an attempt slot, identity checks, and the required uncertain and refresh-failed states. Add the FS12 cases from FQ08.

Coverage: `apps/web/src/features/settings/parameter/parameter.functions.ts`, `apps/web/src/features/settings/parameter/parameter.service.ts`, `apps/web/src/features/settings/parameter/parameter.queries.ts`, `apps/web/src/features/settings/parameter/use.parameter.ts`, `apps/web/src/features/settings/parameter/parameter-value.ts`, `apps/web/src/features/settings/parameter/parameter.labels.ts`, `apps/web/src/features/settings/parameter/version-form.schema.ts`, `apps/web/src/features/settings/settings-keys.ts`, `apps/web/src/features/settings/settings-access.ts`, `apps/web/src/features/settings/settings-feed.ts`; relevant tests: `apps/web/src/test/settings/parameter-value.test.ts`, `apps/web/src/test/settings/version-form.schema.test.ts`, `apps/web/src/test/settings/parameter.service.test.ts`, `apps/web/src/test/settings/settings-scope.test.ts`, `apps/web/src/test/settings/settings.queries.test.ts`, `apps/web/src/test/settings/use.settings.test.tsx`; reference files and contract sections cited during review.

Limitations: I did not run tests or inspect the full track diff. I did not review the generated route tree or deleted route, as instructed.
```

### s04 — parameter list and detail screens

```text
Verdict: REVISE  
Summary: The listed components follow the documented permissions and screen structure. The target picker hides request failures as “Target tidak ditemukan,” so users cannot distinguish an API error from an empty search result.

Findings:
- id: F1
  severity: low
  rule: FU04
  path: apps/web/src/features/settings/parameter/components/scope-target-filter.tsx:39
  evidence: When `targets.isLoading` is false, the picker always renders `CommandEmpty`. If the target request fails, the UI says “Target tidak ditemukan” instead of showing an error or retry action.
  fix: Render an error state when `targets.isError`, with a retry action or other recovery path.

Coverage: `apps/web/src/features/settings/parameter/components/parameter-list.tsx`, `apps/web/src/features/settings/parameter/components/parameter-columns.tsx`, `apps/web/src/features/settings/parameter/components/parameter-detail.tsx`, `apps/web/src/features/settings/parameter/components/history-table.tsx`, `apps/web/src/features/settings/parameter/components/scope-target-filter.tsx`, `apps/web/src/features/settings/parameter/components/version-table.tsx`, `apps/web/src/features/settings/parameter/components/version-columns.tsx`, `apps/web/src/features/settings/parameter/components/version-impact.tsx`, `docs/modules/settings/ui.md` (sections reviewed), `docs/modules/settings/README.md`, `.agents/skills/frontend-dev-flow/references/rules.md` (relevant rules), `docs/DESIGN.md` (design tokens reviewed).

Limitations: No test files were listed for this slice, so I could not assess test assertions.
```

### s05 — parameter version form and routes

```text
Verdict: REVISE  
Summary: The cancel dialog and version form can discard a write with an uncertain outcome through escape, backdrop, or browser navigation. The slice also contains no tests for its changed UI files, despite T22 requiring them.

Findings:
- id: F1
  severity: high
  rule: FS12 / DS-M07
  path: apps/web/src/features/settings/parameter/components/cancel-version-dialog.tsx:24
  evidence: When `write.isUncertain` is true, Escape or a backdrop click still calls `onOpenChange(false)` directly. That unmounts the form and loses the pending command identity, so the user cannot safely retry with the same idempotency key.
  fix: Route every dialog close request through the uncertain-outcome close flow. Keep the dialog mounted until the user resolves or explicitly confirms leaving the uncertain state.
- id: F2
  severity: high
  rule: FS12 / DS-M07
  path: apps/web/src/features/settings/parameter/components/parameter-version-form.tsx:80
  evidence: With a dirty form and uncertain write, browser navigation triggers the blocker. Its “Buang” confirmation calls `blocker.proceed?.()` even while the outcome is uncertain, discarding the pending command and its idempotency key.
  fix: Do not allow the ordinary unsaved-change discard flow to proceed while the write is uncertain. Keep the pending command available for retry or use the explicit uncertain-outcome close flow.
- id: F3
  severity: medium
  rule: T22 / FQ01
  path: apps/web/src/features/settings/parameter/components/parameter-version-form.tsx:1
  evidence: The slice changes the parameter version form, scope fields, value fields, cancel dialog, and four routes. The slice diff contains no test files, although plan T22 requires UI tests for the version form and cancel dialog.
  fix: Add tests covering the form’s JSON Schema field rendering, error mapping, permission-dependent scope levels, and cancel dialog behavior.

Coverage: `apps/web/src/features/settings/parameter/components/parameter-version-form.tsx`; `apps/web/src/features/settings/parameter/components/version-scope-fields.tsx`; `apps/web/src/features/settings/parameter/components/version-value-fields.tsx`; `apps/web/src/features/settings/parameter/components/cancel-version-dialog.tsx`; `apps/web/src/app/(application)/system-settings/parameters/index.tsx`; `apps/web/src/app/(application)/system-settings/parameters/$key/index.tsx`; `apps/web/src/app/(application)/system-settings/parameters/$key/versions/new.tsx`; `apps/web/src/app/(application)/system-settings/parameters/$key/versions/$versionId/edit.tsx`; `.agents/skills/frontend-code-review/SKILL.md`; `.agents/skills/frontend-dev-flow/references/rules.md` (first 150 lines); `docs/modules/settings/ui.md`; `docs/modules/settings/README.md`; `docs/plans/2026-12-22-settings.md`; `docs/DESIGN.md` (first 150 lines and referenced DS sections).

Limitations: I did not run checks or inspect other track files. The full track may contain tests, but none appear in the supplied slice diff.
```

### s06 — shared settings components and scope targets

```text
Verdict: REVISE  
Summary: [Certain] The slice follows the contract typing and BFF call pattern. `useUncertainWrite` does not meet the required uncertain-write state handling.

Findings:
- id: F1
  severity: medium
  rule: FS12
  path: apps/web/src/features/settings/components/uncertain-outcome.tsx:46
  evidence: The helper tracks only `isUncertain` and returns `{ uncertain: true }` or `{ uncertain: false; result }`. For a write with an `idempotency_key`, it does not track the attempt key or identity, preserve and enforce the same payload on retry, or represent saving, confirmed failure, and refresh failure states required by FS12.
  fix: Use the shared command outcome layer for idempotent writes, or expand this helper to enforce FS12’s attempt, identity, payload, and outcome transitions.

Coverage: `apps/web/src/features/settings/components/feed-state.tsx`, `apps/web/src/features/settings/components/impact-summary.tsx`, `apps/web/src/features/settings/components/settings-shell.tsx`, `apps/web/src/features/settings/components/uncertain-outcome.tsx`, `apps/web/src/features/settings/components/write-error.ts`, `apps/web/src/features/settings/scope-target/scope-target.functions.ts`, `apps/web/src/features/settings/scope-target/scope-target.queries.ts`, `apps/web/src/features/settings/scope-target/scope-target.service.ts`, `apps/web/src/features/settings/scope-target/use.scope-target.ts`; reviewed relevant excerpts from `.agents/skills/frontend-dev-flow/references/rules.md`, `docs/modules/settings/README.md`, `docs/modules/settings/ui.md`, `docs/plans/2026-12-22-settings.md`, `docs/DESIGN.md`, and `packages/contract/openapi/paths/settings.yaml`; reviewed `/tmp/settings-module/cr-fe/s06.diff` for context.

Limitations: I did not inspect the full track diff or generated route tree, as instructed. No test files were listed in this slice.
```

### s07 — lookups, route shell, sidebar, contract types, URL schemas

```text
Verdict: APPROVED  
Summary: No open high or medium findings in this slice. The lookup calls, route guards, sidebar permissions, contract aliases, and URL schemas match the reviewed contract and settings documentation.

Findings:
- None.

Coverage: `apps/web/src/features/settings/lookup/lookup.functions.ts`; `apps/web/src/features/settings/lookup/lookup.queries.ts`; `apps/web/src/features/settings/lookup/lookup.service.ts`; `apps/web/src/features/settings/lookup/use.lookup.ts`; `apps/web/src/app/(application)/system-settings/index.tsx`; `apps/web/src/app/(application)/system-settings/route.tsx`; `apps/web/src/components/layout/sidebar.config.ts`; `apps/web/src/lib/contract-types.ts`; `packages/shared/src/settings/search.schema.ts`

Limitations: I did not run tests or inspect generated `apps/web/src/routeTree.gen.ts`, as instructed. Backend implementation remains in progress and was not reviewed; the frontend was checked against the OpenAPI spec.
```

### s08 — master data logic and forms

```text
Verdict: APPROVED  
Summary: I found no high or medium findings in the master data logic and forms slice. Service calls match the contract-shaped arguments, and create mutations route through the command key.

Findings:
- None.

Coverage: `apps/web/src/features/settings/master-data/master-data.functions.ts`; `master-data.service.ts`; `master-data.queries.ts`; `use.master-data.ts`; `master-data.labels.ts`; `time-zones.ts`; `components/company-filter.tsx`; `components/company-form.tsx`; `components/location-form.tsx`; `components/reference-item-form.tsx`; `apps/web/src/test/settings/master-data.service.test.ts`; `apps/web/src/test/settings/use.master-data.test.tsx`; `.agents/skills/frontend-dev-flow/references/rules.md`; `docs/modules/settings/ui.md`; `docs/modules/settings/README.md`; `docs/DESIGN.md`; `docs/plans/2026-12-22-settings.md` (relevant task and references).

Limitations: I did not run tests or inspect the backend implementation. The review is limited to this frontend slice and its listed references.
```

### s09 — master data screens

```text
Verdict: APPROVED
Summary: No high or medium findings in the master data screen slice. The implementation matches the reviewed UI requirements for list switching, filtering, company permission gating, row actions, and panel behavior.

Findings:
- None.

Coverage: `apps/web/src/features/settings/master-data/components/master-data-columns.tsx`; `apps/web/src/features/settings/master-data/components/master-data-list.tsx`; `apps/web/src/features/settings/master-data/components/master-data-panel-frame.tsx`; `apps/web/src/features/settings/master-data/components/master-data-panel.tsx`; `apps/web/src/features/settings/master-data/components/master-data-table.tsx`; `apps/web/src/features/settings/master-data/components/master-data-views.tsx`; `apps/web/src/app/(application)/system-settings/master-data/$list.tsx`; `apps/web/src/test/settings/master-data-list.test.tsx`; `docs/modules/settings/README.md`; `docs/modules/settings/ui.md`; `docs/plans/2026-12-22-settings.md`; `.agents/skills/frontend-dev-flow/references/rules.md`; `.agents/skills/frontend-dev-flow/references/anti-patterns.md`; `docs/DESIGN.md`.

Limitations: I did not review the backend track, generated route tree, or files outside this slice.
```

### s10 — workflow logic and screens

```text
Verdict: APPROVED  
Summary: I found no high or medium findings in this slice. The workflow screens, permission gates, form behavior, contract types, and idempotency handling match the reviewed requirements.

Findings:
- None.

Coverage: `apps/web/src/features/settings/workflow/workflow.functions.ts`; `workflow.service.ts`; `workflow.queries.ts`; `use.workflow.ts`; `workflow-form.schema.ts`; `components/workflow-columns.tsx`; `components/workflow-detail.tsx`; `components/workflow-list.tsx`; `components/workflow-step-fields.tsx`; `components/workflow-version-columns.tsx`.

Limitations: I did not run tests or inspect the excluded generated file. Backend implementation remains in progress, so this review checks the frontend against the OpenAPI contract and the supplied documentation.
```

### s11 — workflow form, workflow routes, template logic

```text
Verdict: APPROVED  
Summary: No high or medium findings. The reviewed routes, workflow form, and template data layers match the stated permission, contract, and idempotency requirements.

Findings:
- None.

Coverage: `apps/web/src/features/settings/workflow/components/workflow-version-form.tsx`; `apps/web/src/app/(application)/system-settings/workflows/index.tsx`; `apps/web/src/app/(application)/system-settings/workflows/$key/index.tsx`; `apps/web/src/app/(application)/system-settings/workflows/$key/versions/new.tsx`; `apps/web/src/features/settings/template/template.functions.ts`; `apps/web/src/features/settings/template/template.service.ts`; `apps/web/src/features/settings/template/template.queries.ts`; `apps/web/src/features/settings/template/use.template.ts`; `apps/web/src/features/settings/template/template.labels.ts`; `apps/web/src/test/settings/workflow-version-form.test.tsx`; `apps/web/src/test/settings/workflow-template.service.test.ts`; `apps/web/src/test/settings/use.settings.test.tsx`; relevant sections of `.agents/skills/frontend-dev-flow/references/rules.md`, `docs/modules/settings/ui.md`, `docs/modules/settings/README.md`, `docs/DESIGN.md`, and `docs/plans/2026-12-22-settings.md`.

Limitations: I did not run tests or inspect the generated route tree, deleted file, or full track diff. The template text rendering path is outside this slice.
```

### s12 — template screens and account company access data layer

```text
Verdict: APPROVED  
Summary: No high or medium findings found in this slice. The reviewed template screens and account company access data layer match the cited permissions, screen behavior, and plan requirements.

Findings:
- None.

Coverage: `apps/web/src/features/settings/template/components/template-detail.tsx`; `apps/web/src/features/settings/template/components/template-list.tsx`; `apps/web/src/features/settings/template/components/template-version-panel.tsx`; `apps/web/src/app/(application)/system-settings/templates/index.tsx`; `apps/web/src/app/(application)/system-settings/templates/$key/index.tsx`; `apps/web/src/features/rbac/account/account.functions.ts`; `apps/web/src/features/rbac/account/account.queries.ts`; `apps/web/src/features/rbac/account/account.service.ts`; `apps/web/src/features/rbac/account/use.account.ts`; `apps/web/src/test/settings/template-detail.test.tsx`; `apps/web/src/test/rbac/use.account-companies.test.tsx`; `apps/web/src/test/rbac/account-companies.service.test.ts`; relevant sections of `.agents/skills/frontend-dev-flow/references/rules.md`, `docs/modules/settings/ui.md`, `docs/modules/settings/README.md`, `docs/plans/2026-12-22-settings.md`, and `docs/DESIGN.md`.

Limitations: I did not run tests. I did not inspect the excluded generated route tree, deleted file, or full track diff. Backend implementation remains in progress; this review used the frontend contract and supplied design references.
```

### s13 — company access dialog and its tests

```text
Verdict: APPROVED
Summary: No actionable findings in this slice. The account company access UI is permission-gated, and the dialog’s retry path preserves the request key and payload after an uncertain outcome.

Findings:
- None.

Coverage: `apps/web/src/features/rbac/role/components/company-access-dialog.tsx`; `apps/web/src/features/rbac/role/components/role-account-section.tsx`; `apps/web/src/test/rbac/account-companies.service.test.ts`; `apps/web/src/test/rbac/company-access-dialog.test.tsx`; `apps/web/src/test/rbac/role-account-section.test.tsx`; `apps/web/src/test/rbac/use.account-companies.test.tsx`; `apps/web/src/test/layout/sidebar.permissions.test.ts`; relevant sections of `.agents/skills/frontend-dev-flow/references/rules.md`, `docs/modules/settings/ui.md`, `docs/modules/settings/README.md`, `docs/plans/2026-12-22-settings.md`, and `docs/DESIGN.md`; permission-gating call site in `apps/web/src/features/rbac/role/components/role-sheet.tsx`.

Limitations: I did not run tests or inspect the full track diff. Backend work is still in progress; this review is limited to the listed frontend slice and its references.
```

### s14 — approval tests

```text
Verdict: APPROVED  
Summary: **[Certain]** The slice tests match the approval behaviors and assertions specified in the plan and module docs. I found no open high or medium issues.

Findings:
- None.

Coverage: apps/web/src/test/settings/approval-detail.test.tsx; apps/web/src/test/settings/approval-dialogs.test.tsx; apps/web/src/test/settings/approval-fixtures.ts; apps/web/src/test/settings/approval-tabs.test.ts; apps/web/src/test/settings/approval-worklist.test.tsx; apps/web/src/test/settings/approval.service.test.ts; apps/web/src/test/settings/use.approval.test.tsx; apps/web/src/test/settings/cancel-version-dialog.test.tsx; apps/web/src/test/settings/lookup.service.test.ts; .agents/skills/frontend-dev-flow/references/rules.md; docs/modules/settings/README.md; docs/modules/settings/ui.md; docs/plans/2026-12-22-settings.md

Limitations: I reviewed this approval-test slice only. I did not assess implementation files, the full track diff, runtime behavior, or the in-progress backend track.
```

### s15 — parameter and settings tests

```text
Verdict: APPROVED  
Summary: No actionable findings in the reviewed slice. The tests cover the relevant parameter behavior, permission cases, and idempotency scenarios against the stated UI and plan criteria.

Findings:
- None.

Coverage: `apps/web/src/test/settings/parameter-detail.test.tsx`; `parameter-list.test.tsx`; `parameter-value.test.ts`; `parameter-version-form.test.tsx`; `parameter.service.test.ts`; `version-form.schema.test.ts`; `settings-scope.test.ts`; `settings.queries.test.ts`; `use.settings.test.tsx`; `success-toasts.test.tsx`; `.agents/skills/frontend-dev-flow/references/rules.md`; `docs/modules/settings/ui.md`; `docs/modules/settings/README.md`; `docs/plans/2026-12-22-settings.md`.

Limitations: Reviewed only the listed test slice and its references. I did not assess the full frontend track diff, generated route tree, or the backend track.
```

### s16 — master data, workflow, template, route tests

```text
Verdict: APPROVED  
Summary: No high or medium findings were supported by the reviewed slice. The tests and parity allowlist align with the relevant plan and UI requirements.

Findings:
- None.

Coverage: `apps/web/src/test/settings/master-data-list.test.tsx`; `apps/web/src/test/settings/master-data.service.test.ts`; `apps/web/src/test/settings/use.master-data.test.tsx`; `apps/web/src/test/settings/template-detail.test.tsx`; `apps/web/src/test/settings/workflow-detail.test.tsx`; `apps/web/src/test/settings/workflow-template.service.test.ts`; `apps/web/src/test/settings/workflow-version-form.test.tsx`; `apps/web/src/test/system-settings/routes.test.ts`; `packages/shared/src/settings/search.schema.test.ts`; `scripts/parity/allowlist.ts`; relevant sections of `.agents/skills/frontend-dev-flow/references/rules.md`, `docs/modules/settings/ui.md`, `docs/modules/settings/README.md`, `docs/DESIGN.md`, and `docs/plans/2026-12-22-settings.md`.

Limitations: I did not inspect the full track diff, generated route tree, backend worktree, or source files outside this slice.
```

