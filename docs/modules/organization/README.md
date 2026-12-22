# Organization

Status: ready for design (discovery passed 2026-12-22; no plan yet)
Owner modules: backend `apps/api/internal/modules/organization/`, contract `packages/contract/openapi/paths/organization.yaml`, form schemas `packages/shared/src/organization/`, frontend `apps/web/src/features/organization/`
Base path: `/api/app/organization`
Plans: none yet
Design scope: `product` with [`employee`](../employee/README.md) (`docs/prd/README.md` → Design session scope). The two modules share one job, `hr-core`.

## Purpose

Organization keeps where and under which terms an employee works over time: versioned assignments
(division, position, location, employee type, reporting line) and versioned contracts. A change adds
a dated row. It never rewrites history. Other modules read the structure of an employee as of a date.

## Problem and impact

- Problem: divisions and positions exist, but nothing links a person to them. HRIS has no work
  location per person, no contract, no reporting line, and no history of a placement. A
  restructuring today would rewrite the past, because no record of the past exists.
- Who has it: HR operations (record placement and contracts), managers (who reports to whom), and
  every module that needs a structure by date (attendance, leave, payroll, Settings scope).
- Outcome: HR records a primary, temporary, or business travel assignment with a period, sets the
  manager, and records contracts. A read "as of a date" returns the structure that applied on that
  date. An expiring contract triggers a warning and never removes the employee.
- Success signal: data for an old date keeps the old structure; overlapping assignments with the
  same priority are refused; a fixed-term contract over the legal total is refused; a contract
  warning reaches the HR holders (issue #13 acceptance criteria; Q6, Q15).
- Non-goals (neighbors only):
  - Company, location, employee type, and location type masters: they stay in `settings`
    (`docs/modules/settings/`). Organization references them and creates none.
  - Divisions and positions masters and their screen "Struktur Organisasi": they stay in `rbac`.
  - Geofences and location groups (PRD `attendance`); work schedules (PRD `schedule`).
  - Business travel orders (PRD `travel`). This job lets HR create a `business_travel` assignment; the
    travel module later uses the same service.
  - Salary and allowance data (payroll); organization chart screen (Q14).
  - Employee import (#18), account activation (#16), simplified RBAC (#14), company access scope rows.
  - Transfer between companies, rehire (Q10, Q4 of `employee`).
- Affected modules and data: new module `organization`; `employee` (every row belongs to an
  employee); `settings` (new reference list kinds `assignment_type`, `contract_type`; parameters;
  reader subject); `rbac` (divisions and positions are referenced; two new lookups); `me/notification`
  (contract warning via `platform/notify`); River worker (daily expiry job); `apps/web` (tabs in the
  employee detail, one worklist).

## Codebase findings

What `settings` already owns, and what this module must own (overlap decision, Q14):

| Concept | Owner today | Decision |
|---|---|---|
| Company (legal entity) | `settings` master data (`companies`) | Stays. Employee holds `company_id`. |
| Work location (office, production, store) with type and IANA time zone | `settings` master data (`locations`, `location_type` list) | Stays. Assignment references `locations.id`. Geofence is a later PRD row. |
| Employee type | `settings` reference list `employee_type` | Stays. Assignment carries the employee type (versioned). |
| Division tree, position (rank) | `rbac` (`divisions`, `positions`) | Stay. Assignment references them. Two minimal lookups added (Q16). |
| Jabatan (division + position + permissions) | `rbac` roles | Independent of assignment (Q12 of employee). |
| Contract, contract type, assignment, assignment type, reporting line | none | `organization` owns them. |
| Parameter values at division, position, employee type, and location scopes | `settings` reader | Stays. The reader subject is filled from the effective assignment (BR16). |

Exists:
- `locations` belong to one company (`apps/api/migrations/00003_settings.sql:81-106`); a location type
  and time zone are required.
- `reference_list_items` have only code, name, sort order, and active flag (`00003_settings.sql:58-70`).
  A contract type needs a "fixed-term" flag (Q6). A plain list item cannot hold it. ARC decides in design
  (a column, a sibling table, or a parameter that lists the codes). Discovery records the need only.
- `divisions` has `parent_id` and a soft delete (`00001_hris_init.sql:16-26`). `positions` has `rank`
  (`00001_hris_init.sql:28-39`).
- The reader resolves employee, employee type, position, division, location, company, global in this
  order (`docs/modules/settings/README.md` BR5). It takes a subject with these ids
  (`docs/modules/settings/flow.md:121`).
- Lookups for companies, locations, and reference lists exist
  (`packages/contract/openapi/paths/settings.yaml:1187-1250`). Lookups for divisions and positions
  do not; `GET /rbac/divisions` and `GET /rbac/positions` need a `system:*` manage key (issue #14).
- `platform/notify`, `platform/jobs` (River), and the `settings` no-overlap pattern
  `EXCLUDE USING gist` with `daterange` (`00003_settings.sql:178-184`).

Reuse: `EXCLUDE USING gist` for no overlap; `settings` reference lists and lookups; the reader; River
for the daily job; `platform/notify`; the company scope helper.

Affected: `rbac` division and position deletes must refuse when an assignment uses them. Verify in design
that the soft delete of a division checks the new table (D11; not read in this session).

Not found:
- No assignment, contract, manager, or work history table or endpoint.
- No `/lookups` for divisions and positions.
- Development data: not read. No employee data exists.

Practice (accessed 2026-12-22):
- Practice: Fixed-term employment agreements (PKWT) by period last at most 5 years including extensions;
  PKWT is not allowed for permanent work. Source: PP 35/2021 Pasal 8, <https://peraturan.bpk.go.id/Details/161904/pp-no-35-tahun-2021>; Bisnis.com, <https://ekonomi.bisnis.com/read/20210222/12/1359469/pp-turunan-uu-cipta-kerja-masa-pkwt-tambah-panjang> [Certain for the 5-year rule; the unit of counting across gaps is [Menebak] (BR14)]
- Practice: A worker has work relationships, each with at least one assignment; changes are effective
  dated and a sequence number orders changes on the same date. Source: Oracle HCM, Assignments, <https://docs.oracle.com/en/cloud/saas/human-resources/fawhr/assignments.html> [Certain]
- Practice: A correction fixes a row with no new history; an update adds a row. Source: Oracle, Date
  Effective Correction, <https://docs.oracle.com/en/cloud/saas/human-resources/farws/Date_Effective_Correction.html> [Certain]
- Practice: Reject overlapping periods per key with `EXCLUDE USING GIST` and `daterange` `[from, to)`.
  Source: PostgreSQL Range Types, <https://www.postgresql.org/docs/14/rangetypes.html> [Certain]
- Practice: Avoid bitemporal tables; forbid retroactive change or store the input with each action.
  Source: Fowler, Bitemporal History, <https://martinfowler.com/articles/bitemporal-history.html> [Certain]
- Practice: Cycles in a hierarchy are prevented by a check on write (a recursive query on the chain).
  Source: PostgreSQL WITH RECURSIVE, <https://www.postgresql.org/docs/current/queries-with.html> [Likely]

Recommendation: append-only dated rows; one assignment table with a type and a priority; no-overlap by
database exclusion per employee and priority; contracts in a second table; cap check in the service.

## Actors and permissions

| Actor | Can | Permission key | Scope (S05) | Status |
|---|---|---|---|---|
| HR viewer | Read assignments, reporting lines, contracts, the expiring contract worklist | `employee:read` (view) | Employees of the companies in the actor's access list; others 404 | planned |
| HR operator | Create, close, and cancel assignments and contracts | `employee:manage` (manage) | Same | planned |
| Master data administrator | Manage the lists `assignment_type` and `contract_type` | `master-data:manage` (existing) | Companies in access list | implemented |
| Settings maker, checker | Set the priority of each assignment type, the expiry window, the backdate limit, the fixed-term cap | `settings:manage`, `settings:approve` (existing) | As Settings | implemented |
| Any active account | Read lookups of divisions, positions (id, name, active), and the two lists | none | Divisions and positions: all; lists: per Settings Q29 | planned |
| Worker (River) | Send contract expiry notifications | n/a | n/a | planned |

No new permission key. Placement and contract follow `employee:read` and `employee:manage` (issue #13
business rule; Q9 of `employee`). A system position passes every permission check. Do not use it to show
a 403 or a hidden control.

## Scope

In scope:
- Assignment: types from a list, priority from Settings, period, division, position, location, employee type, manager (BR1–BR12).
- Reading the structure of an employee as of a date (BR11).
- Contract: type, number, period, no overlap, fixed-term cap (BR13–BR16).
- Contract expiry warning job and notification (BR17).
- Company scope and permission on every row (BR18).
- Two lookups: divisions and positions (BR19).
- Parameters and lists in the catalog (BR20).
- Reader subject from the effective assignment (BR21).

Out of scope: see Problem and impact → Non-goals.

## Business rules

Terms: a "row" is one assignment or one contract row. An assignment period is `[from, to)`: the end
date is the first day that the row no longer applies. A contract end date is its last day (inclusive);
design may store it as the next day. An empty end date means "no end". Dates are local business dates.

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| BR1 | An assignment row holds: employee, assignment type, division, position, location, employee type, manager (an employee, optional), start date, end date (optional), and a status of "live" or "cancelled". The company of the row is the company of its employee. | Issue #13; Q5 | DB + service | planned |
| BR2 | The assignment type is an item of the reference list `assignment_type`. Its priority is a parameter in Settings, one value per type. A type with no priority value cannot be used (422). A higher number means a higher priority. | Issue #13; Q5 | service | planned |
| BR3 | Two live assignments of one employee with the same priority never overlap in time. The server refuses the second with 409. | Issue #13 acceptance; Q5 | DB exclusion | planned |
| BR4 | Two live assignments with different priority may overlap. On a date, the assignment with the highest priority is the effective assignment of the employee. | Issue #13 (priority rule); Q5 | service (read) | planned |
| BR5 | The location of an assignment belongs to the company of the employee. Otherwise 422. | Q10 of `employee`; ADR 0035 | service | planned |
| BR6 | The manager is another employee of the same company. An employee cannot be its own manager, and the chain of managers has no cycle on any date of the new row. A cycle answers 422. | Q5; ASSUMPTION A1 | service | planned |
| BR7 | A division, position, location, employee type, and assignment type chosen for a new row must be active (division: not soft-deleted). An inactive item answers 422. A past row keeps its item. | Q5; D11 | service | planned |
| BR8 | A live row is never edited. A change adds a new row that starts on date D. The system closes the previous live row of the same type by setting its end date to D. That close is the only change to an existing row. | Q15; Fowler | service | planned |
| BR9 | The first assignment or contract of an employee may start on any past date. Later rows may start at most N days before today. N is a Settings parameter (seed 90). A change before that limit answers 422. A change that starts before the start date of the row that it closes answers 422. | Q15 | service | planned |
| BR10 | A wrong row is cancelled with a reason. The row gets `cancelled_at`, the reason, and the actor. A cancelled row never applies and never blocks an overlap. HR then adds the correct row. | Q15; Oracle correction | service | planned |
| BR11 | A read "as of date D" returns the rows that apply on D with their stored ids (division, position, location, employee type, manager). A later restructuring, rename, or move of a division does not change the answer. | Issue #13 BR and AC; Q15 | service | planned |
| BR12 | A new row for a final employee (INACTIVE or CANCELLED) answers 409 or 422 (status code fixed in design). Reads stay allowed. | Q4 of `employee`; BR8 of `employee` | service | planned |
| BR13 | A contract row holds: employee, contract type (list `contract_type`), contract number, start date, end date (the last day of the contract, so the end day counts; empty for a contract with no end), and a status "live" or "cancelled". One employee has no two live contracts that overlap. The server refuses the second with 409. | Issue #13; Q6 | DB exclusion | planned |
| BR14 | The contract types carry a fixed-term flag. For a fixed-term contract, the server sums the calendar days (start and end day included) of all live fixed-term contracts of the employee, including the new row. The limit is the number of days from the earliest fixed-term start date to the same date plus L years, L from a Settings parameter (seed 5). A sum over the limit answers 422. A contract with no end date is not fixed-term. | PP 35/2021 Pasal 8; Q6 (orchestrator on user delegation) | service | planned |
| BR15 | A contract row follows the rules BR8 to BR10 and BR12: no edit, a new row for a change, close the previous row, cancel with a reason. | Q15 | service | planned |
| BR16 | A contract that ends does not change the employee state and does not delete the employee. | Issue #13 | service | planned |
| BR17 | A daily job finds live contracts that end within W days (W is a Settings parameter, seed 30). It sends one in-app notification per contract and window to each holder of `employee:manage` whose company access list holds the company of the employee. Re-runs of the job send no second notification for the same contract. | Issue #13; Q6 | River job + notify | planned |
| BR18 | A read or write of an assignment or a contract outside the company access list of the actor answers 404 (list leaves it out). Read needs `employee:read`; write needs `employee:manage`. Every mutation writes one activity log line in the same transaction, with employee number, row id, action, and field names. | ADR 0035; Q9; S02 | service | planned |
| BR19 | Two lookups, divisions and positions, return id, name, and active flag for every active account, with no permission key and no other field (no `rank`, no `parent_id`). | Q16; issue #13, #14 | service | planned |
| BR20 | The priority per assignment type, the notification window W, the backdate limit N, and the fixed-term limit L are Settings parameters. The lists `assignment_type` and `contract_type` are data, with seeds for primary, temporary, business travel, and for the contract types of the deployment. The code holds no value. | User decision "no hardcode"; issue #13 | catalog seed | planned |
| BR21 | The Settings reader subject for an employee is filled from the effective assignment (BR4) on the business date: division, position, location (and so company), and employee type. | Q11 of `employee`; Settings BR5 | service | planned |
| BR22 | A company administrator without the all-companies key sees and changes rows of its companies only. Divisions and positions are not company bound. | ADR 0035; Q9 | service | planned |

## Acceptance criteria

| ID | Rule | Given / when / then | Screen | Covered by |
|---|---|---|---|---|
| AC1 | BR1, BR11 | Given employee E has a primary assignment in division D1 from 2026-01-01, when HR records a change to division D2 from 2026-07-01, then the first row ends on 2026-07-01 (exclusive end), a read as of 2026-03-01 returns D1 and a read as of 2026-07-01 returns D2. | `/employees/$id` (tab Penempatan) | service test |
| AC2 | BR3 | Given E has no assignment, when two parallel requests create a primary assignment from 2026-01-01, then one reply is 201 and the other is 409. | `/employees/$id` | service test (parallel) |
| AC3 | BR2, BR3 | Given priorities primary 1, temporary 2, and travel 2, and E has a temporary assignment [2026-03-01, 2026-04-01), when HR adds a travel assignment [2026-03-15, 2026-03-20), then the reply is 409. | `/employees/$id` | service test |
| AC4 | BR4 | Given a primary assignment (priority 1) with location L1 and a temporary assignment (priority 2) [2026-03-01, 2026-04-01) with location L2, when the structure of E is read as of 2026-03-10, then the effective assignment is the temporary one (L2). As of 2026-04-01 it is the primary (L1). | `/employees/$id` | service test |
| AC5 | BR2 | Given assignment type "Temporary" has no priority value in Settings, when HR creates a temporary assignment, then the reply is 422. | `/employees/$id` | service test |
| AC6 | BR5 | Given employee E of company A and location L of company B, when HR creates an assignment with L, then the reply is 422. | `/employees/$id` | service test |
| AC7 | BR6 | Given E1 reports to E2, when HR sets E2's manager to E1 for an overlapping period, then the reply is 422 (cycle). When HR sets E1 as its own manager, the reply is 422. | `/employees/$id` | service test |
| AC8 | BR6 | Given employee M of company B, when HR sets M as manager of E of company A, then the reply is 422 (ASSUMPTION A1). | `/employees/$id` | service test |
| AC9 | BR7 | Given division D is soft-deleted, when HR creates an assignment with D, then the reply is 422. A row created before keeps D when read. | `/employees/$id` | service test |
| AC10 | BR8 | Given a live row, when a client sends an edit of its division in place, then the API has no such endpoint (405 or 404); the row stays unchanged. | - | contract test |
| AC11 | BR9 | Given the backdate limit N = 90 and today 2026-12-22, when HR adds a change row that starts 2026-09-23, then it is accepted (90 days back). A row that starts 2026-09-22 answers 422. | `/employees/$id` | service test (fixed clock) |
| AC12 | BR9 | Given an employee with no assignment, when HR creates the first assignment that starts 2020-01-01, then the reply is 201. | `/employees/$id` | service test |
| AC13 | BR10 | Given a wrong live row R, when HR cancels R with a reason and adds the correct row for the same period, then R never applies and no overlap error appears. A cancel without a reason answers 422. | `/employees/$id` | service test |
| AC14 | BR11 | Given a row used on 2026-03-01 with division D (named "Sales"), when D is renamed to "Commerce" and moved under another parent, then a read as of 2026-03-01 returns the id of D, and the division of that date is D. | `/employees/$id` | service test |
| AC15 | BR12 | Given E is INACTIVE, when HR adds an assignment or a contract, then the reply is 409 or 422 and no row is written. | `/employees/$id` | service test |
| AC16 | BR13 | Given contract C1 [2026-01-01, 2026-12-31 inclusive], when HR adds contract C2 that starts 2026-12-01, then the reply is 409. A C2 that starts 2027-01-01 is accepted. | `/employees/$id` (tab Kontrak) | service test |
| AC17 | BR14 | Given limit L = 5 years and fixed-term contract A from 2024-01-01 to 2027-12-31 (1461 days), when HR adds fixed-term contract B from 2028-01-01 to 2028-12-31 (366 days), then the total is 1827 days, equal to the limit (2024-01-01 to 2029-01-01 = 1827 days), and B is accepted. | `/employees/$id` | service test |
| AC18 | BR14 | Given the same A, when HR adds fixed-term contract B from 2028-01-01 to 2029-01-01 (367 days), then the total is 1828 days, over the limit of 1827, and the reply is 422. | `/employees/$id` | service test |
| AC19 | BR14 | Given the same A, when HR adds contract B of a type that is not fixed-term, or with no end date, then B is accepted. | `/employees/$id` | service test |
| AC20 | BR16 | Given a contract that ended yesterday, when the daily job runs, then the employee is still in the same state and still exists. | - | job test |
| AC21 | BR17 | Given W = 30 and a contract that ends in 30 days, when the job runs twice on the same day, then each eligible HR account has exactly one notification for that contract. A contract that ends in 31 days has none. | - | job test |
| AC22 | BR17, BR22 | Given HR account H1 with company A only and H2 with company B only, and a contract of an employee of company A that ends in 10 days, when the job runs, then only H1 gets a notification. | - | job test |
| AC23 | BR18 | Given actor G with company X only, when G reads, adds, or cancels an assignment or contract of an employee of company Y, then each reply is 404. | `/employees/$id` | service test |
| AC24 | BR18 | Given an actor with `employee:read` only, when the actor adds an assignment, then the reply is 403. | `/employees/$id` | service test |
| AC25 | BR19 | Given an active account with no permission key, when it calls the division lookup, then the reply lists divisions with id, name, and active only. An account that is not logged in gets 401. | - | service test |
| AC26 | BR21 | Given E has an effective assignment in position P and employee type T on 2026-05-01, when a feature reads a parameter for E with business date 2026-05-01, then the reader receives the subject with P and T. | - | reader test |
| AC27 | BR9 | Given the latest live primary row of E starts on 2026-06-01, when HR adds a change row that starts on 2026-03-01, then the reply is 422 and no row changes. | `/employees/$id` | service test |
| AC28 | BR15 | Given a live contract C1 from 2026-01-01, when HR replaces it from 2026-07-01 with contract C2, then C1 ends so that its last day is 2026-06-30, and a read as of 2026-03-01 returns C1. When HR cancels C2 without a reason the reply is 422. | `/employees/$id` (tab Kontrak) | service test |
| AC29 | BR20 | Given the code reads the key `organization.contract.expiry_window_days` and the catalog seed lacks it, when the archtest runs, then it fails and names the key. | - | archtest |

QA scope: black box AC1–AC29 (two companies, two HR accounts, a clock that can move); white box BR1–BR22. `feature-plan` copies this line into `Execution Context`.

## Abuse cases

| ID | Case | Attack | Expected result | Rule | Test | Status |
|---|---|---|---|---|---|---|
| AB1 | Cross-company write | HR of company X sends the employee id or a location id of company Y | 404 (employee), 422 (location of another company) | BR5, BR18 | AC6, AC23 | planned |
| AB2 | Overlap race | Two parallel requests add overlapping rows with the same priority | One success, one 409; no two rows overlap | BR3 | AC3 | planned |
| AB3 | History rewrite | A client edits or deletes a live row in place | No endpoint; only add, close by the service, and cancel with a reason | BR8, BR10 | AC10 | planned |
| AB4 | Backdate abuse | HR starts a change far in the past to change paid history | 422 beyond N days; the reason and actor are logged | BR9 | AC11 | planned |
| AB5 | Contract cap bypass | HR splits a long fixed-term contract into short rows | The sum of all live fixed-term days is checked | BR14 | AC17, AC18 | planned |
| AB6 | Manager cycle | HR builds a loop of managers | 422 | BR6 | AC7 | planned |
| AB7 | Lookup leak | A lookup returns `rank`, `parent_id`, or other fields | The reply holds id, name, and active only | BR19 | AC25 | planned |
| AB8 | Notification flood | The job reruns and sends repeated notifications | One notification per contract and window | BR17 | AC21 | planned |
| AB9 | Cancelled row blocks | A cancelled row still blocks an overlap | A cancelled row never blocks | BR10 | AC13 | planned |

## SOP decisions

| Rule | Decision | Reason |
|---|---|---|
| D11 | Rows are never deleted; a wrong row is cancelled | History must stay (BR10) |
| D12 | Overlap is refused by a database exclusion, not by a check then insert | Two parallel requests must not both win (BR3, BR13) |
| J01 | The expiry job runs once a day and is idempotent | Reruns send no second notification (BR17) |

## Coverage

| # | Category | Status | Source |
|---|---|---|---|
| C1 | Problem and outcome | Clear | Problem and impact; issue #13 |
| C2 | Actors, permissions, scope | Clear | Q9; ADR 0035; BR18, BR22 |
| C3 | Scope and non-goals | Clear | Q5, Q10, Q14; overlap table |
| C4 | Rules and examples | Clear | BR1–BR22 with AC1–AC29 |
| C5 | Data, lifecycle, delete strategy | Clear | Q5, Q15; BR8–BR10; tables come in `feature-design` |
| C6 | States and transitions | Clear | Rows are live or cancelled (BR10); the employee state gates new rows (BR12) |
| C7 | UX flow and list mode | Clear | Q13 (user): worklist paged, histories in full; Q14 sets the screens: tabs in the employee detail and one worklist |
| C8 | Edge, failure, abuse | Clear | AB1–AB9 |
| C9 | Integrations and background work | Clear | River daily job and `platform/notify` (BR17); failure: the job retries and stays idempotent |
| C10 | Non-functional, privacy, compliance | Clear | BR18; audit; PP 35/2021; volume is about 350 employees today (`/tmp/hr-core/input-analisis.md`, deployment data) |
| C11 | Impact on modules and contract | Clear | Codebase findings → Affected; Q11, Q16 |
| C12 | Terminology | Clear | New terms (Penempatan, Kontrak, Atasan, Jenis kontrak) go to `docs/product-context.md` in design |
| C13 | Completion signal | Clear | AC1–AC29 |

## Clarifications

### Session 2026-12-22

- Q5 → A: one assignment table with a type (`primary`, `temporary`, `business_travel` from a list), a priority per type from Settings, the manager inside the row, no overlap for the same priority, overlap of different priority allowed, highest priority effective, no cycles, a change adds a row. HR creates business travel rows now; the travel module reuses the service later (user: default).
- Q6 → A: contracts are versioned rows per employee with a contract type, a number, and a period. No overlap. The expiry window W is a Settings parameter and a daily job notifies HR. An expired contract changes nothing. The server refuses a fixed-term contract that makes the total fixed-term period exceed the limit; the limit is a Settings value (seed 5 years, PP 35/2021 Pasal 8); the contract types carry a fixed-term flag (orchestrator on user delegation, 2026-12-22).
- Q14 → A: no screens of its own for the structure. Assignment and contract are tabs in the employee detail, plus one worklist "Kontrak Segera Habis". Divisions and positions stay in "Struktur Organisasi". The two lists are managed in Settings master data. No organization chart screen (orchestrator on user delegation, 2026-12-22).
- Q15 → A: rows never edited; a change is a new row; the system closes the previous row. The first row can start in the past; later rows at most N days back (seed 90 [Menebak]) with a reason; a wrong row is cancelled with a reason (orchestrator on user delegation, 2026-12-22).
- Q16 → A: add two minimal lookups for divisions and positions without a key, owned by `organization`. Removing `rbacReadKeys` stays in job #14 (orchestrator on user delegation, 2026-12-22).
- Q10, Q11, Q12 (shared with `employee`) → see [`employee`](../employee/README.md) → Clarifications.
- Q13 → A: the "Kontrak Segera Habis" worklist is paged with URL filters; the assignment and contract histories inside the employee detail show in full (user, 2026-12-22).
- ASSUMPTION A1: the manager must be an employee of the same company → a group manager across companies is not possible until the transfer and cross-company rules exist; the start bundle shows it. [Guessing]
- ASSUMPTION A2: the days of BR14 are summed over live fixed-term contracts; gaps do not reset the total (the stricter reading of PP 35/2021 Pasal 8) → HR and Legal confirm; the limit value is in Settings. [Guessing]
- ASSUMPTION A3: seed priorities are primary 1, temporary 2, business travel 3 (the order of issue #13); a higher number wins → HR edits them in Settings. [Guessing]
- ASSUMPTION A4: the status code for a new row on a final employee (AC15) is fixed in design. [Guessing]
- ASSUMPTION A5: the contract types of the deployment and their fixed-term flags are seed data that the deployment supplies; the product seeds only generic types (permanent, fixed-term) → the start bundle shows it. [Guessing]
- ASSUMPTION A6: "as of" reads use the date that the caller sends; the default is today in the time zone of the effective location, else the process time zone (as Settings BR9) → design names it. [Guessing]

## Ready

Ready: 2026-12-22, user — the Definition of Ready holds (`feature-discovery` step 7). 22 rules, 29 examples, 6 ASSUMPTION.

SA hand-off: this module has screens (tabs and one worklist), so `Next: SA` until `ui.md` exists (`feature-design` step 6 part A). Open items for `ARC` in design:
- Where the fixed-term flag of a contract type lives (a plain list item has no attribute column).
- The algorithm for the manager cycle check over a period (BR6).
- The lookups of divisions and positions, and the check that a division delete refuses when an assignment uses it.
- The notification job and its idempotency key (BR17).
- The seed values A3 and A5, and the status code of AC15 (A4).

## Open questions

None.
