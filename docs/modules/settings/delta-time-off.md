# Settings — Delta for Time Off

This delta belongs to the design of [`permohonan`](../permohonan/README.md), [`leave`](../leave/README.md), and [`overtime`](../overtime/README.md) (branch `feature/time-off`). It changes `settings`, and it names the changes in `platform/placement`, `platform/approval`, `platform/plannedwork`, and a new `platform/referencelist`. The main files of `settings` stay as they are until the plan task merges this delta into them.

Every item is `planned` (no plan file yet). Owner of this file: `ARC` (solo mode: this session). Source of the decisions: the user answers of 2026-12-24 (Q3 of round 1, Q3 of design batch 1) and the ARC decisions in the three READMEs.

## 1. Approver kind `ATASAN` in a workflow step

Today a step has `approver_permission` NOT NULL and `escalation_permission` NOT NULL (`docs/modules/settings/data.md:78`, `apps/api/internal/platform/approval/approval.go:26`). A step cannot name "the Atasan of the requester".

| Change | Decision |
|---|---|
| New column `workflow_steps.approver_kind` | `CHECK (approver_kind IN ('PERMISSION','ATASAN'))`, default `PERMISSION`. A migration backfills every old row with `PERMISSION`. The old rows keep their meaning |
| `approver_permission` | Becomes nullable. `CHECK ((approver_kind = 'PERMISSION') = (approver_permission IS NOT NULL))` |
| `escalation_permission` | Stays NOT NULL. An overdue `ATASAN` step escalates to the holders of this key (first seed: `company:access:all`, as the calendar process) |
| Contract | The workflow step schema gets `approver_kind` (enum `WorkflowApproverKind`). A response for an old client keeps `approver_permission`, null for `ATASAN`. This is additive; the frontend step editor must show the kind, so the same plan changes both (H06) |
| Maker-checker flows | `settings.change_approval`, `calendar.change_approval`, `privacy_notice.publication` stay `PERMISSION` only. The service refuses `ATASAN` in a version of a process that does not allow it (a flag on `workflow_processes`: `allows_atasan`, default false) |

`ATASAN` has two readings, fixed by the process: **relative to the requester** (`permohonan.*`) and **relative to the creator** (`overtime.*`). The step instance stores the resolved employee id at submit (`approver_employee_id`). The workflow row does not hold the reading: the module that starts the process passes the subject employee (the requester or the creator). A later change of the Atasan does not move a step that was resolved. [Likely]

**Step skipping.** An `ATASAN` step with no Atasan on the date is `SKIPPED`. A step whose resolved approver is the subject themselves (for example an Atasan who requests) is also `SKIPPED`. The pure step advance in `platform/approval/advance.go` gets a `Skipped` status that moves to the next step. When every step is skipped, the module decides: `permohonan` answers 422 `NO_APPROVER`; `overtime` approves the order at once (§ flow in `overtime`). The advance function stays pure, and the test cases are table rows.

## 2. Settings scope level `leave_type`

User decision Q3 (design batch 1): a new scope level "Jenis Cuti/Izin".

| Change | Decision |
|---|---|
| Enum `settings_scope_level` and `SettingsScopeLevel` | Add `leave_type` (after `employee_type`, before `employee`) |
| `settings_parameter_versions` | New columns `leave_type_kind` (constant `leave_type`) and `leave_type_id`. Composite FK `(leave_type_kind, leave_type_id)` → `reference_list_items (kind, id)`, RESTRICT, as `employee_type`. Index `(leave_type_id)` for the FK check (D02). The `CHECK` that exactly the column of `scope_level` is set gets one more branch. The generated `scope_key` gets the `leave_type` branch. The `EXCLUDE` constraint stays |
| Reader precedence | The reader gets a second subject: `(employee, leaveType)`. Order: employee → **leave type** → employee type → position → division → location → company → global. A parameter declares in the catalog which levels it allows (`allowed_scope_levels`). `leave_type` is allowed only on the keys of the table in §4 that list it |
| Pending change and maker-checker | Unchanged. A change at the level `leave_type` follows the same lifecycle as any other level |
| UI | The scope picker of `/system-settings` gets the level "Jenis Cuti/Izin" with a combobox of the items of the list. A parameter that does not allow it does not show it (screen delta in the plan task) |
| Existing rows | A migration test proves that every old row still satisfies the new CHECK and that the generated `scope_key` of old rows does not change (L223) |

Alternative that the user did not choose (one key per type code, such as `leave.type.menikah.max_days`): it needs a catalog entry per type and a catalog sync for each new type. Rejected by user decision Q3.

## 3. Reference list kind `leave_type` and the shared item writer

The list "Jenis Cuti/Izin" is a Data Master list of kind `leave_type`. The kind is registered by the catalog sync (`reference_list_kinds`) like `employee_type`. The seed adds the ten items of `leave` BR11 through a goose migration with a `system` actor.

The items are written by the `leave` endpoints (`POST /api/app/leave/types`), because the attributes live in `leave_types`. A module cannot import `settings` (A04), and `settings` owns the item SQL today. Decision (**ARC recommendation, option A in [`leave` flow.md](../leave/flow.md) §7**):

1. Create `apps/api/internal/platform/referencelist` with the item insert, update, activate, and deactivate functions. Their SQL moves from `settings` queries into the platform package (sqlc config for the package).
2. `settings` uses the platform package for the generic Data Master list screens. Its behavior and tests stay the same (a pure move).
3. `leave` uses the same package inside its transaction that also writes `leave_types`.
4. An archtest rule keeps `platform/referencelist` free of `modules/` imports (A08).

Risk: a refactor of working code in `settings`. Mitigation: the move is a separate plan task with the existing tests as the guard. Reversible: yes. If the DESIGN review rejects it, option C of the `leave` flow is the fall back.

The generic Data Master screen for the list kind `leave_type` is hidden: the list has no generic edit screen, because its attributes need the leave screen (`/data-master/jenis-cuti`). The generic list engine skips a kind that carries the flag `managed_by_module` (new column on `reference_list_kinds`, default false). [Likely]

## 4. Catalog additions

New categories: **Permohonan**, **Cuti**, **Lembur** (the category list is catalog data). Every parameter has a type, a unit, a minimum, a maximum, a first value, the allowed scope levels, and the sensitivity (maker-checker). Values marked [Guessing] are first values for HR to confirm.

| Key | Category | Type, unit | Allowed levels | Min / max | First value | Sensitive |
|---|---|---|---|---|---|---|
| `leave.annual.days` | Cuti | integer, days | global | 0 / 60 | 12 | yes |
| `leave.annual.eligible` | Cuti | bool | global, employee type | – | true | yes |
| `leave.annual.expiry_months` | Cuti | integer, months | global | 0 / 36 | 6 | yes |
| `leave.annual.carry_over_max_days` | Cuti | integer, days | global | 0 / 30 | 0 | yes |
| `leave.comp.expiry_days` | Cuti | integer, days | global | 1 / 365 | 90 | yes |
| `leave.adjust_import.max_rows` | Cuti | integer, rows | global | 1 / 2,000 | 2,000 [Guessing] | no |
| `leave.type.max_days_per_request` | Cuti | integer, days | global, leave type | 1 / 400 | per type (leave seed), global 30 [Guessing] | yes |
| `permohonan.backdate.max_work_days` | Permohonan | integer, work days | global, leave type | 0 / 30 | 1, annual 0, sick 3 | yes |
| `permohonan.attachment.from_day` | Permohonan | integer, day number | global, leave type | 1 / 30 | 2 | no |
| `permohonan.expire_after_days` | Permohonan | integer, days | global | 1 / 90 | see `permohonan` README BR18 | no |
| `overtime.eligible` | Lembur | bool | global, position, employee type | – | true | yes |
| `overtime.max_minutes_per_day` | Lembur | integer, minutes | global | 0 / **240** | 240 | yes |
| `overtime.max_minutes_per_week` | Lembur | integer, minutes | global | 0 / **1,080** | 1,080 | yes |
| `overtime.holiday_work.full_day_min_percent` | Lembur | integer, percent | global | 1 / 100 | 100 | yes |
| `overtime.holiday_work.half_day_min_percent` | Lembur | integer, percent | global | 1 / 100 | 50 | yes |
| `overtime.realization.delay_minutes` | Lembur | integer, minutes | global | 0 / 1,440 | 120 [Guessing] | no |

The two bold maxima are the legal ceiling of PP 35/2021 Pasal 26 ayat 1 (open item O3 of `overtime`). The catalog already holds a per-parameter maximum, so no new mechanism is needed. A version above the maximum answers 422 at the existing validation. [Likely]: check that each existing catalog entry type supports `min`, `max`, and `unit`; if a type lacks `max` for integers, the plan adds it. The check `half_day_min_percent <= full_day_min_percent` is a cross-key rule in the service (422 `INVALID_RANGE`), not a catalog feature.

Rows of `permohonan.expire_after_days` and the exact keys of `permohonan` are in [`permohonan` README](../permohonan/README.md) BR18 and BR23; this table is the one place that lists them with their bounds. Seeds for the leave-type numbers (`leave.type.max_days_per_request` and the two `permohonan` keys per type) are scoped versions inserted by the seed migration with the effective date of go-live and a `system` actor.

**Workflow processes.** All five allow `ATASAN`.

| Process key | Steps (first seed) | Subject of `ATASAN` | Time limit | Escalation key |
|---|---|---|---|---|
| `permohonan.time_off` | 1 `ATASAN`; 2 key `permohonan:approve` (HR) | the requester | 72 h [Guessing] | `company:access:all` |
| `permohonan.day_change` | 1 `ATASAN` | the requester | 72 h [Guessing] | `company:access:all` |
| `permohonan.attendance` | 1 `ATASAN` | the requester | 72 h [Guessing] | `company:access:all` |
| `overtime.order` | 1 `ATASAN` | the creator (the Atasan of the Atasan) | 24 h [Guessing] | `company:access:all` |
| `overtime.order_rest_day` | 1 `ATASAN`; 2 a key set by the company (first seed `overtime:order:approve`) | the creator | 24 h [Guessing] | `company:access:all` |

A cancellation request of `permohonan` uses the process of its target request's kind (see `permohonan` flow.md). The notification templates (order approved, order needs acceptance, realization to verify, request decided, leave lapse) are Settings templates with keys listed in the plan task (BR16 of `overtime`, BR17).

## 5. Platform placement and approval

### `platform/placement`

| New reader | Use | Decision |
|---|---|---|
| `ManagerOf(ctx, db, employeeID, date) (managerEmployeeID, found)` | Approver resolution of `permohonan` and `overtime`; direct-report check | The manager of the effective assignment on the date: same rule as `EffectivePlacement` (highest priority, `period @> date`, not cancelled). One statement |
| `IsDirectReport(ctx, db, managerID, employeeID, date)` | `overtime` create (BR1), `permohonan` decision (BR3) | `ManagerOf(employee, date) = manager` |
| `SubordinateCTE` (sqlc fragment) | The subordinate-tree read of `permohonan` (inbox tab "Tim Saya"), `leave` (approver balance view), `overtime` (order list) | Recursive CTE, depth limit 10, cycle guard by path. Full text and the options table: [`permohonan` flow.md](../permohonan/flow.md) → Subordinate tree read (ARC decision O8, option A) |

**Index.** A partial index `employee_assignments (manager_id, employee_id) WHERE cancelled_at IS NULL`, in one migration owned by `organization` (the table owner). The existing index `(manager_id)` stays. Risk: an index build on a large table locks writes. Use `CREATE INDEX CONCURRENTLY` in a migration that disables the goose transaction (`-- +goose NO TRANSACTION`). [Likely]

### `platform/approval`

- Step type gets `ApproverKind` and `ApproverEmployeeID`. `Holders` stays for `PERMISSION` steps and excludes the maker as today.
- `advance.go` gets the `Skipped` status (§1).
- A resolved step stores its employee on the step instance of the module (`permohonan_steps`, `overtime_order_steps`). ADR 0038 moves the step instances into one platform table when a third consumer arrives. `permohonan` and `overtime` are two consumers, so each module keeps its own table now.
- The approver check for a decision: the caller is `approver_employee_id`, or the caller holds the key of a `PERMISSION` step, and the caller is not the maker.

### `platform/plannedwork`

`CountWorkDays(ctx, db, employeeID, from, to) (workDays int, perDay []Day)` loads the range once per employee (open item O3 of `leave`). It reuses `ResolveWork` for each date inside one query plan: the reader reads the roster, the pattern, and the calendar rows of the whole range in batch, then resolves each date in memory (no query per day). A batch form for many employees comes later if the grant job needs it (it does not: the grant does not count days).

## 6. Contract and frontend notes

| Item | Change |
|---|---|
| OpenAPI | `SettingsScopeLevel` gets `leave_type`; the parameter and version schemas get an optional `leave_type_id`; the workflow step schema gets `approver_kind`. All are additive (H06). `bun run --cwd packages/contract gate` and the parity test cover them |
| `permissions.yaml` | No new key in `settings` |
| Screens | The scope picker (level and combobox) and the workflow step editor (kind selector: "Atasan Langsung" or a permission key) change in the plan. The screens are `/system-settings` and `/system-settings/approvals` |
| Wording | The step kind shows as "Atasan Langsung". The scope level shows as "Jenis Cuti/Izin" |

## 7. Risks and open points for the DESIGN review

1. **[Likely]** The `referencelist` move touches working `settings` code. The fall back is option C of `leave` flow.md §7.
2. **[Likely]** The `leave_type` scope adds a second subject to the reader. A mistake there changes values that other modules read. The plan needs a reader test per precedence pair.
3. **[Guessing]** The first time limits (72 h and 24 h) and the escalation key follow the calendar process. HR confirms them before production.
4. The Atasan skip rule (an Atasan who requests skips their own step) is a design choice. A requester with no Atasan and no HR step can have every step skipped. `permohonan` refuses it (422 `NO_APPROVER`). The user may prefer auto-approval. Open question.
