# Settings — Delta for Time Off

This delta belongs to the design of [`permohonan`](../permohonan/README.md), [`leave`](../leave/README.md), and [`overtime`](../overtime/README.md) (branch `feature/time-off`). It changes `settings`, and it names the changes in `platform/placement`, `platform/approval`, `platform/plannedwork`, and two new packages: `platform/referencelist` and `platform/approvalinbox`. The main files of `settings` stay as they are until the plan task merges this delta into them.

Every item is `implemented` ([plan](../../plans/2026-12-24-time-off.md)). Owner of this file: `ARC` (solo mode: this session). Source of the decisions: the user answers of 2026-12-24 (Q3 of round 1, Q3 of design batch 1) and the ARC decisions in the three READMEs.

## 1. Approver kind `ATASAN` in a workflow step

Today a step has `approver_permission` NOT NULL and `escalation_permission` NOT NULL (`docs/modules/settings/data.md:78`, `apps/api/internal/platform/approval/approval.go:26`). A step cannot name "the Atasan of the requester".

| Change | Decision |
|---|---|
| New column `workflow_steps.approver_kind` | `CHECK (approver_kind IN ('PERMISSION','ATASAN'))`, default `PERMISSION`. A migration backfills every old row with `PERMISSION`. The old rows keep their meaning |
| `approver_permission` | Becomes nullable. `CHECK ((approver_kind = 'PERMISSION') = (approver_permission IS NOT NULL))` |
| `escalation_permission` | Stays NOT NULL. An overdue `ATASAN` step escalates to the holders of this key (first seed: `company:access:all`, as the calendar process) |
| Contract | The workflow step schema gets `approver_kind` (enum `WorkflowApproverKind`). `approver_permission` becomes nullable in responses (null for `ATASAN`). **This is a breaking change for an old client** that reads the field as a required string (to-s9-F6, H06). Release order: 1) the API ships with a BFF that tolerates null and the new field, behind no flag, because no `ATASAN` version exists yet; 2) the BFF and the step editor ship in the same release as the API; 3) only after that release the seed inserts the first `ATASAN` versions (§4, post-sync seed). The plan task orders these three steps and a parity test proves the old response shape stays valid for `PERMISSION` rows |
| Maker-checker flows | `settings.change_approval`, `calendar.change_approval`, `privacy_notice.publication` stay `PERMISSION` only. The service refuses `ATASAN` in a version of a process that does not allow it (a flag on `workflow_processes`: `allows_atasan`, default false) |

The process detail response exposes `allows_atasan` so the step editor offers the kind "Atasan Langsung" only where the process allows it (to-s9-F14). The version form has its own route `system-settings/workflows/$key/versions/new` (a page, as the step list has more than 8 fields; DS-F04).

`ATASAN` has two readings, fixed by the process: **relative to the requester** (`permohonan.*`) and **relative to the creator** (`overtime.*`). The step instance stores the resolved employee id at submit (`approver_employee_id`). The workflow row does not hold the reading: the module that starts the process passes the subject employee (the requester or the creator). A later change of the Atasan does not move a step that was resolved. [Likely]

**Step skipping.** An `ATASAN` step with no Atasan on the date is `SKIPPED`. A step whose resolved approver is the subject themselves (for example an Atasan who requests) is also `SKIPPED`. The pure step advance in `platform/approval/advance.go` gets a `Skipped` status that moves to the next step. When no step is left, the request goes to the HR queue: the module adds one HR step (key `permohonan:hr-step:approve` or `overtime:hr-step:approve`). It never answers `NO_APPROVER` and never approves by itself (user decision (5), 2026-12-24). The rule is the same for `permohonan` and `overtime`. The advance function stays pure, and the test cases are table rows.

**HR step keys.** The HR step keys are distinct from the queue keys (to-s6-F1, to-s9-F1). `permohonan:approve` and `overtime:order:approve` open the queue and decide an `ATASAN` step that names the caller. `permohonan:hr-step:approve` and `overtime:hr-step:approve` decide an HR step. Both new keys go to `packages/contract/permissions.yaml` in the plan task of `permohonan` and `overtime`.

**Time limit and due date.** `due_at` of a step is set when the step becomes current, not at submit (to-s7-F10). The escalation key holders are found by the key at that moment.

## 2. Settings scope level `leave_type`

User decision Q3 (design batch 1): a new scope level "Jenis Cuti/Izin".

| Change | Decision |
|---|---|
| Enum `settings_scope_level` and `SettingsScopeLevel` | Add `leave_type` (after `employee_type`, before `employee`) |
| `settings_changes` | The same two columns, the same composite FK `settings_changes_leave_type_fkey`, the same scope CHECK branch, the generated `scope_key` branch, and an index on `leave_type_id`. Without them a pending change at the level `leave_type` cannot be stored. The `settings_changes_target_scope_check` stays: a workflow or template change never uses this level |
| `settings_parameter_versions` | New columns `leave_type_kind` (constant `leave_type`) and `leave_type_id`. Composite FK `(leave_type_kind, leave_type_id)` → `reference_list_items (kind, id)`, RESTRICT, as `employee_type`. Index `(leave_type_id)` for the FK check (D02). The `CHECK` that exactly the column of `scope_level` is set gets one more branch. The generated `scope_key` gets the `leave_type` branch. The `EXCLUDE` constraint stays |
| Reader precedence | The reader gets a second subject: `(employee, leaveType)`. Order: employee → **leave type** → employee type → position → division → location → company → global. A parameter declares in the catalog which levels it allows (`allowed_scope_levels`). `leave_type` is allowed only on the keys of the table in §4 that list it |
| Pending change and maker-checker | Unchanged. A change at the level `leave_type` follows the same lifecycle as any other level |
| UI | The scope picker of `/system-settings` gets the level "Jenis Cuti/Izin" with a combobox of the items of the list. A parameter that does not allow it does not show it (screen delta in the plan task) |
| Existing rows | A migration test proves that every old row still satisfies the new CHECK and that the generated `scope_key` of old rows does not change (L223) |

Alternative that the user did not choose (one key per type code, such as `leave.type.menikah.max_days`): it needs a catalog entry per type and a catalog sync for each new type. Rejected by user decision Q3.

## 3. Reference list kind `leave_type` and the shared item writer

The list "Jenis Cuti/Izin" is a Data Master list of kind `leave_type`. The kind is registered by the catalog sync (`reference_list_kinds`) like `employee_type`.

**Seed order (to-s9-F3).** A goose migration runs before the catalog sync, so it cannot insert items of a kind that the sync registers. The ten items of `leave` BR11, the scoped parameter versions, and the first workflow versions are inserted by an idempotent post-sync seed step in `cmd/migrate` (after goose and after the catalog sync, keyed on a stable code, a `system` actor, a no-op on a second run). A test runs the step twice and checks the same row counts.

The items are written by the `leave` endpoints (`POST /api/app/leave/types`), because the attributes live in `leave_types`. A module cannot import `settings` (A04), and `settings` owns the item SQL today. Decision (**ARC recommendation, option A in [`leave` flow.md](../leave/flow.md) §7**):

1. Create `apps/api/internal/platform/referencelist` with the item insert, update, activate, and deactivate functions. Their SQL moves from `settings` queries into the platform package (sqlc config for the package).
2. `settings` uses the platform package for the generic Data Master list screens. Its behavior and tests stay the same (a pure move).
3. `leave` uses the same package inside its transaction that also writes `leave_types`.
4. An archtest rule keeps `platform/referencelist` free of `modules/` imports (A08).

Risk: a refactor of working code in `settings`. Mitigation: the move is a separate plan task with the existing tests as the guard. Reversible: yes. If the DESIGN review rejects it, option C of the `leave` flow is the fall back.

The generic Data Master screen for the list kind `leave_type` is hidden: the list has no generic edit screen, because its attributes need the leave screen (`/master-data/jenis-cuti`). The generic list engine skips a kind that carries the flag `managed_by_module` (new column on `reference_list_kinds`, default false). [Likely] The generic Settings write routes (create, update, activate, deactivate of a list item) refuse a `managed_by_module` kind with 409 `MANAGED_BY_MODULE` (to-s9-F4). Only the module that owns the kind writes it, through `platform/referencelist`. A test calls each generic write route with kind `leave_type` and expects 409.

## 4. Catalog additions

New categories: **Permohonan**, **Cuti**, **Lembur** (the category list is catalog data). Every parameter has a type, a unit, a minimum, a maximum, a first value, the allowed scope levels, and the sensitivity (maker-checker). Values marked [Guessing] are Settings defaults that **HR must confirm before go-live** (user decision (7), 2026-12-24). The 72 h and 24 h step limits, the 120-minute realization delay, the adjustment import cap 2,000, and the expire window of 7 days are in this group.

| Key | Category | Type, unit | Allowed levels | Min / max | First value | Sensitive |
|---|---|---|---|---|---|---|
| `leave.annual.days` | Cuti | integer, days | global | 0 / 60 | 12 | yes |
| `leave.annual.eligible` | Cuti | bool | global, employee type | – | true | yes |
| `leave.annual.period_months` | Cuti | integer, months | global | 1 / 12 | 12 | yes |
| `leave.annual.expiry_months` | Cuti | integer, months | global | 0 / 36 | 6 | yes |
| `leave.annual.carry_over_max_days` | Cuti | integer, days | global | 0 / 30 | 0 | yes |
| `leave.comp.expiry_days` | Cuti | integer, days | global | 1 / 365 | 90 | yes |
| `leave.adjust_import.max_rows` | Cuti | integer, rows | global | 1 / 2,000 | 2,000 [Guessing] | no |
| `leave.type.max_days_per_request` | Cuti | integer, days | global, leave type | 1 / 366 | per type (leave seed), global 30 [Guessing] | yes |
| `permohonan.backdate.max_work_days` | Permohonan | integer, work days | global, leave type | 0 / 30 | 1, annual 0, sick 3 | yes |
| `permohonan.attachment.from_day` | Permohonan | integer, day number | global, leave type | 1 / 30 | 3 | **yes** (a lower value widens a sick-letter duty and a higher value drops it, so it follows maker-checker; to-s9-F7). The one key name in every doc (to-s9-F8); `permohonan.sick.attachment_from_day` does not exist |
| `permohonan.expire_after_days` | Permohonan | integer, days | global | 1 / 90 | 7 [Guessing] | no. New meaning (to-s9-F9): the review window after the submit date of a **back-dated** request only (submitted after its first date). A request submitted on or before its first date expires at the end of that date and the value does not apply to it. HR confirms the first value before go-live. User decision (8), 2026-12-24: the window covers back-dated requests only ([`permohonan` README](../permohonan/README.md) BR18, Clarifications; to2-s5-F9) |
| `overtime.eligible` | Lembur | bool | global, position, employee type | – | true | yes |
| `overtime.max_minutes_per_day` | Lembur | integer, minutes | global | 0 / **240** | 240 | yes |
| `overtime.max_minutes_per_week` | Lembur | integer, minutes | global | 0 / **1,080** | 1,080 | yes |
| `overtime.holiday_work.full_day_min_percent` | Lembur | integer, percent | global | 1 / 100 | 100 | yes |
| `overtime.holiday_work.half_day_min_percent` | Lembur | integer, percent | global | 1 / 100 | 50 | yes |
| `overtime.realization.delay_minutes` | Lembur | integer, minutes | global | 0 / 1,440 | 120 [Guessing] | no |

The two bold maxima are the legal ceiling of PP 35/2021 Pasal 26 ayat 1 (open item O3 of `overtime`). The catalog already holds a per-parameter maximum, so no new mechanism is needed. A version above the maximum answers 422 at the existing validation. [Likely]: check that each existing catalog entry type supports `min`, `max`, and `unit`; if a type lacks `max` for integers, the plan adds it. The check `half_day_min_percent <= full_day_min_percent` is a cross-key rule in the service (422 `INVALID_RANGE`), not a catalog feature. A change of either key of the pair takes one shared advisory lock (namespace of the registry, `backend-database/references/queries.md`, row "settings threshold pair") and reads the other key's effective value inside the lock, so two parallel changes cannot leave `half > full` (to-s9-F11). The check also runs when a pending change becomes effective. Versions have date ranges, so the pair is validated **at every boundary date** that the change touches, not only on one effective value: inside the lock, the service lists the start date **and the exclusive end date** of every version of both keys that overlaps the range of the new, approved, corrected, or cancelled version, and checks `half <= full` on each of those dates (to2-s5-F5, to3-s3-F4). An end date with no successor version is a boundary too: from that date the value falls back to the first value of the key. These two keys are sensitive, so the catalog cannot carry a first value for them (`Parameter.FirstValue`); the first values 100 and 50 are constants of the pair check, and the check takes them as one `pairFallback` argument, so each boundary date uses one source (to-be-deltas-r1-s11-F1). The check reads each history once in date order, so its cost is linear after the sort (to-be-deltas-r1-s11-F2). Example: `half = 20` runs until 2027-03-01 (exclusive end) and then the default 50 applies again. A new `full = 30` from 2027-02-01 passes on 2027-02-01 (20 against 30) but fails on 2027-03-01 (50 against 30), so it is refused with 422 `INVALID_RANGE`. Example: `full = 60` is scheduled for 2027-03-01 and `full = 100` holds until then. A new `half = 70` from 2027-02-01 passes on 2027-02-01 (70 against 100) but fails on 2027-03-01 (70 against 60), so it is refused with 422 `INVALID_RANGE`. A test covers this February to March case.

Rows of `permohonan.expire_after_days` and the exact keys of `permohonan` are in [`permohonan` README](../permohonan/README.md) BR18 and BR23; this table is the one place that lists them with their bounds. Seeds for the leave-type numbers (`leave.type.max_days_per_request` and the two `permohonan` keys per type) are scoped versions inserted by the post-sync seed step of §3 (`cmd/migrate`, after goose and the catalog sync; never by a goose migration) with the effective date of go-live and a `system` actor. That step is the only writer of the initial list items, scoped versions, and workflow versions (to2-s5-F3). A test on an empty database runs it twice and checks equal row counts.

**Workflow processes.** All five allow `ATASAN`.

| Process key | Steps (first seed) | Subject of `ATASAN` | Time limit | Escalation key |
|---|---|---|---|---|
| `permohonan.time_off` | 1 `ATASAN`; 2 key `permohonan:hr-step:approve` (HR) | the requester | 72 h [Guessing, HR confirms] | `company:access:all` |
| `permohonan.day_change` | 1 `ATASAN`; fallback HR step `permohonan:hr-step:approve` when step 1 is skipped | the requester | 72 h [Guessing, HR confirms] | `company:access:all` |
| `permohonan.attendance` | 1 `ATASAN`; fallback HR step as above | the requester | 72 h [Guessing, HR confirms] | `company:access:all` |
| `overtime.order` | 1 `ATASAN`; fallback HR step `overtime:hr-step:approve` | the creator (the Atasan of the Atasan) | 24 h [Guessing, HR confirms] | `company:access:all` |
| `overtime.order_rest_day` | 1 `ATASAN`; 2 key `overtime:hr-step:approve` | the creator | 24 h [Guessing, HR confirms] | `company:access:all` |

The fallback HR step is added by the module at run time when no step is left (§1). It is not a seeded version row, so a process with one `ATASAN` step stays valid in the editor. The overdue steps of `overtime.*` escalate through the job `overtime_order_escalate` ([`overtime` flow.md](../overtime/flow.md)); `permohonan` uses `permohonan_escalate` (to-s9-F13).

A cancellation request of `permohonan` uses the process of its target request's kind (see `permohonan` flow.md). The notification templates (order approved, order needs acceptance, realization to verify, request decided, leave lapse) are Settings templates with keys listed in the plan task (BR16 of `overtime`, BR17).

## 5. Platform placement and approval

### `platform/placement`

| New reader | Use | Decision |
|---|---|---|
| `ManagerOf(ctx, db, employeeID, date) (managerEmployeeID, found)` | Approver resolution of `permohonan` and `overtime`; direct-report check | The manager of the effective assignment on the date: same rule as `EffectivePlacement` (highest priority, `period @> date`, not cancelled). One statement |
| `IsDirectReport(ctx, db, managerID, employeeID, date)` | `overtime` order **create** (BR1) only. No decision of `permohonan` or `overtime` uses it: a decision checks the stored approver of the step and the company access list now, so an Atasan change after submit never strands a step (to2-s4-F8, to2-s5-F4, AC20) | `ManagerOf(employee, date) = manager` |
| `SubordinateCTE` (sqlc fragment) | The subordinate-tree read of `permohonan` (inbox tab "Tim Saya"), `leave` (approver balance view), `overtime` (order list) | Recursive CTE to the leaf, cycle guard by path. No depth cap of any kind: the path check ends a cycle, and each level adds a new employee, so the recursion ends and a chain of 101 or more levels is read in full (to-s9-F12, to2-s5-F6, user decision Q12). Full text and the options table: [`permohonan` flow.md](../permohonan/flow.md) → Subordinate tree read (ARC decision O8, option A) |

**Index.** A partial index `employee_assignments (manager_id, employee_id) WHERE cancelled_at IS NULL`, in one migration owned by `organization` (the table owner). The existing index `(manager_id)` stays. Risk: an index build on a large table locks writes. Use `CREATE INDEX CONCURRENTLY` in a migration that disables the goose transaction (`-- +goose NO TRANSACTION`). [Likely]

### `platform/approval`

- Step type gets `ApproverKind` and `ApproverEmployeeID`. `Holders` stays for `PERMISSION` steps and excludes the maker as today.
- `advance.go` gets the `Skipped` status (§1).
- A resolved step stores its employee on the step instance of the module (`permohonan_steps`, `overtime_order_steps`). ADR 0038 moves the step instances into one platform table when a third consumer arrives. `permohonan` and `overtime` are two consumers, so each module keeps its own table now.
- The approver check for a decision: the caller is `approver_employee_id`, or the caller holds the key of a `PERMISSION` step, and the caller is not the maker. Every decision also checks the company access list of the caller now, so an approver who lost access answers 404 (to-s9-F5).

### `platform/approvalinbox` (new, user decision (4))

`overtime` order approvers decide in the shared queue `/permohonan/persetujuan`. Modules cannot import each other, so the queue reaches overtime through a port in `apps/api/internal/platform/approvalinbox`:

| Item | Decision |
|---|---|
| Interface `Source` | `Kind() string`; `ListWaiting(ctx, d DBTX, caller Caller, after *Position, limit int) ([]Item, error)` (`after` is nil for a page request and the cursor position for a continuation, so a source returns the first `limit` items strictly after it, [`permohonan` api.md](../permohonan/api.md), to4-s1-F6; the first `limit` items of the global order: `submitted_at` descending, then source name, then id; the queue asks each source for `page × take` items, merges, and cuts the page, so paging is correct across sources, [`permohonan` flow.md](../permohonan/flow.md), to2-s5-F10). The queue refuses `page × take` above 1,000 with 422 `PAGE_TOO_DEEP` before it calls a source, so `limit` is never above 1,000 and every source runs a `LIMIT` query (to3-s3-F5); `CountWaiting(ctx, d DBTX, caller Caller) (int, error)`; `Get(ctx, d DBTX, caller Caller, id string) (Detail, error)`; `Decide(ctx, tx DBTX, caller Caller, id string, in Decision) error` |
| Kinds | `OVERTIME_ORDER` (implemented by `overtime`). `permohonan` rows come from its own tables, not through the port |
| Registry | `approvalinbox.Registry` in the platform package. `internal/app` registers each source. A missing source means no items of that kind (no startup failure) |
| Rules | The source checks the step approver, the company access list, `PENDING`, and idempotency. The queue routes accept any of `permohonan:approve`, `permohonan:hr-step:approve`, `overtime:order:approve`, or `overtime:hr-step:approve` (`RequireAnyPerm`), and each source cuts its rows by its own keys. An approver who holds only an overtime key opens the queue, sees only overtime rows, and decides through the overtime source (to2-s5-F1, AC5 of `overtime`). `platform` never imports `modules/` (A08) |
| Routes | `GET /api/app/permohonan/inbox` merges the items. `GET /inbox/overtime-orders/{id}` and `POST /inbox/overtime-orders/{id}/decisions` call `Get` and `Decide` |

### `platform/plannedwork`

`CountWorkDays(ctx, db, employeeID, from, to) (workDays int, perDay []Day)` loads the range once per employee (open item O3 of `leave`). It reuses `ResolveWork` for each date inside one query plan: the reader reads the roster, the pattern, and the calendar rows of the whole range in batch, then resolves each date in memory (no query per day). A batch form for many employees comes later if the grant job needs it (it does not: the grant does not count days).

## 6. Contract and frontend notes

| Item | Change |
|---|---|
| OpenAPI | `SettingsScopeLevel` gets `leave_type`; the parameter and version schemas get an optional `leave_type_id`; the workflow step schema gets `approver_kind`. These three are additive (H06). **One change is not additive:** `approver_permission` becomes nullable (null for an `ATASAN` step), which breaks an old client that reads it as a required string. The release order of §1 applies: API with a null-tolerant BFF first, the step editor with it, and the first `ATASAN` version only after that release. A response test covers both step kinds (to2-s5-F7). `bun run --cwd packages/contract gate` and the parity test cover them |
| `permissions.yaml` | No new key in `settings` |
| Screens | The scope picker (level and combobox) and the workflow step editor (kind selector: "Atasan Langsung" or a permission key) change in the plan. The scope picker is on `/system-settings`. The step kind selector is on the version form route `system-settings/workflows/$key/versions/new` (not on `/system-settings/approvals`, which is the queue of pending changes). The selector shows "Atasan Langsung" only when the process has `allows_atasan = true`; tests cover a process with `true` and one with `false` (to2-s5-F8) |
| Wording | The step kind shows as "Atasan Langsung". The scope level shows as "Jenis Cuti/Izin" |

## 7. Risks and open points for the DESIGN review

1. **[Likely]** The `referencelist` move touches working `settings` code. The fall back is option C of `leave` flow.md §7.
2. **[Likely]** The `leave_type` scope adds a second subject to the reader. A mistake there changes values that other modules read. The plan needs a reader test per precedence pair.
3. **[Guessing]** The first time limits (72 h and 24 h) and the escalation key follow the calendar process. HR confirms them before production.
4. Resolved by user decision (5), 2026-12-24: an `ATASAN` step with no Atasan is skipped. When no step is left, the request goes to the HR queue (an HR step). Never `NO_APPROVER`, never auto-approval. Same rule for `permohonan` and `overtime`.
