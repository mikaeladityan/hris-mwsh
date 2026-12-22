# Settings CODE review, track fe, round 2

- Stage: CODE (per-track loop, Full tier), round 2 (delta only)
- Reviewed commit: `4fd07a2`; last reviewed SHA `a03864d`; delta 50 files
- Reviewer: Codex CLI, `gpt-6-luna`, effort `high`, `codex exec -s read-only`, `cli` transport
- Author: Claude Code (`claude:sonnet` workers)
- Prompt: `/tmp/settings-module/cr-fe2/common.txt` filled per slice; 7 slices; previous record `docs/reviews/2026-12-22-settings-code-fe-r1.md`
- Process note: the first run started no slice (the runner glob still named `spec-s*`); the rerun ran all 7

## Result

| Slice | Scope | Files | Verdict | High | Medium | Low |
|---|---|---|---|---|---|---|
| r01 | shared outcome hooks and settings command wrapper | 8 | REVISE | 0 | 1 | 0 |
| r02 | parameter writes | 7 | REVISE | 1 | 1 | 0 |
| r03 | approval writes | 7 | REVISE | 0 | 1 | 0 |
| r04 | master data writes | 9 | REVISE | 1 | 1 | 0 |
| r05 | workflow, template, and company access writes | 8 | REVISE | 0 | 1 | 0 |
| r06 | write outcome and form tests | 10 | REVISE | 0 | 1 | 0 |
| r07 | rbac hook test | 1 | REVISE | 0 | 1 | 0 |

Round 1 fixes: s03-F1, s06-F1, s05-F1, s04-F1 fixed in every slice that names them. s05-F2: see r02-F1 below.

Round verdict: REVISE (2 high, 7 medium before disposition).

## Disposition

| Finding | Decision | Reason |
|---|---|---|
| r02-F1 (high, FS12, DS-M07) | reject | `docs/DESIGN.md:705-706` DS-M07: "A close asks 'Tutup tanpa memastikan status?' with the verbs 'Tutup' and 'Batal'." The blocker asks that question while uncertain (`parameter-version-form.tsx:150-175`); the attempt is dropped only after the user confirms "Tutup". Round 1 s05-F2 named this close flow as an accepted fix |
| r04-F1 (high, FS12) | reject | `useSettingsCommand` calls `useSessionCommand` (`apps/web/src/hooks/use-session-command.ts`), which calls `useCommandOutcome`. The master data writes use the shared layer through that wrapper |
| r01-F1, r06-F1, r07-F1 (medium, FQ08) | accept | The wrapper test, the company access dialog test, and the company access hook test miss FQ08 paths: a rejected resend (429, generic 422) in the wrapper test; an identity change while a resend waits offline (zero requests); a refresh that fails or stays paused |
| r02-F2, r03-F1, r04-F2, r05-F1 (medium, FQ08) | accept in part | Most paths are covered per write outside these slices: `apps/web/src/test/settings/settings-write-outcome.test.tsx:253-390` runs rejection, lost answer and Kirim Ulang, 429 and generic 422, identity change, refresh failure, and invalidation for 13 writes (approve and reject included). Real gap: no write tests the offline-paused resend with an identity change (`onlineManager` is imported but never set offline) or a paused refresh. Fix: add both cases to the shared `describe.each` |

Candidate lesson: a reviewer slice that holds a hook but not its parametrized test reports missing coverage. Name the shared test file in every slice that holds a write hook.

## Raw replies

### r01 — shared outcome hooks and settings command wrapper

```text
Verdict: REVISE  
Summary: The accepted FS12 and DS-M07 fixes in this slice are present. The session wrapper tests omit two required FQ08 paths: a rejected resend and an identity change while a send waits offline.

Round 1 fixes: s03-F1 fixed (`apps/web/src/features/settings/settings-command.ts:3`); s06-F1 fixed (`apps/web/src/features/settings/settings-command.ts:3`); s05-F1 fixed (`apps/web/src/hooks/use-panel-guard.ts:43`); s05-F2 fixed (`apps/web/src/hooks/use-panel-guard.ts:29`); s04-F1 n/a (scope target filter is outside this slice).

Findings:
- id: F1
  severity: medium
  rule: FQ08
  path: apps/web/src/test/hooks/use.session-command.test.tsx:33
  evidence: The wrapper tests cover a successful resend and identity changes before resend, but do not assert that a rejected resend (429 or generic 422) keeps the attempt uncertain, or that an offline queued resend followed by an identity change sends zero requests.
  fix: Add wrapper tests for a rejected resend that preserves the attempt and blocks a new payload, and for an offline queued resend whose identity changes before it sends.

Coverage: `apps/web/src/hooks/use-session-command.ts`; `apps/web/src/hooks/use-panel-guard.ts`; `apps/web/src/features/settings/settings-command.ts`; `apps/web/src/features/settings/settings-keys.ts`; `apps/web/src/features/settings/components/uncertain-outcome.tsx`; `apps/web/src/features/settings/components/locked-by-other-notice.tsx`; `apps/web/src/test/hooks/use.session-command.test.tsx`; `apps/web/src/test/hooks/use-panel-guard.test.tsx`; `apps/web/src/hooks/use-command-outcome.ts`; `apps/web/src/test/hooks/use.command-outcome.test.tsx`; `.agents/skills/frontend-dev-flow/references/rules.md` rows FS10, FS12, FQ08, FT05, FA03; `.agents/skills/frontend-testing/references/patterns.md` section “Mutation outcome”; `/tmp/settings-module/cr-fe/r1-record.md`; `/tmp/settings-module/cr-fe2/r01.diff`.

Limitations: I did not run tests or inspect files outside the listed slice and references.
```

### r02 — parameter writes

```text
Verdict: REVISE
Summary: The shared outcome layer and target filter error state are in place. The version form still lets the uncertain-outcome confirmation navigate away and unmount the only attempt slot; the write tests also miss required FQ08 paths.

Round 1 fixes: s03-F1: fixed (`apps/web/src/features/settings/parameter/use.parameter.ts:69`); s06-F1: fixed (`apps/web/src/features/settings/parameter/use.parameter.ts:69`); s05-F1: fixed (`apps/web/src/features/settings/parameter/components/cancel-version-dialog.tsx:51`); s05-F2: not fixed (`apps/web/src/features/settings/parameter/components/parameter-version-form.tsx:163`); s04-F1: fixed (`apps/web/src/features/settings/parameter/components/scope-target-filter.tsx:46`)

Findings:
- id: F1
  severity: high
  rule: FS12 / DS-M07
  path: apps/web/src/features/settings/parameter/components/parameter-version-form.tsx:163
  evidence: When the route blocker is active and the outcome is uncertain, confirming “Tutup” calls `closeAnyway`; `closeAnyway` calls `blocker.proceed?.()`. Navigation unmounts `ParameterVersionForm`, which owns the attempt slot, so the uncertain payload and key are lost.
  fix: Keep the attempt slot mounted across navigation, or prevent proceeding while uncertain. Do not let confirming the close discard the only recoverable attempt.
- id: F2
  severity: medium
  rule: FQ08
  path: apps/web/src/test/settings/parameter-version-form.test.tsx:294
  evidence: The version form tests cover the lost answer and same-key resend, but not all required paths for this write: rejected resend with generic 422, identity change before resend including an offline-paused send, and commit followed by failed or paused refresh. The cancel dialog tests likewise cover only a 429 resend rejection (`cancel-version-dialog.test.tsx:181`).
  fix: Add the missing FQ08 assertions for each parameter write, including cancel and create/correct writes.

Coverage: `apps/web/src/features/settings/parameter/use.parameter.ts`; `apps/web/src/features/settings/parameter/components/parameter-version-form.tsx`; `apps/web/src/features/settings/parameter/components/cancel-version-dialog.tsx`; `apps/web/src/features/settings/parameter/components/parameter-detail.tsx`; `apps/web/src/features/settings/parameter/components/version-table.tsx`; `apps/web/src/features/settings/parameter/components/scope-target-filter.tsx`; `apps/web/src/test/settings/scope-target-filter.test.tsx`; relevant FS10, FS12, FQ08, FT05, and FA03 rules; mutation outcome pattern; `use-command-outcome.ts` and its tests; referenced module docs, plan, round 1 record, and slice diff.

Limitations: I did not run tests or gates.
```

### r03 — approval writes

```text
Verdict: REVISE  
Summary: The approval and rejection writes now use the shared outcome layer and preserve uncertain attempts when dialogs close. FQ08 coverage is incomplete: neither write tests identity changes or failed refreshes, and rejection lacks a rejected resend test.

Round 1 fixes: s03-F1: fixed, apps/web/src/features/settings/approval/use.approval.ts:43; s06-F1: fixed, apps/web/src/features/settings/approval/use.approval.ts:43; s05-F1: fixed, apps/web/src/features/settings/approval/components/approve-dialog.tsx:60 and apps/web/src/features/settings/approval/components/reject-dialog.tsx:45; s05-F2: n/a, route blocker is outside this slice; s04-F1: n/a, scope target filter is outside this slice.

Findings:
- id: F1
  severity: medium
  rule: FQ08
  path: apps/web/src/test/settings/approval-dialogs.test.tsx:181
  evidence: The approval tests cover a 429 resend, but neither approval nor rejection tests change identity before a resend, simulate an offline resend, or verify that a failed refresh keeps success and shows the saved-but-stale notice. Rejection also has no rejected-resend test. These are required paths for each write hook; the existing hook tests only check success toasts.
  fix: Add FQ08 coverage for both writes: identity change before resend, offline resend followed by identity change with zero further requests, rejected resend, and failed or paused refresh after commit.

Coverage: apps/web/src/features/settings/approval/use.approval.ts; apps/web/src/features/settings/approval/components/approval-detail.tsx; apps/web/src/features/settings/approval/components/approve-dialog.tsx; apps/web/src/features/settings/approval/components/reject-dialog.tsx; apps/web/src/test/settings/approval-detail.test.tsx; apps/web/src/test/settings/approval-dialogs.test.tsx; apps/web/src/test/settings/use.approval.test.tsx; .agents/skills/frontend-dev-flow/references/rules.md (FA03, FA04, FT05, FS10, FS12, FQ08); apps/web/src/hooks/use-command-outcome.ts; apps/web/src/test/hooks/use.command-outcome.test.tsx; .agents/skills/frontend-testing/references/patterns.md (“Mutation outcome”); /tmp/settings-module/cr-fe/r1-record.md; /tmp/settings-module/cr-fe2/r03.diff

Limitations: I did not run tests or gates.
```

### r04 — master data writes

```text
Verdict: REVISE  
Summary: The close and navigation guards now preserve an uncertain attempt. The master data write still uses the settings-local command layer instead of the required shared outcome layer, and its tests do not cover the required outcome paths.

Round 1 fixes: s03-F1: not fixed (`apps/web/src/features/settings/master-data/use.master-data.ts:19`); s06-F1: not fixed (`apps/web/src/features/settings/master-data/use.master-data.ts:19`); s05-F1: fixed (`apps/web/src/features/settings/master-data/components/master-data-panel-frame.tsx:45`); s05-F2: fixed (`apps/web/src/features/settings/master-data/components/master-data-panel-frame.tsx:45`); s04-F1: n/a (scope target filter is outside this slice).

Findings:
- id: F1
  severity: high
  rule: FS12
  path: apps/web/src/features/settings/master-data/use.master-data.ts:19
  evidence: The panel writes use `useSettingsCommand` from `../settings-command`, not `@/hooks/use-command-outcome`. For example, a create whose response is lost must preserve the same key and payload through resend, identity checks, and refresh failure; this slice does not use the required shared layer.
  fix: Move master data panel writes and their attempt slot to `useCommandOutcome` and the shared slot API. Preserve the current panel ownership and close behavior.

- id: F2
  severity: medium
  rule: FQ08
  path: apps/web/src/test/settings/use.master-data.test.tsx:33
  evidence: The write hook tests cover success toasts and delete errors, but do not assert the required paths for each panel write: server rejection, lost answer and same-key/payload replay, rejected resend, identity change before resend (including offline wait), and refresh failure. The list test exercises some uncertain UI behavior, but does not establish those hook paths for each write.
  fix: Add FQ08 outcome tests for company, location, and reference-item create and update writes, including the required UI hand-off behavior.

Coverage: `apps/web/src/features/settings/master-data/use.master-data.ts`; `apps/web/src/features/settings/master-data/components/master-data-panel-frame.tsx`; `apps/web/src/features/settings/master-data/components/master-data-panel.tsx`; `apps/web/src/features/settings/master-data/components/master-data-views.tsx`; `apps/web/src/features/settings/master-data/components/company-form.tsx`; `apps/web/src/features/settings/master-data/components/location-form.tsx`; `apps/web/src/features/settings/master-data/components/reference-item-form.tsx`; `apps/web/src/test/settings/master-data-list.test.tsx`; `apps/web/src/test/settings/use.master-data.test.tsx`; supplied round-one record and round-two deltas; relevant FS10, FS12, FQ08, and mutation outcome reference sections.

Limitations: I could not check the shared outcome test reference because the supplied path `apps/web/src/test/hooks/use.command.outcome.test.tsx` does not exist. I did not run tests or inspect files outside the requested review scope.
```

### r05 — workflow, template, and company access writes

```text
Verdict: REVISE  
Summary: [Certain] The workflow, template, and company-access writes now use the shared outcome layer, and the uncertain-close paths preserve the attempt. The delta adds no confirmed defect, but it does not add the per-write FQ08 outcome tests required for these changed writes.

Round 1 fixes: s03-F1: fixed (`apps/web/src/features/settings/workflow/use.workflow.ts:50`, `apps/web/src/features/settings/template/use.template.ts:50`, `apps/web/src/features/rbac/account/use.account.ts:77`); s06-F1: fixed (same paths); s05-F1: fixed (`apps/web/src/features/settings/template/components/template-version-panel.tsx:100`, `apps/web/src/features/rbac/role/components/company-access-dialog.tsx:84`); s05-F2: fixed (`apps/web/src/features/settings/workflow/components/workflow-version-form.tsx:77`); s04-F1: n/a (its scope-target filter is outside this slice’s file list and supplied slice delta).

Findings:
- id: F1
  severity: medium
  rule: FQ08
  path: apps/web/src/features/settings/workflow/use.workflow.ts:50
  evidence: The delta changes three writes to use the outcome layer, but adds no per-write tests. FQ08 requires each write hook to assert server rejection, lost-answer replay with the same path/body/key, rejected resend, identity change, and refresh failure; the shared hook tests do not exercise these feature writes.
  fix: Add outcome tests for the workflow-version, template-version, and company-access writes, including their feature-level payloads and service calls.

Coverage: `apps/web/src/features/settings/workflow/use.workflow.ts`; `apps/web/src/features/settings/workflow/workflow-form.schema.ts`; `apps/web/src/features/settings/workflow/components/workflow-version-form.tsx`; `apps/web/src/features/settings/template/use.template.ts`; `apps/web/src/features/settings/template/components/template-version-panel.tsx`; `apps/web/src/features/rbac/account/use.account.ts`; `apps/web/src/features/rbac/role/components/company-access-dialog.tsx`; `apps/web/src/features/rbac/role/components/role-account-section.tsx`; `.agents/skills/frontend-dev-flow/references/rules.md`; `apps/web/src/hooks/use-command-outcome.ts`; `apps/web/src/test/hooks/use.command-outcome.test.tsx`; `.agents/skills/frontend-testing/references/patterns.md`; `/tmp/settings-module/cr-fe2/r05.diff`; `/tmp/settings-module/cr-fe/r1-record.md`.

Limitations: I did not run tests or gates. I did not inspect tests for the three feature writes because they were not listed in the slice files.
```

### r06 — write outcome and form tests

```text
Verdict: REVISE  
Summary: The uncertain close and navigation scenarios are covered in the slice. The company access write is missing required outcome-path coverage: identity change and refresh failure.

Round 1 fixes: s03-F1: fixed, except company access lacks full FQ08 coverage; s06-F1: fixed, except company access lacks full FQ08 coverage; s05-F1: fixed, `apps/web/src/test/settings/cancel-version-dialog.test.tsx:173`; s05-F2: fixed, `apps/web/src/test/settings/parameter-version-form.test.tsx:390`; s04-F1: n/a, the scope target filter is outside this slice.

Findings:
- id: F1
  severity: medium
  rule: FQ08 / FS12
  path: apps/web/src/test/rbac/company-access-dialog.test.tsx:218
  evidence: The company access write tests cover a lost answer, resend, and some resend failures, but not identity change or refresh failure. For example, if `replaceCompanies` succeeds and the dependent refresh fails, these tests do not assert that the outcome remains successful and shows the stale-data notice.
  fix: Add company access cases for identity change before resend and refresh failure after commit.

Coverage: `apps/web/src/test/settings/settings-write-outcome.test.tsx`; `apps/web/src/test/settings/parameter-version-form.test.tsx`; `apps/web/src/test/settings/cancel-version-dialog.test.tsx`; `apps/web/src/test/settings/parameter-detail.test.tsx`; `apps/web/src/test/settings/workflow-version-form.test.tsx`; `apps/web/src/test/settings/template-detail.test.tsx`; `apps/web/src/test/settings/success-toasts.test.tsx`; `apps/web/src/test/settings/use.settings.test.tsx`; `apps/web/src/test/rbac/company-access-dialog.test.tsx`; `apps/web/src/test/rbac/role-account-section.test.tsx`; relevant rows in `.agents/skills/frontend-dev-flow/references/rules.md`; `apps/web/src/hooks/use-command-outcome.ts`; `apps/web/src/test/hooks/use.command-outcome.test.tsx`; “Mutation outcome” in `.agents/skills/frontend-testing/references/patterns.md`; `/tmp/settings-module/cr-fe/r1-record.md`; `/tmp/settings-module/cr-fe2/r06.diff`.

Limitations: I reviewed only the supplied slice and round 1 record. I did not run tests or inspect files outside the slice except the listed references.
```

### r07 — rbac hook test

```text
Verdict: REVISE  
Summary: [Certain] The tests cover the main outcome paths, key reuse, and refresh failure. They do not cover FQ08’s offline resend case, where identity changes while the send waits and must produce zero requests.

Round 1 fixes: s03-F1: fixed, apps/web/src/test/rbac/use.account-companies.test.tsx:63; s06-F1: fixed, apps/web/src/test/rbac/use.account-companies.test.tsx:63; s05-F1: n/a; s05-F2: n/a; s04-F1: n/a

Findings:
- id: F1
  severity: medium
  rule: FQ08
  path: apps/web/src/test/rbac/use.account-companies.test.tsx:131
  evidence: The identity-change test changes identity before calling `resend()`. It does not set the network offline, start a resend, change identity while that resend waits, and then verify zero additional service calls. That required offline path could regress without this test detecting it.
  fix: Add the offline resend scenario from the Mutation outcome pattern: start resend offline, change identity, restore connectivity, and assert the service call count stays unchanged.

Coverage: `apps/web/src/test/rbac/use.account-companies.test.tsx`; `.agents/skills/frontend-dev-flow/references/rules.md` (FA03, FT05, FS10, FS12, FQ08); `apps/web/src/hooks/use-command-outcome.ts`; `apps/web/src/test/hooks/use.command-outcome.test.tsx`; `.agents/skills/frontend-testing/references/patterns.md` (“Mutation outcome”); `/tmp/settings-module/cr-fe/r1-record.md`; `/tmp/settings-module/cr-fe2/r07.diff`

Limitations: I did not inspect other slices or run tests. The UI hand-off, dialog close, navigation blocker, and scope target error-state fixes are outside this slice.
```

