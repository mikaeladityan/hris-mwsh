# Organization

Status: implemented (records done 2026-12-22, solo mode; Ready again 2026-12-22 after design batch 1 and 2)
Owner modules: backend `apps/api/internal/modules/organization/`, contract `packages/contract/openapi/paths/organization.yaml`, form schemas `packages/shared/src/organization/`, frontend `apps/web/src/features/organization/`
Base path: `/api/app/organization`
Plans: [`2026-12-22-hr-core`](../../plans/2026-12-22-hr-core.md)
Design scope: `product` with [`employee`](../employee/README.md) (`docs/prd/README.md` → Design session scope). The two modules share one job, `hr-core`.

## Purpose

Organization keeps where and under which terms an employee works over time: versioned assignments
(division, position, location, employee type, work arrangement, reporting line) and versioned
contracts with their contract types. A change adds a dated row and never rewrites history. The
effective primary assignment sets the Jabatan of the employee account. Other modules read the structure
of an employee as of a date.

## Problem and impact

- Problem: divisions and positions exist, but nothing links a person to them. HRIS has no work
  location, work arrangement, contract, or reporting line per person, and no history of a placement.
  Today an administrator sets the Jabatan of an account by hand, so the Jabatan can differ from the real post.
- Who has it: HR operations (record placement and contracts), managers (who reports to whom), and
  every module that needs a structure by date (attendance, leave, payroll, Settings scope).
- Outcome: HR records a primary, temporary, or business travel assignment with a period, a work
  arrangement ("mode kerja"), and a manager, and records contracts of a contract type that HR manages.
  A read "as of a date" returns the structure that applied then. The account of the employee holds the Jabatan of
  its primary assignment. An expiring contract triggers a warning and never removes the employee.
- Success signal: data for an old date keeps the old structure; overlapping assignments with the same
  priority are refused; a fixed-term contract over the legal total is refused; the account Jabatan follows the primary
  assignment; a contract warning reaches the HR holders (issue #13 acceptance criteria; Q6, Q15; design batch 1 and 2).
- Non-goals (neighbors only):
  - Company, location, employee type, location type masters: they stay in `settings`. Organization references them.
  - Divisions and positions masters and the screen "Struktur Organisasi": they stay in `rbac`.
  - Geofences, location groups, work schedules, and any attendance rule that uses the work arrangement (PRD `attendance`, `schedule`). The arrangement is data only here.
  - Business travel orders (PRD `travel`). HR may create a `business_travel` assignment now.
  - Salary and allowance data (payroll); organization chart screen (Q14).
  - Employee import (#18), account activation (#16), simplified RBAC (#14), company access scope rows.
  - Transfer between companies, rehire.
- Affected modules and data: new module `organization`; `employee` (every row belongs to an employee; its create function writes the first assignment); `user` (Jabatan code moves to shared code); `settings` (reference list kinds `assignment_type`, `work_arrangement`; parameters; reader subject; master data screen); `rbac` (divisions and positions are referenced; two lookups); `me/notification`; River worker (two jobs); `apps/web` (tabs in the employee detail, one worklist, one Data Master screen).

## Codebase findings

What `settings` already owns, and what this module owns (overlap decision, Q14):

| Concept | Owner today | Decision |
|---|---|---|
| Company (legal entity) | `settings` master data (`companies`) | Stays. Employee holds `company_id`. |
| Work location with type and IANA time zone | `settings` master data (`locations`, `location_type` list) | Stays. Assignment references `locations.id`. |
| Employee type | `settings` reference list `employee_type` | Stays. Assignment carries the employee type (versioned). |
| Division tree, position (rank) | `rbac` (`divisions`, `positions`) | Stay. Assignment references them. |
| Jabatan (division + position + permissions) | `rbac` roles | Stays. The effective primary assignment selects the Jabatan of the account (BR12). |
| Work arrangement ("mode kerja"), assignment type | none | New reference list kinds, managed in Settings master data (the generic list mechanism fits: code, name, active, order). |
| Contract type (name, category, default duration) | none | New table owned by `organization`; attributes do not fit the generic list (design batch 1). |
| Contract, assignment, reporting line | none | `organization` owns them. |
| Parameter values at division, position, employee type, location scopes | `settings` reader | Stays. The reader subject is filled from the effective assignment (BR26). |

Exists:
- `locations` belong to one company (`apps/api/migrations/00003_settings.sql:81-106`).
- `reference_list_items` have code, name, sort order, active (`00003_settings.sql:58-70`).
- `divisions` has `parent_id` and a soft delete; `positions` has `rank`; `roles` has a unique pair (division, position) (`00001_hris_init.sql:16-39`, `:176`).
- The reader resolves employee, employee type, position, division, location, company, global (`docs/modules/settings/README.md` BR5; subject in `docs/modules/settings/flow.md:121`).
- Lookups for companies, locations, and reference lists exist (`packages/contract/openapi/paths/settings.yaml:1187-1250`). `GET /rbac/divisions` and `/rbac/positions` need a `system:*` manage key (issue #14).
- The Jabatan rules (`assertRoleAssignable`) and the session revoke live in `apps/api/internal/modules/user/assign.go` (moved to `apps/api/internal/platform/accountadmin/accountadmin.go:245`, `AssertRoleAssignable`, in `aa917c2a`) and `service.go`. A Jabatan change revokes sessions (since SP-BR12 it calls `StampSessions`, `apps/api/internal/platform/accountadmin/accountadmin.go:95`, and revokes no session).
- The `settings` no-overlap pattern `EXCLUDE USING gist` with `daterange` (`00003_settings.sql:178-184`); `platform/notify`; `platform/jobs` (River).
- The Settings master data screen has one panel per list (`docs/modules/settings/ui.md` → Master data).

Reuse: the shared account code (Q-B of `employee`), `EXCLUDE USING gist`, the Settings reference lists and lookups, the reader, River, `platform/notify`, the company scope helper.

Affected: `rbac` division and position deletes must refuse when an assignment uses them (D11; not read in this session, design names the check). The `user` module reads `employees.account_id` to refuse manual Jabatan changes (BR13 of `employee`).

Not found:
- No assignment, contract, manager, work arrangement, or contract type table or endpoint.
- No `/lookups` for divisions and positions.
- Development data: not read. No employee data exists.

Practice (accessed 2026-12-22):
- Practice: Fixed-term employment agreements (PKWT) by period last at most 5 years including extensions; PKWT is not allowed for permanent work. Source: PP 35/2021 Pasal 8, <https://peraturan.bpk.go.id/Details/161904/pp-no-35-tahun-2021>; Bisnis.com, <https://ekonomi.bisnis.com/read/20210222/12/1359469/pp-turunan-uu-cipta-kerja-masa-pkwt-tambah-panjang> [Certain for 5 years; counting across gaps is [Menebak] (ASSUMPTION A2)]
- Practice: A worker has work relationships with assignments; changes are effective dated and a sequence number orders changes on one date. Source: Oracle HCM, Assignments, <https://docs.oracle.com/en/cloud/saas/human-resources/fawhr/assignments.html> [Certain]
- Practice: A correction fixes a row with no new history; an update adds a row. Source: Oracle, Date Effective Correction, <https://docs.oracle.com/en/cloud/saas/human-resources/farws/Date_Effective_Correction.html> [Certain]
- Practice: Reject overlapping periods per key with `EXCLUDE USING GIST` and `daterange` `[from, to)`. Source: PostgreSQL Range Types, <https://www.postgresql.org/docs/14/rangetypes.html> [Certain]
- Practice: Avoid bitemporal tables; forbid retroactive change or store the input with each action. Source: Fowler, Bitemporal History, <https://martinfowler.com/articles/bitemporal-history.html> [Certain]
- Practice: A hierarchy cycle is prevented by a check on write with a recursive query. Source: PostgreSQL WITH RECURSIVE, <https://www.postgresql.org/docs/current/queries-with.html> [Likely]

Recommendation: append-only dated rows; one assignment table with a type and a priority snapshot; no overlap by database exclusion; contracts and contract types in their own tables; the Jabatan change by shared account code.

## Actors and permissions

| Actor | Can | Permission key | Scope (S05) | Status |
|---|---|---|---|---|
| HR viewer | Read assignments, reporting lines, contracts, contract types, the expiring contract worklist | `employee:read` (view) | Employees of the companies in the actor's access list; others 404 | implemented |
| HR operator | Create, close, and cancel assignments and contracts (and the first assignment through the create form of `employee`) | `employee:manage` (manage) | Same. The Jabatan that an assignment selects must hold only keys that the operator holds (BR13) | implemented |
| Master data administrator | Manage contract types, and the lists `assignment_type` and `work_arrangement` | `master-data:manage` (existing) | Contract types and the two lists are global | implemented |
| Settings maker, checker | Set the priority of each assignment type, the expiry window, the backdate limit, the fixed-term limit | `settings:manage`, `settings:approve` (existing) | As Settings | implemented |
| Any active account | Read lookups of divisions and positions (id, name, active) | none | All | implemented |
| Worker (River) | Send contract expiry notifications; apply a future primary assignment to the account Jabatan | n/a | n/a | implemented |

No new permission key. Placement and contract follow `employee:read` and `employee:manage` (issue #13 business rule; Q9). A system
position passes every permission check. Do not use it to show a 403 or a hidden control.

## Scope

In scope:
- Assignment: type, priority, period, division, position, location, employee type, work arrangement, manager (BR1–BR11).
- The account Jabatan that follows the effective primary assignment (BR12, BR13).
- Work arrangement list with seeds (BR15).
- Contract types (own table and Data Master screen), contracts, the fixed-term cap, and the expiry job (BR16–BR22).
- Company scope and permission on every row (BR23).
- Two lookups: divisions and positions (BR24).
- Parameters and lists in the catalog (BR25), reader subject (BR26).

Out of scope: see Problem and impact → Non-goals.

## Business rules

Terms: a "row" is one assignment or one contract row. An assignment period is `[from, to)`: the end date is the first day that the row no longer applies. A contract end date is its last day (inclusive); design may store it as the next day. An empty end date means "no end". Dates are business dates: the reads, the daily jobs, and the checks of "today" use the zone `BUSINESS_TIME_ZONE` (default `Asia/Jakarta`), and a create of an employee uses the zone of the chosen location. The Settings values of a write (priority, backdate limit N, fixed-term limit L) are read on the business date of the write, not on the start date of the row. "Primary assignment" means an assignment whose type is the item PRIMARY of the list `assignment_type`.

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| BR1 | An assignment row holds: employee, assignment type, division, position, location, employee type, work arrangement, manager (an employee, optional), start date, end date (optional), and a status "live" or "cancelled". All fields but the manager and the end date are required. The company of the row is the company of its employee. The create function of `employee` writes the first primary assignment, with the join date as the start date. | Issue #13; Q5; design batch 2 (user: location and employee type required) | DB + service | implemented |
| BR2 | The assignment type is an item of the reference list `assignment_type`. Its priority is a Settings parameter, one value per type. A type with no priority value cannot be used (422). A higher number means a higher priority. The row stores the priority that it used. | Issue #13; Q5 | service | implemented |
| BR3 | Two live assignments of one employee with the same stored priority never overlap in time. The server refuses the second with 409. | Issue #13 acceptance; Q5 | DB exclusion | implemented |
| BR4 | Two live assignments with different priority may overlap. On a date, the assignment with the highest priority is the effective assignment of the employee. | Issue #13 (priority rule); Q5 | service (read) | implemented |
| BR5 | The location of an assignment belongs to the company of the employee. Otherwise 422. | Q10 of `employee`; ADR 0035 | service | implemented |
| BR6 | The manager is another employee of the same company (ASSUMPTION A1). An employee cannot be its own manager, and the chain of managers has no cycle on any date of the new row. A cycle answers 422. | Q5 | service | implemented |
| BR7 | A division, position, location, employee type, work arrangement, and assignment type chosen for a new row must be active (division: not soft-deleted). An inactive item answers 422. A past row keeps its item. | Q5; D11 | service | implemented |
| BR8 | A live row is never edited. A change adds a new row that starts on date D. The system closes the previous live row of the same type by setting its end date to D. That close is the only change to an existing row. | Q15; Fowler | service | implemented |
| BR9 | The first assignment or contract of an employee may start on any past date. Later rows may start at most N days before today. N is a Settings parameter (seed 90). A change before that limit answers 422. A change that starts before the start date of the row that it closes answers 422. | Q15 | service | implemented |
| BR10 | A wrong row is cancelled with a reason. The row gets `cancelled_at`, the reason, and the actor. A cancelled row never applies and never blocks an overlap. HR then adds the correct row. | Q15; Oracle correction | service | implemented |
| BR11 | A read "as of date D" returns the rows that apply on D with their stored ids. A later restructuring, rename, or move of a division does not change the answer. | Issue #13 BR and AC; Q15 | service | implemented |
| BR12 | The account of an employee holds the Jabatan of the pair (division, position) of the effective PRIMARY assignment. A primary row that is effective today changes the Jabatan in the same transaction as the write. A primary row that starts later changes it on its start date by a daily job. A temporary or business travel row never changes the Jabatan. When no Jabatan exists for the pair, the write answers 422 (ASSUMPTION A7). A change of the Jabatan revokes the sessions of the account. | Design batch 1 (user, 2026-12-22) | service + River job | implemented |
| BR13 | The Jabatan change of BR12 follows the same rules as the User menu: it takes the `RBAC_GRANT` lock; a Jabatan with a developer or system position answers 403; an actor that is not a system account may select only a Jabatan whose keys the actor holds (S2-F2), else 403; an actor cannot change the Jabatan of its own account, so its own assignment write answers 403. The daily job does not trust the stored decision: on the effective date it checks again, in this order: (1) the target Jabatan is not a developer or system Jabatan; (2) the deciding actor, stored on the assignment row as `decided_by_account_id`, is still active and its current keys still cover the keys of the target Jabatan (S2-F2). When a check fails, the job does not change the account Jabatan, keeps the assignment row live, writes one log line with the employee number and the reason, and sends one in-app notification to each account that holds `employee:manage` in the company scope of the employee (one per row and day). The notification links to `/employee/<id>`. The next daily run checks again. | `apps/api/internal/platform/accountadmin/accountadmin.go:245` (`AssertRoleAssignable`), `apps/api/internal/platform/accountadmin/accountadmin.go:95` (`StampSessions`); S14 | shared account code | implemented |
| BR14 | A new row for a final employee (INACTIVE or CANCELLED) answers 409. Reads stay allowed. | Q4 of `employee`; BR7 of `employee` | service | implemented |
| BR15 | The work arrangement is an item of the reference list `work_arrangement`, managed by HR in Settings master data. The seeds are "Full WFO" and "Hybrid". The value is data only in this job; attendance uses it later. A row cannot be saved without it. | Design batch 2 (user, 2026-12-22) | service + seed | implemented |
| BR16 | A contract type has a unique name, a category (Tetap/PKWTT, Berbatas waktu/PKWT, or Lainnya), an optional default duration in months, and an active flag. Contract types are global. The category cannot change after a contract uses the type. A used type is deactivated, not deleted. | Design batch 1 (user, 2026-12-22) | service + DB | implemented |
| BR17 | A contract row holds: employee, contract type, contract number, start date, end date, and a status "live" or "cancelled". One employee has no two live contracts that overlap (409). A category Berbatas waktu needs an end date. A category Tetap has no end date when it is created (the system close of BR8 may set one later). A category Lainnya may have one (ASSUMPTION A9). | Issue #13; Q6 | DB exclusion + service | implemented |
| BR18 | When the contract type has a default duration of N months, the form fills the end date with the start date plus N months, minus one day. HR may change it. The server stores the date that it receives. | Design batch 1 (user, 2026-12-22) | UI + service | implemented |
| BR19 | For a contract of the category Berbatas waktu, the server sums the calendar days (start and end day included) of all live contracts of that category of the employee, including the new row. The limit is the number of days from the earliest start date of those contracts to the same date plus L years, L from a Settings parameter (seed 5). A sum over the limit answers 422. Contracts of the other categories do not count. | PP 35/2021 Pasal 8; Q6; design batch 1 | service | implemented |
| BR20 | A contract row follows the rules BR8 to BR10 and BR14: no edit, a new row for a change, close the previous row, cancel with a reason. | Q15 | service | implemented |
| BR21 | A contract that ends does not change the employee state and does not delete the employee. | Issue #13 | service | implemented |
| BR22 | A daily job finds live contracts that end within W days (W is a Settings parameter, seed 30). It sends one in-app notification per contract and window to each holder of `employee:manage` whose company access list holds the company of the employee. Re-runs send no second notification for the same contract. The notification links to `/organization/contracts/expiring`. | Issue #13; Q6 | River job + notify | implemented |
| BR23 | A read or write of an assignment, a contract, or a manager outside the company access list of the actor answers 404 (a list leaves it out). Read needs `employee:read`; write needs `employee:manage`. Contract types and the two lists need `master-data:manage` to write. The read of contract types is a lookup that needs no permission key (BR24), like the division and position lookups. Every mutation writes one activity log line in the same transaction, with employee number, row id, action, and field names. | ADR 0035; Q9; S02 | service | implemented |
| BR24 | Three lookups return data for every active account with no permission key: divisions and positions (id, name, active; no `rank`, no `parent_id`), and contract types (id, name, category, default duration in months, active; DESIGN review r1, o2-F1). The division and position lookups leave out protected positions (`rbac.IsProtectedRole`: a developer Role or a system position), so a client never offers a Jabatan that BR13 refuses. | Q16; issue #13, #14 | service | implemented |
| BR25 | The priority per assignment type, the notification window W, the backdate limit N, and the fixed-term limit L are Settings parameters. The lists `assignment_type` and `work_arrangement` are data, with seeds. The code holds no value. | User decision "no hardcode"; issue #13 | catalog seed | implemented |
| BR26 | The Settings reader subject for an employee is filled from the effective assignment (BR4) on the business date: division, position, location (and so company), and employee type. | Q11 of `employee`; Settings BR5 | service | implemented |

## Acceptance criteria

| ID | Rule | Given / when / then | Screen | Covered by |
|---|---|---|---|---|
| AC1 | BR1, BR8, BR11 | Given employee E has a primary assignment in division D1 from 2026-01-01, when HR records a change to division D2 from 2026-07-01, then the first row ends on 2026-07-01 (exclusive end), a read as of 2026-03-01 returns D1, and a read as of 2026-07-01 returns D2. | `/employee/$id` (tab Penempatan) | service test |
| AC2 | BR3 | Given E has no assignment, when two parallel requests create a primary assignment from 2026-01-01, then one reply is 201 and the other is 409. | `/employee/$id` | service test (parallel) |
| AC3 | BR2, BR3 | Given priorities primary 1, temporary 2, and travel 2, and E has a temporary assignment [2026-03-01, 2026-04-01), when HR adds a travel assignment [2026-03-15, 2026-03-20), then the reply is 409. | `/employee/$id` | service test |
| AC4 | BR4 | Given a primary assignment (priority 1) with location L1 and a temporary assignment (priority 2) [2026-03-01, 2026-04-01) with location L2, when the structure of E is read as of 2026-03-10, then the effective assignment is the temporary one (L2). As of 2026-04-01 it is the primary (L1). | `/employee/$id` | service test |
| AC5 | BR2 | Given assignment type "Temporary" has no priority value in Settings, when HR creates a temporary assignment, then the reply is 422. | `/employee/$id` | service test |
| AC6 | BR5 | Given employee E of company A and location L of company B, when HR creates an assignment with L, then the reply is 422. | `/employee/$id` | service test |
| AC7 | BR6 | Given E1 reports to E2, when HR sets E2's manager to E1 for an overlapping period, then the reply is 422 (cycle). When HR sets E1 as its own manager, the reply is 422. | `/employee/$id` | service test |
| AC8 | BR6 | Given employee M of company B, when HR sets M as manager of E of company A, then the reply is 422 (ASSUMPTION A1). | `/employee/$id` | service test |
| AC9 | BR7 | Given division D is soft-deleted, when HR creates an assignment with D, then the reply is 422. A row created before keeps D when read. A deactivated work arrangement answers 422 too. | `/employee/$id` | service test |
| AC10 | BR8 | Given a live row, when a client sends an edit of its division in place, then the API has no such endpoint (404 or 405) and the row stays unchanged. | - | contract test |
| AC11 | BR9 | Given the backdate limit N = 90 and today 2026-12-22, when HR adds a change row that starts 2026-09-23, then it is accepted (90 days back). A row that starts 2026-09-22 answers 422. | `/employee/$id` | service test (fixed clock) |
| AC12 | BR13 | Given the Jabatan of (division D, position P) holds a key that the HR operator lacks, when HR submits the create form with D and P, then the reply is 403 and no employee, account, or assignment is saved. A pair whose Jabatan is a system Jabatan answers 403 too. | `/employee/new` | service test |
| AC13 | BR10 | Given a wrong live row R, when HR cancels R with a reason and adds the correct row for the same period, then R never applies and no overlap error appears. A cancel without a reason answers 422. | `/employee/$id` | service test |
| AC14 | BR11 | Given a row used on 2026-03-01 with division D (named "Sales"), when D is renamed to "Commerce" and moved under another parent, then a read as of 2026-03-01 returns the id of D. | `/employee/$id` | service test |
| AC15 | BR14 | Given E is INACTIVE, when HR adds an assignment or a contract, then the reply is 409 and no row is written. | `/employee/$id` | service test |
| AC16 | BR12 | Given the account of E holds Jabatan J1 and HR records a primary change to the pair of Jabatan J2 that starts today, then the account holds J2 after the same request, and its refresh tokens are revoked. | `/employee/$id` | service test |
| AC17 | BR12 | Given a primary change to J2 that starts 2027-01-01, when the daily job runs on 2026-12-31, then the account holds J1. When it runs on 2027-01-01, the account holds J2 and its sessions are revoked. | - | job test (fixed clock) |
| AC18 | BR12 | Given no Jabatan exists for the pair (D, P), when HR records a primary change to (D, P), then the reply is 422 and no row is written. | `/employee/$id` | service test |
| AC19 | BR12 | Given a temporary assignment with another division, when it becomes effective, then the account Jabatan is unchanged. | - | service test |
| AC20 | BR13 | Given account A owns employee E, when A (with `employee:manage`) records a primary change for E, then the reply is 403 and nothing changes. | `/employee/$id` | service test |
| AC21 | BR15 | Given the seeds, then the list `work_arrangement` holds "Full WFO" and "Hybrid". When HR saves an assignment without a work arrangement, then the reply is 422. | `/employee/new` | service test |
| AC22 | BR16 | Given contract type "Kontrak" in category Berbatas waktu is used by a contract, when an administrator changes its category, then the reply is 409. A second type with the same name (any letter case) answers 409. | `/master-data/contract-types` | service test |
| AC23 | BR16 | Given a contract type used by a contract, when an administrator deletes it, then the reply is 409 and deactivate succeeds. An unused type can be deleted. | `/master-data/contract-types` | service test |
| AC24 | BR17 | Given contract C1 with start 2026-01-01 and last day 2026-12-31, when HR adds contract C2 that starts 2026-12-01, then the reply is 409. A C2 that starts 2027-01-01 is accepted. | `/employee/$id` (tab Kontrak) | service test |
| AC25 | BR17 | Given a contract of the category Berbatas waktu with no end date, then the reply is 422. A contract of the category Tetap with an end date answers 422. | `/employee/$id` | service test |
| AC26 | BR18 | Given contract type "Kontrak 12 bulan" with default duration 12, when HR enters start date 2026-01-15, then the form fills the end date 2027-01-14. HR may change it to 2026-12-31, and the server stores 2026-12-31. | `/employee/$id` | UI test + service test |
| AC27 | BR19 | Given L = 5 years and contract A (category Berbatas waktu) from 2024-01-01 to 2027-12-31 (1461 days), when HR adds contract B of the same category from 2028-01-01 to 2028-12-31 (366 days), then the total is 1827 days, equal to the limit (2024-01-01 to 2029-01-01 = 1827 days), and B is accepted. | `/employee/$id` | service test |
| AC28 | BR19 | Given the same A, when HR adds contract B from 2028-01-01 to 2029-01-01 (367 days), then the total is 1828 days, over the limit of 1827, and the reply is 422. | `/employee/$id` | service test |
| AC29 | BR19 | Given the same A, when HR adds contract B of the category Tetap or Lainnya, then B is accepted and the total of A is unchanged. | `/employee/$id` | service test |
| AC30 | BR21 | Given a contract that ended yesterday, when the daily job runs, then the employee is still in the same state and still exists. | - | job test |
| AC31 | BR22 | Given W = 30 and a contract that ends in 30 days, when the job runs twice on the same day, then each eligible HR account has exactly one notification for that contract. A contract that ends in 31 days has none. | - | job test |
| AC32 | BR22, BR23 | Given HR account H1 with company A only and H2 with company B only, and a contract of an employee of company A that ends in 10 days, when the job runs, then only H1 gets a notification. | - | job test |
| AC33 | BR23 | Given actor G with company X only, when G reads, adds, or cancels an assignment or contract of an employee of company Y, then each reply is 404. | `/employee/$id` | service test |
| AC34 | BR23 | Given an actor with `employee:read` only, when the actor adds an assignment, then the reply is 403. | `/employee/$id` | service test |
| AC35 | BR24 | Given an active account with no permission key, when it calls the division lookup, then the reply lists divisions with id, name, and active only. A caller that is not logged in gets 401. | - | service test |
| AC36 | BR25 | Given the code reads the key `organization.contract.expiry_window_days` and the catalog seed lacks it, when the archtest runs, then it fails and names the key. | - | archtest |
| AC37 | BR26 | Given E has an effective assignment in position P and employee type T on 2026-05-01, when a feature reads a parameter for E with business date 2026-05-01, then the reader receives the subject with P and T. | - | reader test |
| AC38 | BR9 | Given an employee with no assignment, when the create function writes the first assignment that starts 2020-01-01, then it is accepted. | `/employee/new` | service test |
| AC39 | BR9 | Given the latest live primary row of E starts on 2026-06-01, when HR adds a change row that starts on 2026-03-01, then the reply is 422 and no row changes. | `/employee/$id` | service test |
| AC40 | BR20 | Given a live contract C1 from 2026-01-01 with no end of the category Tetap, when HR replaces it from 2026-07-01 with contract C2, then C1 ends so that its last day is 2026-06-30, and a read as of 2026-03-01 returns C1. When HR cancels C2 without a reason the reply is 422. | `/employee/$id` (tab Kontrak) | service test |
| AC41 | BR13 | Given a future primary change decided by actor D for Jabatan J2, and J2 becomes a system Jabatan (or gains a key that D no longer holds, or D is deactivated) before the start date, when the daily job runs on the start date, then the account keeps J1, the assignment row stays live, one log line exists, and each account with `employee:manage` in the employee company scope gets one notification. A second run the same day sends no second notification. | - | job test (fixed clock) |
| AC42 | BR13 | Given the case of AC41, when the cause is removed (D regains the key) and the job runs the next day, then the account holds J2 and its sessions are revoked. | - | job test (fixed clock) |
| AC43 | BR24 | Given an active account with no permission key, when it calls the contract type lookup, then the reply lists id, name, category, default months, and active only. A caller that is not logged in gets 401. `GET /contract-types` of the data master screen is not a route. | `/employee/$id` | service test |
| AC44 | BR1, BR11 | Given an employee with three rows (one cancelled, one closed, one live), when a client calls the assignment list without `as_of`, then the reply holds all three rows, newest start first, with their status. With `as_of` = a date inside the closed row, the reply holds only the rows that apply on that date and are not cancelled. | `/employee/$id` | service test |

QA scope: black box AC1–AC44 (two companies, two HR accounts, a clock that can move, a worker run); white box BR1–BR26. `feature-plan` copies this line into `Execution Context`.

## Abuse cases

| ID | Case | Attack | Expected result | Rule | Test | Status |
|---|---|---|---|---|---|---|
| AB1 | Cross-company write | HR of company X sends the employee id or a location id of company Y | 404 (employee), 422 (location of another company) | BR5, BR23 | AC6, AC33 | implemented |
| AB2 | Overlap race | Two parallel requests add overlapping rows with the same priority | One success, one 409 | BR3 | AC2, AC3 | implemented |
| AB3 | History rewrite | A client edits or deletes a live row in place | No endpoint; only add, close by the service, and cancel with a reason | BR8, BR10 | AC10 | implemented |
| AB4 | Backdate abuse | HR starts a change far in the past | 422 beyond N days | BR9 | AC11 | implemented |
| AB5 | Contract cap bypass | HR splits a long fixed-term contract into short rows | The sum of all live rows of the category is checked | BR19 | AC27, AC28 | implemented |
| AB6 | Manager cycle | HR builds a loop of managers | 422 | BR6 | AC7 | implemented |
| AB7 | Lookup leak | A lookup returns `rank`, `parent_id`, or other fields | The reply holds id, name, and active only | BR24 | AC35 | implemented |
| AB8 | Notification flood | The job reruns and sends repeated notifications | One notification per contract and window | BR22 | AC31 | implemented |
| AB9 | Cancelled row blocks | A cancelled row still blocks an overlap | A cancelled row never blocks | BR10 | AC13 | implemented |
| AB10 | Privilege escalation by placement | HR picks a division and position whose Jabatan holds keys that HR lacks, or a system Jabatan, or edits its own assignment | 403; nothing saved | BR13 | AC12, AC20 | implemented |
| AB11 | Stale future change | A future primary change selects a Jabatan that becomes protected, or gains keys that the deciding actor lacks, before its date | The job checks again, does not apply, keeps the row, logs, and notifies `employee:manage` holders | BR13 | AC17, AC41, AC42 | implemented |
| AB12 | Category switch after use | An administrator changes the category of a used contract type to escape the cap | 409 | BR16 | AC22 | implemented |

## SOP decisions

| Rule | Decision | Reason |
|---|---|---|
| D11 | Rows are never deleted; a wrong row is cancelled. A contract type is deleted only when unused. | History must stay (BR10, BR16) |
| D12 | Overlap is refused by a database exclusion, not by a check then insert | Two parallel requests must not both win (BR3, BR17) |
| D13 | Each invariant has a database constraint too: exclusion, CHECK of the category and end date | BR3, BR17 |
| J01 | The expiry job and the Jabatan job each run once a day and are idempotent | Re-runs send no second notification and make no second change (BR12, BR22) |
| J09 | Both jobs are `PeriodicJob`s with a fixed ID; business time `Asia/Jakarta` | J09 |
| S14 | The Jabatan change keeps the lock, the protected-role rule, the delegation rule, and the self-change rule of the User menu | BR13 |
| S17 | Assignment and contract rows are current records with versions, not an audit history. Updates are limited to the end date and the cancel columns. The change trail is the activity log line and the stored actor on cancel | Same precedent as `settings_parameter_versions` (BR11 of Settings) |

## Coverage

| # | Category | Status | Source |
|---|---|---|---|
| C1 | Problem and outcome | Clear | Problem and impact; issue #13 |
| C2 | Actors, permissions, scope | Clear | Q9; ADR 0035; BR13, BR23 |
| C3 | Scope and non-goals | Clear | Q5, Q10, Q14; overlap table |
| C4 | Rules and examples | Clear | BR1–BR26 with AC1–AC44 |
| C5 | Data, lifecycle, delete strategy | Clear | Q5, Q15; BR8–BR10, BR16 |
| C6 | States and transitions | Clear | Rows are live or cancelled (BR10); the employee state gates new rows (BR14) |
| C7 | UX flow and list mode | Clear | Q13 (user): worklist paged, histories in full; Q14: tabs and one worklist; Data Master screen for contract types |
| C8 | Edge, failure, abuse | Clear | AB1–AB12 |
| C9 | Integrations and background work | Clear | Two River jobs (BR12, BR22) and `platform/notify`; failure: retry, idempotent |
| C10 | Non-functional, privacy, compliance | Clear | BR23; PP 35/2021; about 350 employees today (deployment data in `/tmp/hr-core/input-analisis.md`) |
| C11 | Impact on modules and contract | Clear | Codebase findings → Affected |
| C12 | Terminology | Clear | New terms (Penempatan, Kontrak, Jenis kontrak, Atasan, Mode kerja) go to `docs/product-context.md` in a plan task |
| C13 | Completion signal | Clear | AC1–AC44 |

## Clarifications

### Session 2026-12-22

- Q5 → A: one assignment table with a type, a priority per type from Settings, the manager inside the row, no overlap for the same priority, highest priority effective, no cycles, a change adds a row (user: default).
- Q6 → A: contracts are versioned rows per employee, no overlap, a daily expiry job, an expired contract changes nothing, and the fixed-term cap (orchestrator on user delegation). Re-decided by the user in design batch 1: contract types are HR-managed master data with a category and a default duration (see below).
- Q14 → A: no screens for the structure; assignment and contract are tabs in the employee detail plus one worklist "Kontrak Segera Habis". Divisions and positions stay in "Struktur Organisasi" (orchestrator on user delegation). Added by design batch 1: one Data Master screen "Jenis Kontrak".
- Q15 → A: rows never edited; a change is a new row; the first row can start in the past; later rows at most N days back; a wrong row is cancelled (orchestrator on user delegation).
- Q16 → A: two minimal lookups for divisions and positions without a key (orchestrator on user delegation).
- Q13 → A: the worklist is paged with URL filters; histories inside the employee detail show in full (user, 2026-12-22).
- Design batch 1, flag kontrak → A (user, 2026-12-22): contract types are flexible master data that HR creates: name, category (Tetap/PKWTT, Berbatas waktu/PKWT, Lainnya such as freelance and internship), and an optional default duration in months that fills the end date. The cap of Q6 applies only to Berbatas waktu. The reference list `contract_type` is not created; an organization-owned table holds the types (storage decided by the orchestrator in design).
- Design batch 1, tautan akun → A (user): the primary assignment drives the account Jabatan (BR12). This reopens Q12 of `employee`.
- Design batch 2, lokasi penempatan → A (user): location and employee type are required in the create form, with company, division, position, and join date (= assignment start).
- Design batch 2, mode kerja → A (user): a work arrangement attribute on the assignment, HR-managed master data, seeded "Full WFO" and "Hybrid", required, data only in this job (BR15).
- Q-B (shared code) → A: the Jabatan rules and the account create/revoke code move into one shared package that `user`, `employee`, and `organization` call (user delegated to the orchestrator).
- ASSUMPTION A1: the manager must be an employee of the same company → a group manager across companies waits for the transfer rules. [Guessing]
- ASSUMPTION A2: the days of BR19 are summed over live contracts of the category Berbatas waktu; gaps do not reset the total (the stricter reading of PP 35/2021 Pasal 8) → HR and Legal confirm; the limit value is in Settings. [Guessing]
- ASSUMPTION A3: seed priorities are primary 1, temporary 2, business travel 3 (the order of issue #13) → HR edits them in Settings. [Guessing]
- ASSUMPTION A4: the status code for a new row on a final employee is 409; design may change it with the same rule. [Guessing]
- ASSUMPTION A5: the seeds of contract types are "Tetap" (category Tetap) and "Kontrak" (category Berbatas waktu, no default duration); the deployment adds its own (for example freelance, internship) → the start bundle shows it. [Guessing]
- ASSUMPTION A6: "as of" reads use the date that the caller sends; the default is today in the time zone of the effective location, else the process time zone (as Settings BR9) → design names it. [Guessing]
- ASSUMPTION A7: a pair (division, position) with no Jabatan makes the write answer 422; HR does not create Jabatan (accepted by user, 2026-12-22).
- ASSUMPTION A8: a primary change that starts later is applied to the account by a daily job on its start date (accepted by user, 2026-12-22). The job does not repeat the delegation check; it refuses a protected Jabatan.
- ASSUMPTION A9: the end date rules per category are those of BR17 (accepted by user, 2026-12-22).
- ASSUMPTION A10: "Remote/WFA" is not seeded; HR may add it (user, 2026-12-22).
- ASSUMPTION A11: the first assignment of the create form is written by shared code that the organization module also uses, because modules never import each other → design names the package. [Guessing]

## Ready

Ready: 2026-12-22, user (second Ready after design batch 1 and 2). 26 rules, 44 examples (AC41–AC44 added by DESIGN review r1; BR13 and BR23 clarified, BR24 widened by the o2-F1 disposition), 11 ASSUMPTION. The first Ready of 2026-12-22 is replaced.

SA hand-off: the module has screens; `ui.md` is written in the same design commit. Open items for `ARC` are in `flow.md` and `data.md`.

## Delta: contract type import

Status: `implemented` ([`2026-12-23-master-data-import`](../../plans/2026-12-23-master-data-import.md); built and integrated at O7, QA deferred). Tier Full. The shared rules (file, queue, loader, template, limits, activity lines, the shared platform) are `settings` [BR41–BR59](../settings/README.md). This delta adds only what is special to contract types. The questions MQ1–MQ5 are answered in the `settings` README.

Problem and impact: HR sets up contract types by hand, one panel per type. A deployment that comes from a legacy system has a long list of types. Outcome: the administrator imports the list of types from one CSV file with the pipeline of `settings`. Non-goals: import of contracts (employee contracts are rows of an employee; employee import and the contract form own them), delete or deactivate by import.

Codebase findings: contract types are global and not company-scoped (BR16). `name` is unique, case-insensitive (`contract_types_name_lower_key`, `00007_organization.sql:31`). The category is frozen by a composite FK once a contract uses the type (`:23`, BR16, AC22). The type has no code, so the name is the key. Reads use the lookup `GET /lookups/contract-types` (`api.md:18`).

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| BR27 | The import of contract types matches a row by `name`, case-insensitive and trimmed (the key of BR16). Modes of `settings` BR45 apply: `skip` (default) and `update`. A new row creates an active type. | settings BR45; BR16 | service | planned |
| BR28 | The columns are `name` (required), `category` (required), and `default_months` (optional). The cell `category` accepts the three values that the screen shows ("Tetap/PKWTT", "Berbatas waktu/PKWT", "Lainnya"), written as `Tetap`, `Berbatas waktu`, `Lainnya`, or the codes `PERMANENT`, `FIXED_TERM`, `OTHER`, without regard to case. Another text is a row error. `default_months` is an integer from 1 to 1200 (the CHECK of the table). | BR16; Contract type panel | service | planned |
| BR29 | In mode `update`, the import changes `category` and `default_months` of an existing type. A change of `category` of a type that a contract uses is a row error with the text of the manual 409, never a partial change (BR16, AC22). An empty `default_months` keeps the stored value, so the import cannot clear it (settings BR46). | BR16; AB12 | service + DB FK | planned |
| BR30 | The import needs `master-data:manage`, writes one activity line at enqueue and one at finish (settings BR55), and never changes `active` or deletes a type (settings BR47). Contract types stay global: no company scope applies. A contract type has no reference column. | settings BR53 | `RequirePerm` | planned |

Acceptance criteria:

| ID | Rule | Given / when / then | Screen | Covered by |
|---|---|---|---|---|
| AC45 | BR27 | Given type "Kontrak" exists, when a file has "kontrak" and "Magang", mode `skip`, then "Magang" is created, "kontrak" is skipped, and no second "Kontrak" exists. | `/master-data/import/contract-types` | service test |
| AC46 | BR28 | Given the cell category `Berbatas waktu`, then the row gets `FIXED_TERM`. Given `Honorer`, then the row has an error. Given `default_months` 0 or 1201, then the row has an error. | `/master-data/import/contract-types` | service test |
| AC47 | BR29 | Given type "Kontrak" (FIXED_TERM) that a contract uses, when mode `update` sends category `Tetap`, then the preview rejects that row with the text of the manual 409 (a contract that appears after the preview makes it `failed` in the job), and `default_months` of the same row does not change. Given an unused type, then the category changes. | `/master-data/import/contract-types` | service test |
| AC48 | BR30 | Given an account without `master-data:manage`, then each route answers 403 (401 without a session). Given an import, then no row of `employee_contracts` changes. | – | route test |

QA scope: black box AC45–AC48 and the shared cases of `settings` AC62–AC88 for this list; white box BR27–BR30.

Abuse cases: AB13 | Category switch by import | An administrator changes the category of a used type to escape the cap of BR19 | Row refused (BR29) | AC47 | planned. The shared abuse cases are `settings` AB13–AB20.

## Open questions

None for this module. The shared questions MQ1–MQ5 are answered (see the [`settings` README](../settings/README.md) → Clarifications).

## Open items (known gaps, status `not implemented`)

These gaps exist in the built code. No task covers them yet.

| Gap | Rule | Status |
|---|---|---|
| The 90-day hard delete of `contract_expiry_notices` and `organization_requests` has no task (`data.md` → Delete strategy) | D11 | not implemented |
| Hiding a division (soft delete in `rbac`) does not count its assignments. A hidden division can still hold live rows | BR7, BR11 | not implemented |
| The log line of a rejected Jabatan change (BR13) repeats on each daily run while no holder of `employee:manage` exists to receive the notification | BR13 | not implemented |
| An account of a system position receives the Jabatan rejection notification (BR13), as it passes every permission check. HR cannot act on it | BR13 | not implemented |
