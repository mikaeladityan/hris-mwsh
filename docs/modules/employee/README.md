# Employee

Status: ready for design (discovery passed 2026-12-22; no plan yet)
Owner modules: backend `apps/api/internal/modules/employee/`, contract `packages/contract/openapi/paths/employee.yaml`, form schemas `packages/shared/src/employee/`, frontend `apps/web/src/features/employee/`
Base path: `/api/app/employee`
Plans: none yet
Design scope: `product` with [`organization`](../organization/README.md) (`docs/prd/README.md` → Design session scope). The two modules share one job, `hr-core`.

## Purpose

The Employee record holds who works for a company of the deployment: an immutable internal id, a
business employee number, the employment state, and the minimum personal data. It is separate from
the Account (login). An employee exists without an account and stays after the account is
deactivated. Placement, contracts, and reporting lines belong to the module `organization`.

## Problem and impact

- Problem: HRIS has no person record apart from the login. `users.account_id` is required
  (`apps/api/migrations/00001_hris_init.sql:75-88`) and an account needs a Jabatan
  (`accounts.role_id`, same file, line 53-64). HR cannot register a new hire before an account
  exists. HR cannot keep a person after the account ends. No employee number or state exists.
- Who has it: HR operations of each company in the deployment. The administrators who activate
  accounts. Every later module that needs "the employee" (attendance, leave, payroll, lifecycle).
- Outcome: HR creates an employee in DRAFT, completes the data, moves the employee through the
  states, and links an account when one exists. The server refuses an account activation while the
  required data is missing. The employee number can be corrected without breaking any relation.
- Success signal: an employee exists with no account; the account is deactivated and the employee
  stays; a wrong employee number is corrected and old links still resolve; an invalid state change
  answers 422; an account of an incomplete employee cannot become ACTIVE (issue #12 acceptance
  criteria).
- Non-goals (neighbors only):
  - Employee import from Excel (#18). It will call the employee service; no import code here.
  - Account activation by one-time code (#16) and MFA. This job only adds the data-minimum check.
  - Simplified RBAC (#14): scope by direct report, data classes, delegation, removal of `rbacReadKeys`.
  - Company access scope in `user`, `rbac`, `activity-log` (PRD row). See Q1 and ASSUMPTION A1.
  - Payroll salary data (PRD `payroll`), bank, tax, health, and the national ID number (NIK). They wait
    for the PRD row `data-protection` (#63) (Q2).
  - Onboarding and offboarding tasks (#49, #51). They will drive the states PRE_ONBOARDING and
    OFFBOARDING through the service of this module.
  - Rehire (a returning employee) and transfer between companies (Q4, Q10).
  - Account changes from an employee state. A state change never changes an account (Q12).
- Affected modules and data: new module `employee`; `user` or `auth` (the activation check of BR9,
  the status change of an account); `settings` (employee scope, impact preview counts, parameter
  keys, reference lists); `rbac` (new permission keys); `me/notification` (none in this module);
  `activity-log` (new mutation lines); `apps/web` (new routes and sidebar entry).

## Codebase findings

Exists:
- `accounts` (email, password, status PENDING/ACTIVE/SUSPENDED, `role_id`) and `users` (profile,
  `account_id` NOT NULL) (`apps/api/migrations/00001_hris_init.sql:53-88`). An account create writes
  both rows in one flow (`apps/api/internal/modules/user/queries.sql:132-144`).
- `settings` already owns: `companies`, `account_companies` (access list), `locations` with a location
  type and an IANA time zone, the generic `reference_list_items` (`employee_type` and `location_type`
  kinds), the parameter catalog, versions at seven scope levels, the reader, and lookups
  (`apps/api/migrations/00003_settings.sql:21-106`; `docs/modules/settings/README.md` → Scope).
- `settings_parameter_versions` has no `employee_id`. The scope CHECK refuses `scope_level = 'employee'`
  until this module exists (`00003_settings.sql:127-129`; `docs/modules/settings/data.md:87-88`).
- The impact preview of Settings says that counts for company, location, and employee type need the
  Employee record module (`docs/modules/settings/README.md` BR33, AC40).
- ADR 0035: a company is a level of the organization structure; an out-of-scope row answers 404;
  one helper in `apps/api/internal/platform/rbac/` returns the company scope of the request.
- Permission levels view / manage / full and `depends_on` (`packages/contract/permissions.yaml`).
- `platform/notify` for in-app notifications; `activity.Writer` for audit; `db.InTx` for writes.

Reuse:
- The company scope helper, `reference_list_items` (new kinds such as `status_change_reason`), the
  Settings reader and parameter catalog, `activity.Writer`, `httpx` errors, `dbtest`.

Affected:
- `user` module status change (account PENDING → ACTIVE) for BR9. Modules never import each other
  (`AGENTS.md` → Backend rules, A02–A04); ARC picks the mechanism in design (a `platform/` hook).
- `settings`: new column and CHECK change on `settings_parameter_versions`, `settings_changes`,
  reader subject, preview counts.
- `rbac` catalog: three new keys.

Not found:
- No employee, state, number, or employee history table. No `employee` permission key.
- Development data: not read. No employee data exists to count or sample (L322, L552 do not apply yet).
- `users` has no employee number, birth date, or gender. Only name, photo, phone, whatsapp.

Practice (accessed 2026-12-22):
- Practice: A person has an internal id and a separate business "person number" that does not depend
  on the worker type; a work relationship and its assignments hang under the person. Source: Oracle
  HCM, Worker Numbers and Assignments, <https://docs.oracle.com/en/cloud/saas/human-resources/faigh/considerations-for-using-worker-numbers.html>; <https://docs.oracle.com/en/cloud/saas/human-resources/fawhr/assignments.html> [Certain]
- Practice: Specific personal data (health, biometric, genetic, children, personal finance) gets a
  higher protection class in Indonesian law; the controller needs a legal basis for each processing.
  Source: UU 27/2022 Pasal 4 and Pasal 20, <https://jdih.komdigi.go.id/produk_hukum/view/id/832/t/undangundang%2Bnomor%2B27%2Btahun%2B2022> [Likely] (Pasal 20 read from memory, not verified in this session)
- Practice: Keep an effective date and an entry date; never edit paid history; store the input with
  each action. Source: Fowler, Bitemporal History, <https://martinfowler.com/articles/bitemporal-history.html>; Workday as-of reporting (see Settings README) [Certain]
- Practice: The state machine of a record is a table of allowed transitions enforced on the server;
  a state change is an atomic conditional update. Source: OWASP ASVS 5.0 (business logic flow), CWE-841, <https://cwe.mitre.org/data/definitions/841.html> [Likely]

Recommendation: a standalone `employees` table with an optional unique account link (Q3); no sensitive
fields until `data-protection`; state transitions from a table; employee number generated from a Settings
format and corrected with a history row.

## Actors and permissions

| Actor | Can | Permission key | Scope (S05) | Status |
|---|---|---|---|---|
| HR viewer | List and read employees, number history, status history | `employee:read` (view) | Employees of the companies in the actor's access list; others answer 404 | planned |
| HR operator | Create, edit personal data, link or unlink an account, correct the employee number, and (module `organization`) manage assignments and contracts | `employee:manage` (manage; depends on `employee:read`) | Same as the viewer | planned |
| HR state owner | Change the employment state | `employee:status:change` (manage; depends on `employee:read`) | Same as the viewer. Not for an employee that is linked to the actor's own account (BR14) | planned |
| Group administrator | Access every company | `company:access:all` (existing) | Every company | implemented |
| Master data administrator | Manage the reference list `status_change_reason` | `master-data:manage` (existing) | Companies in access list | implemented |
| Account administrator | Change an account status | `user:update` (existing; check in BR9) | As built | implemented |
| Any active account | Read minimal lookups (id, name) | none | Per lookup rule of Settings Q29 | planned (lookups for divisions and positions belong to `organization`) |
| Feature module (code) | Read the employee of an id; use the employee state | none (in-process) | n/a | planned |

A system position passes every permission check. Do not use it to show a 403 or a hidden control.

## Scope

In scope:
- Employee record CRUD with audit, no hard delete (BR1, BR2, BR12, BR15, BR18).
- Employee number: generated from a Settings format, manual input, unique, correction history (BR3–BR5).
- Employment state machine with a reason list and an append-only status history (BR6–BR8).
- Account link: at most one account per employee and one employee per account (BR9).
- Minimum data check before an account becomes ACTIVE (BR10, BR11).
- Company scope on every read and write (BR13).
- Employee scope in Settings: the column, the reader subject, the impact counts (BR16).
- Parameters and reference lists registered in the Settings catalog (BR17).

Out of scope: see Problem and impact → Non-goals.

## Business rules

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| BR1 | An employee record exists without an account. A deactivated or deleted account leaves the employee unchanged. | Issue #12; Q3 | DB constraint | planned |
| BR2 | Each employee has an internal id (UUID) that never changes. Every relation (account link, assignment, contract, history, other modules) uses this id, not the employee number. | Issue #12; Oracle person id; Q7 | DB constraint | planned |
| BR3 | An employee number is unique across the deployment, also across companies. The server generates it from a format parameter in Settings (prefix and sequence). An actor with `employee:manage` may enter one by hand. A duplicate answers 409. | Q7 (orchestrator on user delegation) | service + DB unique | planned |
| BR4 | A correction of the employee number needs a reason. It writes one history row (old number, new number, reason, actor, time) in the same transaction. The old number stays searchable. No relation changes. The history is append-only. | Issue #12; Q7 | service | planned |
| BR5 | The company of an employee is chosen at creation and never changes. A transfer between companies is a non-goal. | Q10 | service + DB (no update path) | planned |
| BR6 | The employment states are DRAFT, PRE_ONBOARDING, ACTIVE, SUSPENDED, OFFBOARDING, INACTIVE, CANCELLED. Only these transitions are allowed: DRAFT → PRE_ONBOARDING, DRAFT → CANCELLED, PRE_ONBOARDING → ACTIVE, PRE_ONBOARDING → CANCELLED, ACTIVE → SUSPENDED, SUSPENDED → ACTIVE, ACTIVE → OFFBOARDING, SUSPENDED → OFFBOARDING, OFFBOARDING → INACTIVE. The server refuses every other transition with 422. A new employee starts in DRAFT. | Issue #12; Q4 | service (atomic conditional update) | planned |
| BR7 | Each transition needs a reason from the reference list `status_change_reason` and writes one status history row (from, to, reason, actor, time, optional note). The history is append-only. A deactivated reason cannot be chosen. | Issue #12 (status transition reason master data); Q4 | service | planned |
| BR8 | INACTIVE and CANCELLED are final. A final employee is read-only, except the read of history. The API has no delete for an employee. A mistaken record ends as CANCELLED. Rehire is a non-goal. | Q4; D11 | service | planned |
| BR9 | An account links to at most one employee, and an employee links to at most one account. A link needs `employee:manage` in the company of the employee. A final employee cannot get a link. The link and unlink are logged. | Issue #12 (one active account); Q3 | DB unique + service | planned |
| BR10 | The fields that an employee needs before an account is activated are a list in a Settings parameter. The server refuses a change of an account from PENDING to ACTIVE when the account is linked to an employee whose required fields are empty, with 422 and the list of the missing fields. | Issue #12; Q8 | service (check at the account status change) | planned |
| BR11 | The same refusal applies when the linked employee is not in PRE_ONBOARDING or ACTIVE. An account with no linked employee is not affected. | Q8 | service | planned |
| BR12 | The employee record holds only: full name, preferred name, birth date, gender, personal email, personal phone, join date, and the fields of BR2–BR9. It holds no national ID number, bank, tax, health, or salary field. | Q2; UU 27/2022 Pasal 4 | form + DB | planned |
| BR13 | A read or write of an employee outside the company access list of the actor answers 404, and a list leaves the row out. An act-as session uses the list of its target. A company administrator sees only its companies. | ADR 0035 decisions 4, 5; Q9 | service | planned |
| BR14 | An actor cannot change the state of the employee that is linked to the actor's own account. | Issue #14 (no self-approval); Q9 | service | planned |
| BR15 | Every mutation writes one activity log line in the same transaction. The line holds the employee number and id, the action, and the changed field names. It holds no value of a personal field. | S02; Q1 | service | planned |
| BR16 | The Settings scope level `employee` works: a version can target one employee, the reader resolves the employee level first, and the impact preview counts employees for company, location, employee type, and employee scopes. | Q11; `docs/modules/settings/data.md:87` | service + DB | planned |
| BR17 | The employee number format, the required fields before activation, and the status change reasons are not in code. The first two are parameters in the Settings catalog, the third is a reference list. The code holds only the state table of BR6 and the invariants. | User decision "no hardcode"; issue #12 | catalog seed | planned |
| BR18 | A create needs the company and the full name only. Other fields stay empty in DRAFT. An edit of personal fields is allowed in DRAFT, PRE_ONBOARDING, ACTIVE, and SUSPENDED, and in OFFBOARDING. | Q2; Q8 | service | planned |
| BR19 | The employee screen shows a warning when the employee is INACTIVE and the linked account is still ACTIVE. No automatic action runs. | Q12 | UI | planned |
| BR20 | A list of employees filters by company, state, and a search of name or number (including a former number). The list mode is recorded per screen in `ui.md`. | Q13 (open) | service | planned |

## Acceptance criteria

| ID | Rule | Given / when / then | Screen | Covered by |
|---|---|---|---|---|
| AC1 | BR1 | Given an employee E with no account, when HR reads E, then the reply is 200 and the account link is empty. | `/employees/$id` | service test |
| AC2 | BR1 | Given employee E linked to account A that has ACTIVE status, when the account is suspended, then E still exists with the same state and number. | - | service test |
| AC3 | BR2, BR4 | Given employee E (id X, number N1) with an assignment, when the number is corrected to N2, then the assignment still points to X, and a search for N1 returns E. | `/employees/$id` | service test |
| AC4 | BR3 | Given number EMP-0001 exists in company A, when HR creates an employee in company B with number EMP-0001, then the reply is 409. | `/employees/new` | service test |
| AC5 | BR3 | Given the format parameter prefix "EMP-" and last sequence 41, when HR creates an employee without a number, then the number is EMP-0042 (format of the seed; the digit width comes from the parameter). | `/employees/new` | service test |
| AC6 | BR4 | Given employee E, when HR corrects the number without a reason, then the reply is 422. With a reason, one history row exists with the old number, the new number, the reason, and the actor. | `/employees/$id` | service test |
| AC7 | BR5 | Given employee E of company A, when a client sends a different company in an update, then the reply is 422 and the company is unchanged. | - | service test |
| AC8 | BR6 | Given employee E in DRAFT, when an actor with `employee:status:change` moves E to ACTIVE, then the reply is 422 and the state is DRAFT. | `/employees/$id` | service test |
| AC9 | BR6 | Given employee E in ACTIVE, when two actors move E to SUSPENDED and to OFFBOARDING at the same time, then one request succeeds and the other answers 409 or 422, and the history has one row. | - | service test (parallel) |
| AC10 | BR7 | Given employee E in ACTIVE, when HR moves E to SUSPENDED with an active reason, then E is SUSPENDED and one history row exists. With a deactivated reason the reply is 422. | `/employees/$id` | service test |
| AC11 | BR8 | Given employee E in INACTIVE, when HR edits the name or links an account, then the reply is 409 or 422 (status code fixed in design) and nothing changes. | `/employees/$id` | service test |
| AC12 | BR9 | Given account A linked to employee E1, when HR links A to employee E2, then the reply is 409. | `/employees/$id` | service test |
| AC13 | BR10 | Given employee E (required fields: full name, birth date, personal phone, join date; E has no birth date) linked to account A in PENDING, when an administrator activates A, then the reply is 422 and the body lists "birth date". A stays PENDING. | `/users` | service test |
| AC14 | BR10 | Given the same E with all required fields, when A is activated, then A is ACTIVE. | `/users` | service test |
| AC15 | BR11 | Given E in DRAFT with all required fields and linked to A in PENDING, when A is activated, then the reply is 422 (state not PRE_ONBOARDING or ACTIVE). | `/users` | service test |
| AC16 | BR10, BR11 | Given account B with no linked employee, when B is activated, then B is ACTIVE as before. | `/users` | service test |
| AC17 | BR12 | Given a create request that holds a `nik` or `bank_account` field, then the reply is 422 and no row is written. | - | contract test |
| AC18 | BR13 | Given actor G with access to company X only and employee E of company Y, when G reads, edits, or changes the state of E, then each reply is 404; G's list leaves E out. | `/employees` | service test |
| AC19 | BR13 | Given actor H with the all-companies key, when H lists employees, then the list holds employees of every company, also of a company created after the grant. | `/employees` | service test |
| AC20 | BR14 | Given account A linked to employee E, when A (with `employee:status:change`) moves E to SUSPENDED, then the reply is 403 and E is unchanged. | `/employees/$id` | service test |
| AC21 | BR15 | Given HR edits the birth date of E, then the activity log line names the number and id and the field name "birth date" and does not hold the date. | - | service test |
| AC22 | BR16 | Given employee E, when a maker submits a Settings value at the scope employee E, then the version is saved and the reader returns it for E first. A value for another employee does not apply to E. | `/system-settings/parameters/$key/versions/new` | service test |
| AC23 | BR16 | Given 3 employees at location L, when a maker previews a value for L, then the preview shows 3. | `/system-settings/parameters/$key/versions/new` | service test |
| AC24 | BR18 | Given a create request with the company and full name only, then E exists in DRAFT with empty optional fields. A request without the full name answers 422. | `/employees/new` | service test |
| AC25 | BR19 | Given E is INACTIVE and the linked account A is ACTIVE, when HR opens E, then the screen shows the warning and the state of A. | `/employees/$id` | UI test |
| AC26 | BR7 | Given an actor without `employee:status:change` but with `employee:manage`, when the actor changes a state, then the reply is 403. | - | service test |
| AC27 | BR17 | Given the code reads the parameter key `employee.number.format` and the catalog seed lacks it, when the archtest runs, then it fails and names the key. | - | archtest |
| AC28 | BR20 | Given employee E had number N1 and now has N2, when HR searches the list for N1, then E is in the result. A search for a number that never existed returns an empty list. | `/employees` | service test |

QA scope: black box AC1–AC28 (needs a signed-in HR user, an administrator, and two companies); white box BR1–BR20. `feature-plan` copies this line into `Execution Context`.

## Abuse cases

| ID | Case | Attack | Expected result | Rule | Test | Status |
|---|---|---|---|---|---|---|
| AB1 | Cross-company read | HR of company X requests an employee id of company Y | 404; not in the list | BR13 | AC18 | planned |
| AB2 | Double submit | The same create sent twice or in parallel | One row; the second answers 409 on the number, or a replay of the same record | BR3 | AC4 | planned |
| AB3 | State race | Two parallel transitions from the same state | One success; the history has one row | BR6 | AC9 | planned |
| AB4 | Self-approval of state | A holder changes the state of its own employee record | 403 | BR14 | AC20 | planned |
| AB5 | Activation bypass | An administrator activates an account of an incomplete employee, or calls the account status endpoint directly | 422 with the missing fields | BR10, BR11 | AC13, AC15 | planned |
| AB6 | Mass assignment | The body carries `company_id` on update, `id`, `status`, or a sensitive field | 422; fields ignored by the contract (no unknown key) | BR5, BR12 | AC7, AC17 | planned |
| AB7 | Number change without trace | A client updates the number through the edit endpoint | The edit endpoint has no number field; only the correction endpoint changes it | BR4 | AC6 | planned |
| AB8 | Log leak | A personal value reaches the activity log line | The line holds the field name only | BR15, Q1 | AC21 | planned |
| AB9 | Number enumeration | A user guesses numbers to read employees of other companies | 404 for out-of-scope numbers; no timing or message difference between "none" and "other company" | BR13 | AC18 | planned |

## SOP decisions

| Rule | Decision | Reason |
|---|---|---|
| D11 | No hard delete. CANCELLED ends a mistaken record. | Records stay for audit (BR8) |
| D12 | State change is an atomic conditional update on the current state | Two parallel changes must not both win (BR6) |
| S09 | Scope by the company access list; 404 outside | ADR 0035 |
| S13 | History rows (status, number) are append-only | Audit; Fowler |

## Coverage

| # | Category | Status | Source |
|---|---|---|---|
| C1 | Problem and outcome | Clear | Problem and impact; issue #12 |
| C2 | Actors, permissions, scope | Clear | Q9, Q10; ADR 0035; BR13, BR14 |
| C3 | Scope and non-goals | Clear | Q2, Q4, Q10, Q12; Problem and impact |
| C4 | Rules and examples | Clear | BR1–BR20 with AC1–AC28 |
| C5 | Data, lifecycle, delete strategy | Clear | Q3, Q7; BR2, BR8, D11; tables are for `feature-design` |
| C6 | States and transitions | Clear | Q4; BR6–BR8 |
| C7 | UX flow and list mode | Clear | Q13 (user): list paged, histories in full. The screens come in `ui.md` (SA, feature-design step 6A) |
| C8 | Edge, failure, abuse | Clear | AB1–AB9 |
| C9 | Integrations and background work | N/A | No job in this module. The expiry job belongs to `organization` |
| C10 | Non-functional, privacy, compliance | Clear | Q1, Q2; BR12, BR15; UU 27/2022 |
| C11 | Impact on modules and contract | Clear | Codebase findings → Affected; Q8, Q11 |
| C12 | Terminology | Clear | New terms (Karyawan, Nomor induk, Status kerja) go to `docs/product-context.md` in design |
| C13 | Completion signal | Clear | AC1–AC28 |

## Clarifications

### Session 2026-12-22

- Q1 → A: the job continues. Employee activity log lines hold the number and id, never a personal value. The PRD row "Company access scope in `user`, `rbac`, `activity-log`" must land before a production release (user: default).
- Q2 → A: identity and basic contact only: full name, preferred name, birth date, gender, personal email, personal phone, join date. NIK, bank, tax, health, and salary wait for the `data-protection` and `payroll` rows (user: default).
- Q3 → A: new standalone `employees` table. `account_id` optional and unique. `users` stays the login profile, with no migration, no sync, and no backfill. Old accounts (for example the system admin) stay without an employee (user: default).
- Q4 → A: seven states with the BR6 table. Reasons from the list `status_change_reason`. HR triggers by hand; lifecycle uses the same service later. INACTIVE and CANCELLED are final. CANCELLED only from DRAFT or PRE_ONBOARDING. No rehire. No hard delete (user: default).
- Q6 (organization) → see [`organization`](../organization/README.md).
- Q7 → A: system-generated number from a Settings format; manual input allowed; unique across the deployment; correction writes a history row; relations use the UUID (orchestrator on user delegation, 2026-12-22).
- Q8 → A: the server enforces the minimum data and the state check for accounts that link to an employee. Accounts without an employee are not affected. The required field list is a Settings parameter. The one-time code flow (#16) stays out (orchestrator on user delegation, 2026-12-22).
- Q9 → A: keys `employee:read`, `employee:manage`, `employee:status:change`. No separate key for placement or contract. Out-of-scope rows answer 404. No self state change (orchestrator on user delegation, 2026-12-22).
- Q10 → A: the company sticks to the employee. No transfer between companies in this job (orchestrator on user delegation, 2026-12-22).
- Q11 → A: this job enables the `employee` scope and the impact counts in Settings (orchestrator on user delegation, 2026-12-22).
- Q12 → A: assignment and account Jabatan are independent. A state change never changes an account. The screen warns when an INACTIVE employee has an ACTIVE account (orchestrator on user delegation, 2026-12-22).
- Q13 → A: the employee list is paged with filters in the URL; the histories (status, number) inside the employee detail show in full, with no paging (user, 2026-12-22).
- ASSUMPTION A1: employee mutations log number and id only. Until the company scope exists in `activity-log`, a log reader of another company sees those lines → the PRD row "Company access scope" lands before a production release; the start bundle shows it.
- ASSUMPTION A2: the seed of the required-field list is full name, birth date, personal phone, join date, and "has an effective primary assignment on the activation date" (the last item is checked in `organization`) → HR edits the list in Settings; the start bundle shows it. [Guessing]
- ASSUMPTION A3: the employee number format seed is a prefix plus a zero-padded sequence per deployment; the exact default belongs to the deployment → design names the parameter. [Guessing]
- ASSUMPTION A4: the status code for an edit of a final employee (AC11) is fixed in design. [Guessing]

## Ready

Ready: 2026-12-22, user — the Definition of Ready holds (`feature-discovery` step 7). 20 rules, 28 examples, 4 ASSUMPTION.

SA hand-off: this module has screens, so `Next: SA` until `ui.md` exists (`feature-design` step 6 part A). Open items for `ARC` in design:
- The mechanism for the account activation check of BR10 and BR11 without a module import (a `platform/` hook).
- The edit of `settings` tables for the employee scope (BR16).
- The status code of AC11 (ASSUMPTION A4).
- The seed values of A2 and A3.

## Open questions

None.
