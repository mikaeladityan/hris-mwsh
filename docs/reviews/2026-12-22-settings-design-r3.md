# Review: settings — DESIGN r3

Stage: DESIGN · Reviewer: codex:gpt-6-luna medium (user choice after r2), `cli` row (`codex exec -s read-only`, Codex 0.179.0) · Reviewed commit: 1e5aa46 · Date: 2026-12-22

Five slices of 1–2 files, read in chunks of 120 lines. Every slice read its range and answered REVISE.

## Slice 1 reply

```text
Verdict: REVISE  
Summary: The requirements contain a material conflict about which scope levels require the all-companies key, and several stated acceptance tests do not verify their linked rules. [Certain] The named architecture decision supports the company access model but does not resolve those requirement gaps.

Findings:
- id: F1
  severity: medium
  rule: -
  path: docs/modules/settings/README.md:104
  evidence: BR27 says global, division, position, and employee type scopes need the all-companies key. D5, however, says the key is required for `global`, `division`, `position`, or `employee_type`, while `employee` is also omitted from both lists despite the seven-level scope at line 139. The rules and D5 leave employee-scope authorization unspecified.
  fix: State explicitly whether employee scope requires the all-companies key or follows the employee’s company access scope, then align BR27 and its AC.
- id: F2
  severity: medium
  rule: -
  path: docs/modules/settings/README.md:227
  evidence: AC34 links to BR28 but tests only that a key holder can read values for a later-created company. BR28 says the key covers every company; it does not specify read permission, and AC34 does not test changing values or newly created company scope.
  fix: Make the criterion match BR28’s defined behavior, or revise BR28 to explicitly cover reads and add a separate criterion for writes if required.
- id: F3
  severity: medium
  rule: -
  path: docs/modules/settings/README.md:224
  evidence: AC32 links to BR26’s read-and-change restriction but only tests reading or submitting a location value; it does not verify access to pending changes or master data covered by BR26.
  fix: Add criteria for each protected resource class, or narrow BR26 and name the omitted checks.
- id: F4
  severity: medium
  rule: -
  path: docs/modules/settings/README.md:234
  evidence: AC39 links to BR33, which covers division and position scopes. The criterion tests only division scope, leaving position behavior untested.
  fix: Add a position-scope criterion or explicitly name a check that covers it.

Coverage: `docs/modules/settings/README.md` 1–120, 121–240, 241–357; `docs/architecture/0035-company-access-scope.md` Decision section; `.agents/skills/backend-dev-flow/references/rules.md` (S11, D09, D12–D14).
Limitations: Reviewed the requested requirements slice and reference decision. Did not inspect other module documents or implementation. No approval/medium findings remain; no subsidiary names, internal numbers, or personal data identified in the reviewed slice.
```

## Slice 2 reply

```text
Verdict: REVISE  
Summary: The slice has conflicting floorplan and action decisions. Several screens also lack the required floorplan or do not follow the named action-label rules.

Findings:
- id: F1
  severity: medium
  rule: DS-F04
  path: docs/modules/settings/ui.md:16
  evidence: The template detail is called an “Object page” with a “Side panel,” while the version form is elsewhere described as an object page. DS-F04 requires create and edit forms with one group and eight fields or fewer to use a side panel. The design should identify the panel as the form floorplan and keep the detail screen’s floorplan distinct.
  fix: Clarify which screen uses the side panel and name the version form’s floorplan accordingly.
- id: F2
  severity: medium
  rule: DS-W01
  path: docs/modules/settings/ui.md:18
  evidence: The master-data form says “+ Tambah” but its finishing action is “Simpan” in the flow at line 83. DS-W01 requires a create form’s finishing action to repeat its create verb, “Tambah” or “Buat.”
  fix: Use “Tambah” for the create action and reserve “Simpan” for edits.
- id: F3
  severity: medium
  rule: DS-F04
  path: docs/modules/settings/ui.md:18
  evidence: The master-data side panel says “at most 6 fields, one group,” which matches DS-F04, but the Elements range does not specify the form’s data, endpoint, permission, and AC. Its create/edit actions also remain combined in the flow as “Tambah or Simpan.”
  fix: Add the master-data Elements rows with data, endpoint, permission, and AC, and specify separate create and edit labels.
- id: F4
  severity: medium
  rule: DS-F01
  path: docs/modules/settings/ui.md:23
  evidence: The approvals worklist has a named floorplan, but the screen designs for approval detail, workflow list/detail/form, templates list/detail, master data, and the company access dialog are only in the screen-decision table; their Elements rows are absent from the reviewed range.
  fix: Add floorplans and Elements rows for each screen in the applicable UI slices, including the endpoint, permission, and AC per element.
- id: F5
  severity: low
  rule: DS-F02
  path: docs/modules/settings/ui.md:136
  evidence: The parameter list is called “infinite,” while the row endpoint includes `page&take` and DS-G01 distinguishes paged mode as URL state. The loading behavior cannot be determined from those terms.
  fix: State the list loading mode consistently and specify its URL behavior.

Coverage: `docs/modules/settings/ui.md` lines 1–120 and 121–222; `docs/DESIGN.md` lines 547–667 and 668–737; `docs/modules/settings/README.md` lines 100–120; `apps/web/src/components/layout/sidebar.config.ts` lines 55–95.  
Limitations: The rule catalog check was not possible because the catalog path was not included in the slice references; later UI slices were not reviewed.
```

## Slice 3 reply

```text
Verdict: REVISE  
Summary: [Certain] The permission matrix has multiple blank cells, and its account-access rows conflict with the listed role permissions. Several screen states also lack the required screen-specific empty case.

Findings:
- id: F1
  severity: medium
  rule: DS-G06
  path: docs/modules/settings/ui.md:508
  evidence: The States table combines “Workflows, Templates” and gives one empty message: “Belum ada workflow” / “Belum ada template”. It does not distinguish an unfiltered empty list from a search or filter with no results, as DS-G06 requires.
  fix: Give Workflows and Templates separate state rows, each with distinct no-object and no-result messages.
- id: F2
  severity: medium
  rule: DS-G06
  path: docs/modules/settings/ui.md:509
  evidence: “Company access dialog” has a loading state, empty state, and error state, but no no-permission state. The row menu is hidden, which describes entry-point visibility but does not specify the dialog’s state if access is denied.
  fix: Specify the no-permission behavior for the dialog, or state that route/API denial prevents it from opening.
- id: F3
  severity: medium
  rule: -
  path: docs/modules/settings/ui.md:525
  evidence: In “Open Data Master; add, edit, deactivate, delete locations and list items”, Master data admin is `allow` for the entire action, but `master-data:manage` alone is not sufficient to add a company; the next row requires `company:access:all` too. The table also leaves the Company column blank in this action row.
  fix: Split company actions from location and list-item actions, and fill every actor/action cell.
- id: F4
  severity: medium
  rule: -
  path: docs/modules/settings/ui.md:528
  evidence: The lookup row says “Read companies, locations, and reference list items through lookups (none)” and allows every actor. “(none)” does not identify a permission or clarify that these endpoints are intentionally public to authenticated accounts; it also conflicts with the UI tables’ `settings:read` and `master-data:manage` permissions.
  fix: Name the actual permission or explicitly document the authenticated access policy and reconcile it with the endpoint rows.
- id: F5
  severity: medium
  rule: DS-M01
  path: docs/modules/settings/ui.md:510
  evidence: The permission matrix’s entire “Read values of own companies” row lists only `settings:read`, while the screen tables assign `settings:read` to approval and workflow views but `master-data:manage` to master-data views. The stated permission does not map clearly to all included values.
  fix: Separate the read actions by screen and cite the permission used by each endpoint.
- id: F6
  severity: low
  rule: -
  path: docs/modules/rbac/ui.md:4
  evidence: The RBAC UI table says the org chart route is `/settings`, while the settings document describes `/system-settings/...` routes. This leaves the intended route relationship unclear.
  fix: State whether `/settings` is an existing RBAC route and how it relates to the new Settings routes.

Coverage: `docs/modules/settings/ui.md` 223–340, 341–460, 461–523; `docs/modules/rbac/ui.md` 1–240; `docs/DESIGN.md` 547–737; `docs/modules/act-as/ui.md` 80–100; `apps/web/src/features/rbac/role/components/role-account-section.tsx` 1–240.  
Limitations: The requested slice does not include the settings README’s actor definitions or the full API permission catalog, so I could not verify every actor’s effective permission set.
```

## Slice 4 reply

```text
Verdict: REVISE  
Summary: **[Certain]** Two API design requirements conflict with the referenced screen flow or route behavior. The reference `ui.md` specifies no version history screen consumer, and the declared `settings:read` check on company-bound data lacks a clear scope rule for readers.

Findings:
- id: F1
  severity: medium
  rule: S05
  path: docs/modules/settings/api.md:14
  evidence: “A company-bound row outside the actor’s scope answers 404 and is left out of lists,” but `GET /api/app/settings/parameters/{key}/versions` and other version/detail routes declare only `settings:read`. The scope statement does not say whether settings readers must also be scoped, or how global and company-scoped versions behave for an out-of-scope reader. This leaves access behavior ambiguous and makes IDOR review incomplete.
  fix: Define the read scope check for each company-bound endpoint, including detail and version routes, and specify whether out-of-scope rows return 404.
- id: F2
  severity: medium
  rule: -
  path: docs/modules/settings/api.md:20
  evidence: `GET /api/app/settings/parameters/{key}/versions` has no consumer in the cited `ui.md` screen table or its `→ endpoint` cells. The parameter detail screen says it shows versions, but its listed action rows do not map that display to this endpoint; the API header says every item is planned.
  fix: Add an explicit consumer mapping in the UI design, or remove the endpoint from this API slice until a consumer is defined.

Coverage: `docs/modules/settings/api.md` lines 1–120, 121–136; `docs/modules/settings/ui.md` lines 94–120 and all `→` endpoint cells; `.agents/skills/backend-dev-flow/references/rules.md` rows S01, S05, S11, D10, D12, H06; `apps/api/internal/platform/httpx/middleware/perm.go`; `apps/api/internal/modules/me/routes.go` lines 30–70.

Limitations: Design-only review. Runtime behavior, OpenAPI contract, and implementation were not checked.
```

## Slice 5 reply

```text
Verdict: REVISE  
Summary: [Certain] The flow describes the main lifecycle and transactional job insertion, but it does not define a fixed lock order for approval paths that combine a change-step decision with applying a version. That leaves a race-sensitive implementation choice unresolved under D14.

Findings:
- id: F1
  severity: medium
  rule: D14
  path: docs/modules/settings/flow.md:48-50
  evidence: “The approval then runs the same transaction as the direct write.” The flow does not specify whether approval locks the change or step row before the parameter, workflow, or template scope lock. Concurrent approval and expiry or another write could acquire those locks in opposite orders and deadlock.
  fix: Document one fixed lock order for every approval, expiry, and direct-write path, including the change/step row and the relevant scope lock.

Coverage: `docs/modules/settings/flow.md` lines 1–120 and 121–139; `docs/modules/settings/data.md` lines 1–40; `docs/architecture/0034-river-jobs.md` lines 1–28; `.agents/skills/backend-dev-flow/references/rules.md` rows D12–D14 and J01–J09; `/tmp/settings-module/review/delta-r3-data.diff` (full diff).

Limitations: [Certain] This review covers only the listed slice and references. I did not inspect other module docs, implementation, or test behavior.
```

## Dispositions

Slice 1 (README):
- F1 accepted (clarity). D5 now says the `employee` scope follows the employee's company, like `location` (BR26).
- F2 accepted. AC34 now also submits a value for the company scope Z.
- F3 accepted. AC45 (master data of another company → 404, left out of lists) and AC46 (pending change of another company → left out, detail 404) are new; AB4 and the QA scope line cite them.
- F4 accepted. AC39 now also checks a position scope count.

Slice 2 (ui.md 1–222):
- F1 rejected. `ui.md:16` names the template detail an object page and its version form a side panel, in two columns of one row; DS-F04 holds.
- F2 rejected. The master data panel uses "Tambah" on create and "Simpan" on edit (`ui.md` → Master data panel); the flow edge lists both. That is DS-W01.
- F3, F4 rejected. The Elements of master data, approvals, workflows, templates, and the company access dialog sit after line 222, outside this slice (`ui.md` lines 223–432).
- F5 rejected. Infinite lists keep `page` and `take` on the endpoint and strip them from the URL (`frontend-route/references/list-modes.md`; `ui.md` → List state in the URL).

Slice 3 (ui.md 223–523, rbac/ui.md):
- F1 accepted. Workflows and Templates have separate state rows with a no-result case (DS-G06).
- F2 accepted (low). The company access dialog row names the 403 toast.
- F3 accepted in part. The matrix now splits company edit from company add and delete. The "Company column" in the finding does not exist.
- F4 accepted (clarity). The lookup row names "no key: an active session only, ADR 0036 decision 8".
- F5 rejected. The row "Read values of own companies" is about parameter values only; master data has its own rows.
- F6 rejected. `/settings` is the existing Struktur Organisasi route (`sidebar.config.ts:69-74`); `ui.md` → Recommendation explains why Settings keeps `/system-settings`.

Slice 4 (api.md):
- F1 accepted (clarity). `api.md` now says the company scope applies to every read and write, and which rows every `settings:read` holder can read.
- F2 rejected. `ui.md` → Detail `/system-settings/parameters/$key`, row "Versi table row", names `GET /api/app/settings/parameters/:key/versions`. The consumer exists; it is a read cell without `→`.

Slice 5 (flow.md, data delta):
- F1 accepted. `flow.md` now has a fixed lock order: scope lock, then the change row. The case it prevents: a submit holds the scope lock and waits on the partial unique index, while an approval holds the change row and waits on the scope lock.

## Candidate lessons

- Medium-effort Codex reviewers completed DESIGN slices only when each slice had 1–2 files and named line ranges of at most 120 lines. Candidate: write DESIGN slices that way for this reviewer.
