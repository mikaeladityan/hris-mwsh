# User

Status: discovery (branch `feature/company-access-scope`, tier Full, job `feature`, design scope `product`)
Owner modules: backend `apps/api/internal/modules/user/`, contract `packages/contract/openapi/paths/`, frontend `apps/web/src/features/user/`
Base path: `/api/app/users`
Design session: `product` with [`rbac`](../rbac/README.md) and [`activity-log`](../activity-log/README.md). This file holds the shared
discovery of the three modules (problem, findings, weak points, shared rules). The delta sections in the other two
files hold their own rules and examples. ADR: [0035](../../architecture/0035-company-access-scope.md).
Plans: none yet (`feature-plan` writes it after design).

## Purpose

The module `user` lists, reads, creates, and changes accounts, and grants act-as. ADR 0035 adds the company access list
per account. This job applies that list to `user`, `rbac`, and `activity-log`. A company administrator then sees and
changes only the accounts and log rows of the companies in the list of the administrator.

## Problem and impact

- Problem: ADR 0035 point 7 says `user`, `rbac`, and `activity-log` still show the data of every company. Employee data
  is already scoped (`docs/modules/employee/README.md` BR14). An HR administrator of company A can still list the
  accounts of company B, read the log lines of company B, and act as an account of company B.
- Who has it: every holder of `user:read`, `system:account:assign`, `activity_log:read`, and an act-as grant, in a
  deployment with two or more companies.
- Outcome: the company access list limits each account, Jabatan count, log row, and act-as target to the scope of the
  actor. An out-of-scope row answers 404 or leaves the list (ADR 0035 point 5).
- Success signal: every AC of the three modules passes; a black-box run with two companies and two administrators
  shows no row of the other company on any list, detail, count, or log filter.
- Non-goals:
  - A new company access screen. The list is managed already (`rbac` BR-R1).
  - Data classes, direct-report scope, and delegation (issue #14, neighbor).
  - Employee, salary, and calendar scope (other jobs).
  - Row-level security in Postgres (ADR 0035 point 1).
  - Hiding Jabatan rows per company: a Jabatan has no company (Q9 of Settings).
- Affected modules and data: `user` (list, detail, create, mutations, act-as flags), `rbac` (account list, counts,
  write of Jabatan), `activity-log` (`logging_activities`, `activity.Writer`, list, count, clean), `act-as` (eligibility,
  doc owned by that module), `platform/rbac` (`CompanyScope`), `employee` and `organization` (callers of the writer).
- Dependencies on the parallel pipelines (their scope is not designed here):
  - `feature/employee-import` (employee): the import calls the shared account create function. Rule BR3 changes that
    function, so the import needs no company list of its own beyond employee BR15.
  - `feature/calendar-privacy` (calendar, privacy-notice): new log lines of a company-bound action pass the company tag
    (`activity-log` BR-L1); an untagged line is visible to the all-companies scope only.
  - Neighbor issue #14 (simplified RBAC): it plans the data scopes `self`, `direct reports`, `department`, `location`.
    This job does not take them. A later scope must reuse `rbac.CompanyScope`.

## Weak points of the request

1. **[Certain]** The PRD row says "filter Jabatan". A Jabatan (division, position, role) has no company, and ADR 0035
   point 6 keeps global data global. The row cannot mean "hide a Jabatan per company". Evidence:
   `apps/api/migrations/00001_hris_init.sql:30-64`. The design here filters the account counts of a Jabatan and limits
   who changes it (`rbac` BR-R3, BR-R4).
2. **[Certain]** `logging_activities` has no company column (`apps/api/migrations/00001_hris_init.sql:141-149`).
   A log row names an actor email and a text. The filter needs a new column or a derived rule. The table is the
   largest in the system (5,000,000 rows in the benchmark; `docs/modules/activity-log/README.md` BR8).
3. **[Certain]** No backfill exists. `migrations/00003_settings.sql` creates `account_companies` and fills nothing.
   After release, an administrator without `company:access:all` and with an empty list sees zero accounts. This is a
   lockout risk (BR7).
4. **[Certain]** Act-as eligibility checks division and rank only (`apps/api/internal/modules/user/queries.sql`,
   `ListActAsEligibleIDs`). A session takes the scope of its target (ADR 0035 point 4). An actor of company A can then
   gain the scope of company B (BR5).
5. **[Certain]** `GET /rbac/accounts` does not exclude the developer Role (`apps/api/internal/modules/rbac/queries.sql`,
   `ListRbacAccounts`), unlike `GET /users` (`ListUsers`: `r.slug <> 'developer'`). A holder of
   `system:account:assign` sees developer accounts. BR1 closes this.
6. **[Likely]** One extra indexed query per list request (ADR 0035 consequences). The activity log list is the
   hot path; its count must stay bounded (`activity-log` BR8).
7. No conflict with S09 or `docs/product-context.md`: ADR 0035 is Accepted and decides the model.

## Codebase findings

- Exists: the scope helper `rbac.CompanyScope` returns `Scope{All, IDs}`, reads Postgres on each call, and uses the
  target of an act-as session (`apps/api/internal/platform/rbac/companyscope.go:21-42`).
- Exists: `account_companies (account_id, company_id)` with cascade on the account and restrict on the company
  (`apps/api/migrations/00003_settings.sql:38-48`); query `ReadCompanyScope` (`apps/api/internal/platform/db/queries.sql:65-69`).
- Exists: the list is managed by `GET` and `PUT /rbac/accounts/{id}/companies` with `system:account:assign`, the S2-F2
  subset rule, a protected-target rule, an idempotency key, a request lock, and 404 for a company outside the scope
  (`apps/api/internal/modules/rbac/service_account_companies.go:48-210`, `routes.go`).
- Exists: employee list and detail use the scope. The list passes `ScopeAll` and `CompanyIds` to the query; the detail
  compares `scope.Allows(company)` and answers 404 (`apps/api/internal/modules/employee/list.go:33-56`,
  `detail.go:19-30`). Organization does the same through `employeeInScope` (`apps/api/internal/modules/organization/service.go:68-78`).
- Exists: the `ListRbacAccounts` row carries `company_all` and `company_count` for the Akun section
  (`apps/api/internal/modules/rbac/queries.sql:255-275`; `docs/modules/rbac/ui.md:7`).
- Exists: the new employee account gets a list with its company only (`docs/modules/employee/README.md` BR15).
- Exists: `user` list and detail have no scope: `ListUsers`, `CountUsers`, `GetUser` filter by status, role, search, and
  exclude the actor and the developer Role (`apps/api/internal/modules/user/queries.sql:1-62`). Routes use only
  `rbac.UserRead|UserCreate|UserUpdate|UserDelete` (`apps/api/internal/modules/user/routes.go:22-42`).
- Exists: the activity log list and count have no actor scope (`apps/api/internal/modules/activitylog/queries.sql:1-40`);
  the routes use `activity_log:read` and `activity_log:clean` only (`route.go:16-20`).
- Exists: `activity.Writer.Log`, `LogTx`, and `LogFor` write email, activity, and description. In an act-as session the row
  names the real actor and the description starts with `[act-as <target email>]`
  (`apps/api/internal/platform/activity/activity.go:1-120`, S02).
- Exists: `ListActAsEligibleIDs` and `FindActAsTarget` decide act-as targets by division and rank
  (`apps/api/internal/modules/user/queries.sql`, `apps/api/internal/platform/rbac/actas.go:224-247`).
- Exists: `rbac.IsProtectedRole` and `HasPerm` (a system position passes every key check). The developer and system
  accounts are limited to system actors in `assertCompanyAccessManageable`.
- Affected: callers of `activity.Writer` in `employee`, `organization`, `settings`, `rbac`, `user`, `auth`, `me`, and
  `activitylog` (blast radius of BR-L1; the plan lists each with `codegraph callers`).
- Not found: a company column on `logging_activities`; a scope filter on `ListUsers`, `ListRbacAccounts`,
  `ListRoles` counts, and the act-as eligibility query; `docs/modules/user/` before this file.
- Not found: development data. `psql` runs only in the session that talks to the user (`docs/conventions/discovery.md` §1
  item 6), so the count of accounts with an empty list and the count of holders of `company:access:all` are not read.
  The design and plan must read them (L552) before the release rule of BR7 is final.
- Practice: an administrator that is scoped to an administrative unit manages only the users in that unit, and an
  administrator with an organization-wide role is protected from a scoped one (Microsoft Entra, "Administrative units",
  <https://learn.microsoft.com/en-us/entra/identity/role-based-access-control/administrative-units>, checked
  2026-12-22). An account that belongs to no unit is then out of reach of a scoped administrator [Likely: the page does
  not state this directly].
- Practice: limit access to the logs to authorized people, and treat a log as sensitive data (OWASP Developer Guide,
  "Implement Security Logging and Monitoring", <https://devguide.owasp.org/04-design/02-web-app-checklist/09-logging-monitoring>;
  OWASP ASVS 4.0 V7, <https://github.com/OWASP/ASVS/blob/master/4.0/en/0x15-V7-Error-Logging.md>; checked 2026-12-22).
- Practice: read the access list fresh for each request so a change applies at once (OWASP ASVS 5.0 8.3.2, as cited in
  ADR 0035 point 4).
- Practice: UU 27/2022 (Pelindungan Data Pribadi) requires protection of personal data against access by an
  unauthorized party (<https://peraturan.bpk.go.id/Details/229798/uu-no-27-tahun-2022>). The log text holds employee
  numbers and emails. No article number is cited here [Guessing on the exact article].

## Actors and permissions

| Actor | Can | Permission key | Scope (S05) | Status |
|---|---|---|---|---|
| Group administrator | List and manage every account, read every log row, manage the company list of any account | `company:access:all` plus the keys below | all companies | implemented (key) |
| Company administrator | List, read, create, and change accounts of own companies; read log rows of own companies | `user:read`, `user:create`, `user:update`, `user:delete`, `system:account:assign`, `activity_log:read` | companies in the access list | planned |
| Holder of act-as grant | Act as an account whose companies are inside the own scope | grant by a system account (`act-as`) | target inside own scope | planned |
| System account | Passes every check; sees developer and system accounts | system position | all companies | implemented |
| Developer account | Same as system; hidden from every non-system actor | developer Role | all companies | implemented |

A system position passes every permission check. Do not use it to show a 403 or a hidden control.

## Scope

In scope:
- The account filter of the user list, the user detail, and the mutations (BR1, BR2, BR8).
- The company list on account create (BR3) and the release rule for old accounts (BR7).
- The act-as eligibility by scope (BR5).
- The rules of `rbac` and `activity-log` in their delta sections.

Out of scope:
- A new permission key. The existing keys and `company:access:all` are enough [Certain: see Coverage C2].
- Employee, salary, calendar, and privacy-notice rows.
- Notification recipients: they follow `employee:manage` in the employee company (organization BR22).

## Business rules

Rules of the module `user`. Other modules use their own prefix: `BR-R` (rbac), `BR-L` (activity-log).

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| BR1 | An actor without the all-companies scope sees and manages an account only when the company access list of that account holds at least one company of the actor scope. An account with an empty list, an account that holds `company:access:all`, a system account, and a developer account are visible to the all-companies scope only. The developer Role stays hidden from every actor of `GET /users`, as today. | Q1; ADR 0035 points 2, 5; Entra administrative units | service + query | planned |
| BR2 | A read, change, status change, password reset, hard delete, or act-as grant of an account outside BR1 answers 404 with the text of a missing account. A list leaves the row out, and its `total` counts only visible rows. The answer for an out-of-scope id and a missing id are the same. | ADR 0035 point 5; S09 | service | planned |
| BR3 | A non-all actor gives at least one company in the create request, and every company is inside its scope. A company outside the scope answers 404 before any validation error. The all-companies actor may give none. The list is written in the same transaction as the account. The shared create function that `employee` uses keeps its own rule (employee BR15). | Q2; employee BR8, BR15; D2 | service (`db.InTx`) | planned |
| BR4 | The Jabatan picker (`role-options`) stays a global lookup. The S2-F2 rule still limits the Jabatan that an actor assigns. | Q3; ADR 0035 point 6 | service | planned |
| BR5 | An account is an act-as target only when it is visible by BR1 and its company list is inside the scope of the actor; a target that holds the all-companies scope is a target only of an all-companies actor. A start request for another target answers 404. The eligibility flags of the user list follow the same rule. | Q5; ADR 0035 point 4; ADR 0007 | query + service | planned |
| BR6 | Each route of the three modules reads the scope with `rbac.CompanyScope` on the request, never from the token. In an act-as session the scope is the one of the target. A change of the list applies on the next request. | ADR 0035 point 4; ASVS 5.0 8.3.2 | platform/rbac | planned |
| BR7 | The release gives no company to an existing account (fail closed). A holder of the all-companies scope sees the accounts with an empty list ("Belum ada perusahaan") and assigns their lists before the administrators of other companies work. The release checklist names this step. | ASSUMPTION A1 | release step, no migration | planned |
| BR8 | A change of an account that BR1 allows keeps every rule that exists today: S2-F2, the protected-target rule, the self-change rule, the employee-owned account rule, and the `RBAC_GRANT` lock. The scope adds a check; it removes none. | user module code; employee BR13 of organization | service | planned |
| BR9 | Every mutation of an account writes the activity log line in the same transaction, with the company of the account (one row per company of the account, `activity-log` BR-L1). | S02; BR-L1 | service | planned |

## Acceptance criteria

Setup of every example: companies A and B; administrator `hr-a` with scope {A}; `hr-ab` with scope {A, B}; `group` with the
all-companies key; accounts `u-a` (list {A}), `u-b` (list {B}), `u-ab` (list {A, B}), `u-none` (empty list), `u-all`
(holds the all-companies key), a system account `sys`, and a developer account `dev`.

| ID | Rule | Given / when / then | Screen | Covered by |
|---|---|---|---|---|
| AC1 | BR1 | Given `hr-a`, when it lists users, then the rows are `u-a` and `u-ab`; `u-b`, `u-none`, `u-all`, `sys`, and `dev` are absent and `total` is 2 | `/user` | service test + QA black box |
| AC2 | BR1 | Given `hr-ab`, when it lists users, then the rows are `u-a`, `u-b`, `u-ab`; `u-none` and `u-all` are absent | `/user` | service test |
| AC3 | BR1 | Given `group`, when it lists users, then `u-a`, `u-b`, `u-ab`, `u-none`, `u-all`, and `sys` appear and `dev` stays absent | `/user` | service test |
| AC4 | BR2 | Given `hr-a`, when it sends GET, PATCH profile, PATCH role, PATCH status, reset-password, and DELETE hard for `u-b`, then each answers 404 `NOT_FOUND` with the body of an unknown id, and no row changes | - | route test (one case per route) |
| AC5 | BR2 | Given `hr-a`, when it reads `u-b` and then a random unknown id, then both answers have the same status, code, and text | - | route test |
| AC6 | BR2 | Given `hr-a` with `search` equal to the email of `u-b`, when it lists, then `items` is empty and `total` is 0 | `/user` | service test |
| AC7 | BR3 | Given `hr-a`, when it creates a user with company list {A}, then the account exists with list {A}; with list {B}, then 404 and no account; with an empty list, then 422 on `company_ids` | `/user/new` | route test |
| AC8 | BR3 | Given `group`, when it creates a user with an empty list, then the account exists with an empty list and `hr-a` cannot see it | `/user/new` | service test |
| AC9 | BR3 | Given a create that fails after the account insert (a forced error on the list insert), when the request ends, then no account and no list row exists | - | service test |
| AC10 | BR4 | Given `hr-a`, when it loads `role-options`, then the same Jabatan list as `group` loads, except the Jabatan that S2-F2 refuses | `/user/new` | route test |
| AC11 | BR5 | Given `hr-a` holds a grant for the division of `u-a`, `u-b`, and `u-all` and rank allows all three, when it starts act-as for `u-a`, then it succeeds; for `u-b` and `u-all`, then 404 and no session | `/user` | route test + QA black box |
| AC12 | BR5 | Given `hr-ab`, when it starts act-as for `u-ab`, then it succeeds; the session scope is {A, B} | - | service test |
| AC13 | BR5 | Given the user list of `hr-a`, when the rows load, then `can_act_as` is true for `u-a` only | `/user` | service test |
| AC14 | BR6 | Given `hr-a` with a token issued before `PUT /rbac/accounts/{hr-a}/companies` removed company A, when it lists users on the next request, then the list is empty | - | route test |
| AC15 | BR6 | Given `hr-a` in an act-as session as `u-ab`, when it lists users, then the scope is {A, B} and `u-b` appears | - | service test |
| AC16 | BR7 | Given an old account `old` with an empty list and a Jabatan with `user:read`, when `old` lists users after the release, then `items` is empty and `total` is 0; after `group` sets its list to {A}, then `u-a` appears | `/user` | service test + QA black box |
| AC17 | BR8 | Given `hr-a` without the keys of the Jabatan of `u-a`, when it changes the Jabatan of `u-a`, then 403 (S2-F2) as before; given `hr-a` and its own account, then the self-change rule answers as before | - | route test |
| AC18 | BR8 | Given `u-a` owns an employee, when `hr-a` changes the profile of `u-a` through the User menu, then the employee-owned rule answers as before | - | route test |
| AC19 | BR9 | Given `hr-a` changes the status of `u-a` (list {A}), when the change commits, then one log line exists and carries company A; for `u-ab` it writes two lines, one for A and one for B | - | service test |
| AC20 | BR1, BR2 | Given no token, every user route answers 401; given a token without the key, 403; the scope check runs after the key check | - | route test |

QA scope: black box AC1–AC20 (two companies, two administrators, a group administrator, a system and a developer account,
an act-as grant); white box BR1–BR9. `feature-plan` copies this line into `Execution Context`.

## Abuse cases

| ID | Case | Attack | Expected result | Rule | Test | Status |
|---|---|---|---|---|---|---|
| AB1 | Account enumeration | `hr-a` guesses ids and emails of company B | 404 equal to a missing id; empty search result | BR2 | AC5, AC6 | planned |
| AB2 | Orphan account | A company administrator creates an account with no company to hide it from peers, or to reach it later | 422 for a non-all actor; an orphan is visible to the all-companies scope only | BR3, BR1 | AC7, AC8 | planned |
| AB3 | Scope climb by act-as | `hr-a` acts as `u-b` or `u-all` to read company B | 404 on start; no session | BR5 | AC11 | planned |
| AB4 | Create into another company | `hr-a` posts `company_ids` with B | 404 before validation, so the answer does not tell whether B exists | BR3 | AC7 | planned |
| AB5 | Stale scope | A removed administrator keeps a valid token | The scope is read on each request, so the list is empty at once | BR6 | AC14 | planned |
| AB6 | Lockout at release | Old accounts have empty lists and see nothing | A release step lists them; the all-companies scope assigns the lists | BR7 | AC16 | planned |
| AB7 | Developer exposure | A holder of `system:account:assign` lists developer accounts | Hidden from every non-system actor | BR1 | AC1, AC3 | planned |

## SOP decisions

| Rule | Decision | Reason |
|---|---|---|
| S09 | Scope by the company access list; 404 outside | ADR 0035 |
| S05 | Row scope on every list and detail of the three modules | `docs/product-context.md` |
| S02 | Every mutation writes the activity log line in its transaction | BR9 |
| D02 | Filter in the query with `ScopeAll` and `CompanyIds`, never per row in Go (no N+1) | employee precedent `list.go:46` |

## Coverage

| # | Category | Status | Source |
|---|---|---|---|
| C1 | Problem and outcome | Clear | Problem and impact; ADR 0035 point 7 |
| C2 | Actors, permissions, scope | Clear | Q1, Q3, Q5; keys exist (`packages/contract/permissions.yaml`, `company:access:all`); no new key |
| C3 | Scope and non-goals | Clear | Scope; Q3 (Jabatan) |
| C4 | Rules and examples | Clear | BR1–BR9 with AC1–AC20; `rbac` and `activity-log` deltas |
| C5 | Data, lifecycle, delete strategy | Clear | Q4; the log column is a design item; accounts keep hard delete as today |
| C6 | States and transitions | N/A | No new status; the list and act-as session states stay |
| C7 | UX flow and list mode | Clear (ASSUMPTION A6) | Same screens, one new field on create (BR3); list mode stays as in `/user`; `feature-design` writes `ui.md` for the field and the empty state "Belum ada perusahaan" |
| C8 | Edge, failure, and abuse cases | Clear | Abuse cases AB1–AB7; deltas |
| C9 | Integrations and background work | Clear | No job changes; the retention job stays global (`activity-log` BR-L6) |
| C10 | Non-functional, privacy, compliance | Clear | S02, S09; log is sensitive data (OWASP); count bounded (`activity-log` BR-L4) |
| C11 | Impact on modules and the contract | Clear | Affected list; contract changes are a design item (`company_ids` on create; no new path) |
| C12 | Terminology | Clear | Daftar akses perusahaan, Jabatan, Account in `docs/product-context.md:43` |
| C13 | Completion signal | Clear | AC1–AC20; the deltas |

## Clarifications

### Session 2026-12-22

Round 1 (user answered option 1 of each question, relayed by the coordinator):

- Q1 (C2): When does a non-all actor see an account? → A: option 1: when the list of the account touches the scope of the actor; an account with an empty list, with the all-companies key, a system account, and a developer account only for the all-companies scope (user). Applied in BR1, BR2.
- Q2 (C2): What list does an account created through the User menu get? → A: option 1: a non-all actor gives at least one company inside its scope; the all-companies actor may give none; outside the scope 404 (user). Applied in BR3.
- Q3 (C3): How does the scope reach Jabatan? → A: option 1: a Jabatan stays global; counts show in-scope accounts only; a write of division, position, role, or permissions needs `company:access:all` too (user). Applied in `rbac` BR-R3, BR-R4.
- Q4 (C5): How does the log filter by company? → A: option 1: a new nullable `company_id` column on `logging_activities` with an index on (`company_id`, `created_at`); a row without a company is for the all-companies scope only (user). Applied in `activity-log` BR-L1, BR-L2.
- Q5 (C2): May an actor act as an account of another company? → A: option 1: no; the target list must be inside the scope of the actor; another target leaves the eligibility list and the start answers 404 (user). Applied in BR5.
- ASSUMPTION A1: existing accounts get no company at release; the all-companies scope assigns lists (BR7). The user did not correct it.
- ASSUMPTION A2: the log clean stays global and needs `company:access:all` (`activity-log` BR-L6). The user did not correct it.
- ASSUMPTION A3: developer and system accounts and their log rows are visible to the all-companies scope only (BR1, `activity-log` BR-L2). The user did not correct it.
- ASSUMPTION A5: Q4 gives one company per row. An action that touches several companies writes one row per company in the same transaction (`activity-log` BR-L1). The SA derived this from Q4; the user sees it at the Ready stop.
- ASSUMPTION A6: no list screen changes its list mode (`/user`, the Akun section, `/activity-log`). The create form gets one company field (BR3). `feature-design` writes the field, the empty state "Belum ada perusahaan", and the 403 states of BR-R4 in `ui.md`.
- ASSUMPTION A4: the SA did not read the development data (no `psql` in a worker session). The release step of BR7 stays open until the count of accounts with an empty list is known.

## Ready

Ready: 2026-12-22, user (answer "ya"; ASSUMPTION A1–A6 accepted, A5 seen).
