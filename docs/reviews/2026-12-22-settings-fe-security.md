# Frontend security review: settings (fe track)

Branch: `feature/settings-fe`. Reviewed diff: `git diff d6d69ec..HEAD -- apps/web packages/shared scripts/parity` (138 files; HEAD a282be8).
Reviewer: claude:sonnet-5-5 (Orca worker, FE position), skill `frontend-security-review`. This is a self-review of code that the same position built, so the checks are strict.
This launch only records findings. It fixes nothing (orchestrator O6). Every finding has a proposed fix and no disposition yet (flow §7).

Scope: apps/web/src/features/settings, apps/web/src/features/rbac, apps/web/src/app/(application)/system-settings, apps/web/src/components/layout/sidebar.config.ts, packages/shared/src/settings, scripts/parity

Skill: frontend-security-review

## Entry points reviewed

Routes: 14 route files under `system-settings/` (shell, index redirect, 12 screens) plus the Jabatan side panel on `/settings`. Server functions: 39 (settings 37, rbac company access 2).
Each mutation was read along the chain component → hook → service → server function → contract operation. The Go routes do not exist on this branch.
Every route-side item (`RequirePerm`, `can_decide`, scope filter) is marked "verify after merge" (see the last section).

- Parameter version create, correct, cancel: `ParameterVersionForm` / `CancelVersionDialog` → `useFormParameterVersion` / `useActionParameterVersion` → `parameter.service` → `parameterVersion{Create,Update,Cancel}Fn` → `settings:manage`.
- Workflow version: `WorkflowVersionForm` → `useFormWorkflowVersion` → `workflowVersionCreateFn` → `settings:manage` (+ `company:access:all` for all companies).
- Template version: `TemplateVersionPanel` → `useFormTemplateVersion` → `templateVersionCreateFn` → `settings:manage`.
- Approve and reject: `ApproveDialog` / `RejectDialog` → `useActionApproval` → `approvalApproveFn` / `approvalRejectFn` → `settings:approve`.
- Master data: `MasterDataPanelFrame`, row toggles, `RemoveDialog` → `useFormMasterData` / `useActionMasterData` → 12 server functions → `master-data:manage` (+ `company:access:all` for company create and delete).
- Company access: `CompanyAccessDialog` → `useFormAccountCompanies` → `accountReplaceCompaniesFn` → `system:account:assign`.

## Security checklist result

Section result: findings in sections 2 (FS-1) and 8 (FS12). The other sections have no finding.

| Section | Result |
|---|---|
| 1 Authorization (FS01) | No finding. Every route has `requirePermission` with a `PERMISSIONS` key. Write controls sit behind `<Can>`, `canChangeVersion`, `canCreate`, or `can_decide`. The sidebar entry has `perm` as any-of. No inline super-admin logic. |
| 2 Session, cookie, tokens (FS02, FA07) | No token, cookie, or session data reaches browser code. `start.ts`, `csp.ts`, `csrf.ts`, `session*.ts` are not in the diff. Finding F1 (cache reuse across accounts in one tab). |
| 3 BFF boundary (FS07, FS08, FD03) | No finding. All 39 server functions list `requireSessionMiddleware`. All 17 writes (16 settings, 1 rbac) use `method: "POST"`, also when the API verb is PATCH, PUT, or DELETE. Reads are `GET`. Every call goes through `bffCall` with a typed contract path. `approvalApproveFn` sets `keepSessionOn401` for the wrong-password 401 only. |
| 4 Env and bundle (FS05) | No finding. No `import.meta.env` or `process.env` in the diff. No `*.server.ts` import from client code. |
| 5 Untrusted content (FS03) | No finding. No `dangerouslySetInnerHTML`, `innerHTML`, `eval`, or `href` built from data. Template `title`, `body`, change `reason`, step `note`, and values render as React text (`whitespace-pre-wrap`, `<pre>` of `JSON.stringify`). |
| 6 Redirects (FS04) | No finding. All 6 `navigate()` calls use typed routes with server ids. No `next` param, no `window.location`. |
| 7 Errors (FS06) | No finding. No `console.*`, no `error.stack`. Toasts show `ApiClientError.message` or a fixed Indonesian text. |
| 8 Client trust and integrity (FF05, FS09–FS12) | Finding F3 (company access dialog has no outcome layer). No authority field goes to the API: `maker`, `status`, `can_decide`, and totals are display only. Idempotency key lifecycle checked below. |
| 9 Uploads | n/a. No upload or CSV export in this track. |
| 10 Dependencies | n/a. No dependency change (`package.json` and lock file are not in the diff). |

Idempotency lifecycle (FS10, FS12), all checked:

- Parameter version create and update, workflow version, template version, master data create: the hook is created in a component that mounts per page or per open. `useCommandKey.send` keeps the key per payload and releases it after success or `IDEMPOTENCY_KEY_REUSED`.
- Approve, reject, cancel dialog: the form component mounts with the dialog content, so each open gets a new hook and a new key. `useUncertainWrite` keeps fields read-only and "Kirim Ulang" sends the same payload, so the same key.
- Master data PATCH and DELETE, and the row toggles: the contract has no `idempotency_key` there and the verbs are idempotent. No finding (see F3 for the DS-M07 text).
- Company access: the key lifecycle is right (`resetKey` on open, `send` per payload). The gap is the missing outcome layer (F3).

## Findings

### 🔴 Must fix

**F1. FS-1 CONFIRMED for `settings`, REJECTED for the rbac company access query. Settings query keys carry no account id, and logout removes personal caches only (FS02, FA07, FS01 consequence).**

- Evidence:
  - `apps/web/src/features/settings/settings-keys.ts:5-13` defines the roots `settings.parameter`, `.approval`, `.workflow`, `.template`, `.master-data`, `.lookup`, `.scope-target`.
  - No key in `approval.queries.ts`, `parameter.queries.ts`, `workflow.queries.ts`, `template.queries.ts`, `master-data.queries.ts`, `lookup.queries.ts`, or `scope-target.queries.ts` has an account part.
  - `apps/web/src/features/auth/auth.cross-tab.ts:28-35` (`removePersonalCaches`) removes only `ME`, `ME_ADDRESS`, `NOTIFICATION`, `ACT_AS`, and `ACT_AS_GRANT`.
  - `use.auth.ts:57-70` (logout) calls `removePersonalCaches` and navigates in the SPA (no page load). `lib/query.ts:15-16` sets `staleTime` 15 min, `gcTime` 5 min. Settings hooks set `staleTime` 30 s.
  - Act-as is safe: `use.act-as-session.ts:56,129` call `qc.resetQueries()`.
  - Rejected part: `account.queries.ts:9-22` puts `user?.id` in the key of `rbacAccountQueries.list` and `.companies`. The company access dialog does not have this gap.
- Risk: Account A (maker of company X) logs out. Account B logs in within 5 minutes in the same tab. B opens a Settings screen. React Query renders A's cached parameter values, pending changes (old and new values, reasons, maker names), master data rows, and the approvals tab count first. The refetch then replaces them. If B has a permission that the route guard allows but the API refuses a scope, B sees A's rows until the refetch ends. The shell tab badge shows A's approval count first. The same class exists in `rbac.division`, `rbac.position`, `rbac.role`, and `user.*` (pre-existing). The API remains the authority for fresh data.
- Proposed fix (choose one, ordered by preference):
  1. Clear every session-scoped cache at the session boundary. In `use.auth.ts` logout and login, and in `handleSignal` of `auth.cross-tab.ts`, call `qc.clear()` after the personal removals (the auth queries are removed first, and the next shell load refetches them). One change covers `settings`, `rbac`, and `user`.
  2. Or follow the `rbacAccountQueries` precedent: add the signed-in `user.id` as the second key part of all 7 `SETTINGS_KEYS` roots, through one helper `useSettingsScope()`. Invalidation by root still works (prefix match).
  3. Add a logic test: after logout and login as another account, `qc.getQueryData` of a settings key is `undefined`.
- Rule: FS02, FA07 (no cross-session state), the key precedent of `account.queries.ts:7-8`.

### 🟡 Should fix

**F2. FE-D4 CONFIRMED. The Perusahaan filter of the locations list reads only the first 20 companies and has no search (ui.md Elements: "Search, Perusahaan, Status"; List loading mode: lookups use server search).**

- Evidence: `master-data-list.tsx:24-45` calls `useLookupCompanies({})` once and renders `items` of all loaded pages, with no `fetchNextPage`, no search input, and no "Hanya 20 pertama" hint.
- Risk: With more than 20 companies, a company beyond the first page cannot be chosen as a filter. A `company_id` in the URL for such a company shows an empty select value. No data leaks; the list is incomplete.
- Proposed fix: reuse the pattern of `location-form.tsx:38-41` (`useDebounce` + `useLookupCompanies({ search })`) in a searchable combobox (`SelectForm canSearching` or `ScopeTargetFilter` style), and show the selected name from the URL id through a `current` option.
- Rule: FD04, ui.md → List loading mode.

**F3. FE-D3 CONFIRMED for the company access dialog. The dialog has an idempotency key but no uncertain-outcome layer (DS-M07, FS12). The template panel and the master data panel omit "Periksa Data".**

- Evidence:
  - `company-access-dialog.tsx:67-81` handles every non-403 and non-404 error as a failure toast "Akses perusahaan gagal disimpan. Coba lagi." (`SAVE_FAILED_MESSAGE`). It does not call `classifyMutationOutcome`, and it has no "Kirim Ulang", no read-only fields, and no close question.
  - `DESIGN.md` DS-M07 (line 938) says every new write dialog adopts DS-M07 and FS12. The dialog is new in this branch.
  - `useCommandKey` keeps the key for the same payload, so a manual retry is safe. The user still sees a wrong failure message for a save that may have committed.
  - Other write hooks: the approve, reject, cancel, parameter, workflow, and template forms and the master data panel use `useUncertainWrite`. The master data toggles and the `RemoveDialog` delete have no key in the contract and no outcome layer. A lost delete answer shows a failure toast, and a retry answers 404.
  - `template-version-panel.tsx` renders `<UncertainOutcomeNotice />` and `master-data-panel-frame.tsx` renders `<UncertainOutcomeNotice />` with no `onCheck`. DS-M07 requires the action "Periksa Data".
  - DS-M07 also requires the "<Objek> tersimpan. Data terbaru gagal dimuat." path when a save is confirmed but the refresh fails. No Settings write handles it (a refresh runs through `invalidateKeys` with no result check).
- Risk: A user sees "gagal disimpan" for a change that is stored, edits the selection, and sends again. A replace-style PUT makes the last write win, so no double effect. The harm is a wrong message and a lost audit trail of intent.
- Proposed fix: wrap the company access `onSubmit` in `useUncertainWrite` like `reject-dialog.tsx` (`fieldset disabled`, `UncertainOutcomeNotice` with `onCheck` = `invalidateKeys(qc, [RBAC_KEYS.account])`, `CloseUncertainDialog`, footer "Kirim Ulang"). Pass `onCheck` in the template panel and the master data frame. Add a test per component for the uncertain state (UI) and for the key reuse (logic). Decide with the user whether the delete and toggle actions need the layer (flow §7 disposition).
- Rule: DS-M07, FS12, FF05.

**F4. FE-D1 CONFIRMED. Success toast texts differ from ui.md → States → Success toasts (DS-W03).**

| Where | Code text | ui.md text |
|---|---|---|
| `use.parameter.ts:70` create | "Versi parameter berhasil disimpan." | "Versi dijadwalkan" |
| `use.parameter.ts:70` update (same `onSuccess`) | "Versi parameter berhasil disimpan." | "Versi dikoreksi" |
| `use.parameter.ts:69` pending change | "Perubahan diajukan dan menunggu persetujuan." | "Perubahan diajukan" |
| `use.parameter.ts:112` cancel, pending | "Pembatalan diajukan dan menunggu persetujuan." | "Perubahan diajukan" |
| `use.workflow.ts:59` | "Perubahan diajukan dan menunggu persetujuan." | "Perubahan diajukan" |
| `use.template.ts:54` | "Perubahan diajukan dan menunggu persetujuan." | "Perubahan diajukan" |
| `use.account.ts:61` (rbac) | "Akses perusahaan disimpan." | "Akses perusahaan disimpan" (final period) |

- Matches ui.md: cancel (not sensitive) "Versi dibatalkan", approve "Perubahan disetujui", reject "Perubahan ditolak", master data "<Objek> ditambahkan / disimpan / dinonaktifkan / dihapus".
- Gap in ui.md: "<Objek> diaktifkan" (`master-data.labels.ts:savedMessage`) is not in the list. Add it to the list in the docs, not in the code.
- Risk: no security impact. The text differs from the approved wording, and the QA black box checks that wording.
- Proposed fix: make `onSuccess` of create and update separate (`create` → "Versi dijadwalkan", `update` → "Versi dikoreksi"), use "Perubahan diajukan" for every pending change, drop the final period in the rbac toast, and update the tests that assert the text. Or ask the user to change ui.md to the current wording (docs owner: SA).
- Rule: DS-W03.

**F5. Elements check mismatches (L230).** Details are in the "Elements check" section: E1, E2, E3, E4.

### 🟢 Nit

**F6. The version correct page scans pages until it finds the version (`parameter-version-form.tsx:50-58`).** It loads `status=scheduled` pages one by one with `fetchNextPage` in an effect until the id is found. The API has no single-version read. The loop stops at the list window cap. Fix when the contract adds a version read; no action now (FD06 note).

**F7. Two menu entries are named "Pengaturan".** The sidebar entry opens `/system-settings` and the account menu entry (`account-menu.config.ts:7`) opens `/settings` (Struktur Organisasi). Decision D3 renames only the sidebar. Ask the user whether to rename the account menu entry (for example "Struktur Organisasi").

## Elements check

Compared: every Elements row and Permission matrix line of `docs/modules/settings/ui.md`, and the company access row of `docs/modules/rbac/ui.md`, with the components. "OK" means the data names, the control, the endpoint, and the permission match.

| Screen (ui.md) | Result |
|---|---|
| Shell: tabs, "Persetujuan" count (`take=1`), "Data Master" tab | OK. `SETTINGS_TABS` perms match; the count uses `settings:read` as ui.md says. |
| Parameters list: row fields, search, Sensitif, toolbar count | OK, except **E3**. |
| Parameter detail: header, Versi row, filters, + Tambah Versi, row menu, badge, Riwayat | OK, except **E2** (history). The row menu follows `canChangeVersion` (BR11, AC33). |
| Version form: Level, Target, Nilai, Berlaku Mulai, Alasan, Dampak, Simpan or Ajukan, Batal | OK. Level list follows `company:access:all`; "Karyawan" is hidden; Dampak is not a gate. |
| Dialog Batalkan versi | OK. |
| Worklist: four tabs, counts, row fields, Selesai status | OK. |
| Approval detail: header, Perubahan, Dampak, Langkah, Setujui or Tolak, maker alert, expired alert | **E1**. |
| Dialogs Setujui and Tolak: password, Catatan, 401, 429, 409, 403 | OK. |
| Workflows list, detail, version form (company, steps, order arrows, Keluarkan, + Tambah Langkah) | OK. |
| Templates list, detail, panel (Judul, Isi, Berlaku Mulai, Alasan, placeholders) | OK. The body renders as plain text (AB10). |
| Master data list: three row shapes, + Tambah, Ubah, Nonaktifkan, Aktifkan, Hapus | OK, except the Perusahaan filter (**F2**). |
| Master data panel: fields per list, 409 on Kode, 409 on Hapus | OK. |
| Company access dialog and badge (`rbac/ui.md`) | OK for badge, field, info text, empty text, 403 close. Toast text: **F4**. Outcome layer: **F3**. |
| States table | OK for the 11 rows checked (loading, empty, error texts match). |

**E1. Approval detail omits two fields that "Data shown" lists.** `approval-detail.tsx` shows `Jenis` (target type) but not `action` (Buat, Koreksi, Batalkan) in the header facts. The steps table shows `decided_by.name`, `due_at`, `note`, but not `decided_at`. The worklist row shows `action` under the key (`approval-columns.tsx`). Fix: add `InfoField label="Aksi"` with `CHANGE_ACTION_LABELS[change.action]` and a "Diputuskan" column from `step.decided_at` (`formatWib`). Or remove them from ui.md.

**E2. Riwayat Perubahan omits `effective_to` and `decided_at`.** `history-table.tsx:17-33` has Waktu (`created_at`), Aksi, Cakupan, Nilai Lama, Nilai Baru, Berlaku Mulai, Alasan, Pengaju, Penyetuju. The Elements row lists `effective_to` and `decided_at` too. Fix: add "Berlaku Sampai" ("Tanpa batas" when empty) and "Diputuskan", or trim ui.md.

**E3. The "Modul" filter of Parameters is a free text input.** `parameter-list.tsx` renders an `Input`. The ui.md URL table says `owner_module` uses a select. The shared schema caps the text at 50 characters, so there is no security risk. Fix: use a select (needs a list of modules, which the contract has no endpoint for), or change ui.md to "text input".

**E4. Version table and the Parameter detail filter "Level" hide "Karyawan".** This matches the rule "Karyawan hidden until the Employee record module exists" of the version form, and ui.md is silent for the filter. No change needed. Record it in ui.md.

Permission matrix (18 lines), checked against the UI layers:

| Matrix line | Result |
|---|---|
| Open Parameter, Workflow, Template tabs, read own companies (`settings:read`) | OK: route `beforeLoad` and the tab `perm`. |
| Read other companies | verify after merge (API filter). |
| Version at company or location scope, `settings:manage` | OK: `canChangeVersion`, `allowedScopeLevels`. |
| Global, division, position, employee type scope needs `company:access:all` | OK: same helpers; the 403 maps to the Level field. |
| Template version; workflow version for a company in scope | OK: `<Can settings:manage>`, route guard. |
| All-companies workflow version needs `company:access:all` | OK: the option shows only for `canAll`; the API stays the authority. |
| Any write that starts or decides an approval during act-as is denied | OK: `ACT_AS_BLOCKED` maps to a toast in all three forms and the decision dialogs go through `handleDecisionFailure` (403). Verify after merge. |
| Persetujuan tabs "Semua Menunggu" and "Selesai" (`settings:read`) | OK: `APPROVAL_TAB_PERMS`. |
| Tab "Diajukan Saya" (`settings:manage`), tab "Menunggu Saya" (`settings:approve`) | OK. |
| Approve or reject another account's change; own change denied | OK: footer only when `can_decide`; the maker alert. Verify after merge. |
| Data Master and its row actions (`master-data:manage`) | OK: route guard; row menu for every role. |
| Edit, deactivate, activate a company | OK. |
| Add or delete a company needs both keys | OK: `canCreate` hides "+ Tambah" and "Hapus" for companies. |
| Company access list (`system:account:assign`) | OK: row menu inside `<Can>`, query gated by `has()`. |
| Lookups without a key | OK: no `enabled` gate by design (ADR 0036 decision 8). |

## Coverage (owasp.md)

- Idempotency: not found in the version, workflow, template, approve, reject, cancel, and master data create paths (key per payload, new key per open, release on success, kept while uncertain). Found: the company access dialog lacks the outcome layer (F3).
- Race conditions: not found. Double submit is blocked by `pending` and the idempotency key (FS10); the master data toggle sends an absolute `active` value; no check-then-act in the browser.
- N+1: not found. No API call per row or in a loop. F6 notes one sequential page scan (FD06 nit). The approvals counts share keys with the shell count.
- A01 Access control / API1 / API5 / API7: not found in the UI layers. Three layers exist on every screen. The UI is not the boundary: verify every `RequirePerm` after merge.
- A02 Misconfiguration / API8: not found. No config, header, CSP, or env change.
- A03 Supply chain: n/a. No dependency change.
- A04 Cryptography: n/a. The checker password goes through a POST server function only; it is never stored in an atom, a URL, a query key, or the cache (it sits in the in-memory `useCommandKey` payload of the open dialog and the dialog unmounts after use).
- A05 Injection: not found. No HTML sink, no `eval`, no `href` from data, no string-built URL.
- A06 Insecure design / API6: found: F1 (session boundary does not clear Settings caches). The open decision about organization isolation (`docs/product-context.md`) stays open: lookups are session-only by ADR 0036 decision 8, so the UI claims no isolation.
- A07 Authentication / API2: not found. `keepSessionOn401` applies only to the approve call; a permission 403 never logs the user out.
- A08 Data integrity: not found. No authority field from the browser (maker, status, totals, `can_decide`).
- A09 Logging and alerting: not found. No `console.*`.
- A10 Exceptional conditions: found: F3 (a lost answer shows as a failure in one dialog). Other forms follow DS-M07.
- API3 Object properties: not found. Bodies come from `toVersionRequest`, `toWorkflowVersionRequest`, `toApproveBody`, `toRejectBody`; they carry only the contract fields.
- API4 Resource consumption: not found. Lists use `take` 50 or 20 and the list window cap; the three approval counts poll every 60 s with `refetchIntervalInBackground` off.
- API9 Inventory: not found. `check:parity` covers the 39 server functions (to run by the orchestrator).
- API10 Third-party APIs: n/a.

## Checked, no issue

- Authorization: route guard, `<Can>` or an equivalent helper, and `perm` on the sidebar for 13 screens (the shell and 12 child routes). Keys come from `PERMISSIONS`. The index redirect skips while no user is loaded, as `requirePermission` does.
- Session: no token in the browser. `start.ts`, `csp.ts`, `csrf.ts`, and the session files are unchanged. All server functions list `requireSessionMiddleware`. All writes are POST.
- Integrity: no authority fields in requests; no personal data in URLs (URL state holds search text, enums, and ids only); destructive actions go through `ConfirmDialog` (Hapus) or a dialog with a required reason (Batalkan Versi).
- Rendering: no `dangerouslySetInnerHTML`; no print builders in this track.

## Verification run in this launch

- `bun run --cwd apps/web test:logic src/test/settings src/test/rbac src/test/system-settings src/test/layout`: exit 0, 41 files, 391 tests passed. The first run used `| tail` by mistake (L110). The result is the full summary of the run and no failure was hidden.
- `bun run --cwd apps/web test:ui src/test/settings src/test/rbac`: exit 0, 17 files, 161 tests passed.
- `bun run --cwd apps/web typecheck`: exit 0.

## Verify after merge (BE routes do not exist on this branch)

1. `RequirePerm` of each route equals the key in the UI: `settings:read` (reads), `settings:manage` (version and change writes), `settings:approve` (approve and reject), `master-data:manage` (companies, locations, reference items), `system:account:assign` (company access).
2. `company:access:all` is required for a global, division, position, or employee type version, an all-companies workflow version, and a company create or delete.
3. `can_decide` is true only for a non-maker actor at the current step, and approve answers 403 for the maker (AC21).
4. Lookups return only what ADR 0036 decision 8 allows. Scope targets and workflow versions are filtered by the access list of the actor (AC32, AC47).
5. A wrong password on approve answers 401 with no session revoke; the rate limit answers 429 (AB9).
6. `ACT_AS_BLOCKED` is returned for a write that starts or decides an approval during act-as.

Findings: F1 (must fix, FS-1 confirmed for settings keys), F2 (FE-D4 confirmed), F3 (FE-D3 confirmed, plus missing "Periksa Data" in two panels), F4 (FE-D1 confirmed, 7 texts), F5 (Elements E1, E2, E3; E4 is informational), F6 and F7 (nits). 7 findings.

Remediation: the continuation launch applied the accepted fixes. See Disposition.

## Disposition

Section result: all accepted findings are fixed. Four parts are accepted risk or rejected for code, with the reason.

| Finding | Result | Commit |
| --- | --- | --- |
| F1 query keys not scoped by account | Fixed. All 7 `SETTINGS_KEYS` roots carry the signed-in account id as the second key part, through `useSettingsScope()`. Option 2, as in `rbac/account/account.queries.ts`. Logic test `settings-scope.test.ts`: two accounts get different keys, and a cached entry of A is not returned for B. | `5c6d26e` |
| F2 company filter of the locations list | Fixed. The filter is a searchable combobox with server search. It shows the name of a company id from the URL. | `83fb303` |
| F3 uncertain outcome | Fixed in part. The company access dialog uses the uncertain-outcome layer (read-only fields, notice, close question, "Kirim Ulang"). `template-version-panel.tsx` and `master-data-panel-frame.tsx` pass `onCheck` ("Periksa Data"). One UI test per component. | `e10ad26` |
| F3, delete and toggle actions | Accepted risk, low. The contract has no idempotency key for them. | none |
| F3, "Data terbaru gagal dimuat" | Accepted risk, low. A failed refetch shows the list error state (DS-G06). | none |
| F4 success toast texts | Fixed. The ui.md texts are used: "Versi dijadwalkan", "Versi dikoreksi", "Perubahan diajukan", "Akses perusahaan disimpan". "<Objek> diaktifkan" stays in code until the T30 docs task adds it to ui.md. | `abaf641` |
| F5 E1, E2 | Fixed. The approval detail shows "Aksi" and a "Diputuskan" column. Riwayat Perubahan shows "Berlaku Sampai" ("Tanpa batas" when empty) and "Diputuskan". | `2d09bba` |
| F5 E3, E4 | Rejected for code. T30 changes ui.md. | none |
| F6 | Nit, no change. | none |
| F7 | Goes to the user. It is not a code change. | none |

Test fix: `57d0f82` wraps `role-account-section.test.tsx` in a `QueryClientProvider`. The company access dialog now calls `useQueryClient` (F3).

## Verification run (continuation launch)

- `NODE_OPTIONS=--max-old-space-size=8192 bun run --cwd apps/web gate`: exit 0. Logic tests: 135 files, 1138 tests passed.
- `bun run --cwd apps/web test:ui src/test/settings src/test/rbac`: exit 0, 18 files, 178 tests passed. The first run failed one test (missing `QueryClientProvider`). Fixed in `57d0f82`.
- `bun run --cwd apps/web typecheck`: exit 0.
- `bun .agents/skills/frontend-verify/scripts/verify-greps.ts --include-ui`: exit 0, no hit.
- `bun run check:parity`: exit 0, 0 error, 1 warn (`settings` has no Go module folder; the BE track is separate).
- Gate and parity did not run in the T27 launch. They ran here for the first time.

Re-review: `bun run check:security -- --base fe9451a --head HEAD` exited 1 with "EVIDENCE Evidence is missing backend-security-review" and "security-quality: FAIL (0 finding(s), 1 evidence error(s))". The scan found 0 code findings. The same result came with `--base` set to the merge base with the base branch (`b1255c2`). The diff holds 12 generated `apps/api` files and the contract files from the contract lock. The scan therefore needs a `backend-security-review` evidence file. That file belongs to the BE track and is outside the ownership paths of this track. All fe fixes are done and the fe checks are green. The open item is the BE evidence file.

Status: FAIL
