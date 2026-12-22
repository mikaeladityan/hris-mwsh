# Employee

Status: implemented (records done 2026-12-22, solo mode; Ready again 2026-12-22 after design batch 1 and 2)
Owner modules: backend `apps/api/internal/modules/employee/`, contract `packages/contract/openapi/paths/employee.yaml`, form schemas `packages/shared/src/employee/`, frontend `apps/web/src/features/employee/`
Base path: `/api/app/employee`
Plans: [`2026-12-22-hr-core`](../../plans/2026-12-22-hr-core.md)
Design scope: `product` with [`organization`](../organization/README.md) (`docs/prd/README.md` → Design session scope). The two modules share one job, `hr-core`.

## Purpose

The Employee record holds who works for a company of the deployment: an immutable internal id, a
system-generated employee number, the employment state, and the minimum personal data. One form,
"Buat Karyawan", creates the employee, its login account, and its first primary assignment in one
transaction. The account follows the employment state and the Jabatan of the primary assignment.
Placement, contracts, and reporting lines belong to the module `organization`.

## Problem and impact

- Problem: HRIS has no person record apart from the login. `users.account_id` is required
  (`apps/api/migrations/00001_hris_init.sql:75-88`) and an account needs a Jabatan
  (`accounts.role_id`, same file, line 53-64). HR cannot record an employee number, an employment
  state, or the join date. An administrator creates the account in the User menu and sets the Jabatan by hand.
- Who has it: HR operations of each company in the deployment, and every later module that needs
  "the employee" (attendance, leave, payroll, lifecycle).
- Outcome: HR fills one form. The server creates the employee with a generated number, a login
  account with the Jabatan of the chosen division and position, and the first primary assignment.
  The employee state controls the account. A later change of the primary assignment moves the account
  to the new Jabatan.
- Success signal: one submit creates all three records or none; the number comes from the Settings
  format and never changes; an invalid state change answers 422; a suspended employee cannot log in;
  a new account can do nothing but change its password until it does (issue #12 acceptance criteria;
  design batch 1 and 2).
- Non-goals (neighbors only):
  - Employee import from CSV or Excel (#18). It will call the same create function (BR8); no import code here.
  - Account activation by one-time code (#16) and MFA.
  - Simplified RBAC (#14): scope by direct report, data classes, delegation, removal of `rbacReadKeys`.
  - Company access scope in `user`, `rbac`, `activity-log` (PRD row). See ASSUMPTION A1.
  - Payroll salary data, bank, tax, health, and the national ID number (NIK). They wait for the PRD row `data-protection` (#63) (Q2).
  - Onboarding and offboarding tasks (#49, #51). They will use the states DRAFT, PRE_ONBOARDING, OFFBOARDING through the service of this module.
  - Rehire (a returning employee), transfer between companies (Q4, Q10), and a change of the login email.
  - A manual number, a number correction, and the old-system number (Q7 reopened).
  - Accounts without an employee (system administrators): they stay in the User menu (`user`).
- Affected modules and data: new module `employee`; `user` (account create and Jabatan code moves to shared code; linked accounts are managed here); `auth` and `me` (must-change-password flag, restricted session, first-login change); the `middleware` guard; `settings` (employee scope, parameter keys, reference lists, master data screen lists); `rbac` (new keys; Jabatan lookup by division and position); `activity-log` (new lines); `apps/web` (new routes, sidebar entry, change-password redirect); the process environment (the default password).

## Codebase findings

Exists:
- `accounts` (email, password, status PENDING/ACTIVE/SUSPENDED, `role_id`, `sessions_revoked_at`) and `users` (profile, `account_id` NOT NULL) (`apps/api/migrations/00001_hris_init.sql:53-88`).
  `roles` has a unique pair (division, position) (`00001_hris_init.sql:176`).
- The User module creates an account ACTIVE with a password typed by an administrator, in one transaction with the profile
  (`apps/api/internal/modules/user/service.go:267-302`, `queries.sql:132-144`).
- Every path that sets a Jabatan runs `assertRoleAssignable` after the `RBAC_GRANT` lock: no change to the own account, protected Jabatan refused,
  delegation rule S2-F2 (an actor gives only keys it holds), and a session revoke on change
  (`apps/api/internal/modules/user/assign.go:19-84`, `service.go:336-368`). Helpers `rbac.IsProtectedRole` and `rbac.MissingPermissions` are already shared
  (`apps/api/internal/platform/rbac/assign.go:10-16`).
- `RequireActive` reads the account status on each request (`apps/api/internal/platform/httpx/middleware/guard.go:199-202`).
  `PATCH /api/app/me/password` exists (`apps/api/internal/modules/me/routes.go:50`).
- `settings` owns companies, `account_companies`, locations, reference lists, the parameter catalog, the reader, and lookups
  (`apps/api/migrations/00003_settings.sql`; `docs/modules/settings/README.md`).
- `settings_parameter_versions` has no `employee_id`. The scope CHECK refuses `scope_level = 'employee'`
  (`00003_settings.sql:127-129`; `docs/modules/settings/data.md:87-88`).
- ADR 0035: company is a level of the organization structure; out-of-scope rows answer 404.
- Process configuration comes from `caarlos0/env` in `apps/api/internal/platform/config/config.go`.
- Accounts have no flag "must change password" (grep of `apps/api/migrations/`: none).

Reuse:
- The company scope helper, `reference_list_items` (kind `status_change_reason`), the Settings reader and catalog, `activity.Writer`, `httpx`, `dbtest`, `auth.HashPassword`.

Affected:
- `user`: `createUser`, `changeRole`, `changeStatus`, `hardDelete`, and `assertRoleAssignable` call shared code after the move (Q-B). `PATCH /users/{id}/role`, `PATCH .../status`, and `DELETE /users/{id}` answer 409 for an account that belongs to an employee.
- `auth`: login returns the flag. `me`: `changePassword` clears the flag and logs it. `middleware`: one guard for the restricted session.
- `apps/web`: the BFF session must read the flag and redirect to the change-password screen (`/me/change-password`).
- `settings`: employee scope column, preview counts, three new reference list kinds in master data.

Not found:
- No employee, state, or number table. No `employee` permission key. No config value for a default password.
- Development data: not read. No employee data exists to count or sample (L322, L552 do not apply yet).

Practice (accessed 2026-12-22):
- Practice: A person has an internal id and a separate business "person number" that does not depend on the worker type. Source: Oracle HCM, Worker Numbers, <https://docs.oracle.com/en/cloud/saas/human-resources/faigh/considerations-for-using-worker-numbers.html> [Certain]
- Practice: Specific personal data (health, biometric, children, personal finance) gets a higher protection class in Indonesian law. Source: UU 27/2022 Pasal 4, <https://jdih.komdigi.go.id/produk_hukum/view/id/832/t/undangundang%2Bnomor%2B27%2Btahun%2B2022> [Likely]
- Practice: A state machine is a table of allowed transitions, enforced on the server, with an atomic conditional update. Source: CWE-841, <https://cwe.mitre.org/data/definitions/841.html> [Likely]
- Practice: A shared or default credential is a known weakness; a system that sets one forces a change at first use and does not return it. Source: OWASP ASVS 5.0, V6 Authentication (initial and default passwords), <https://github.com/OWASP/ASVS/tree/v5.0.0/5.0/en>; CWE-1392 Use of Default Credentials, <https://cwe.mitre.org/data/definitions/1392.html> [Likely] (chapter and item numbers not verified in this session)

Recommendation: a standalone `employees` table with a one-to-one account; a create function shared by the form and a later import; the account rules in one shared package; a flag that limits a new session to the password change.

## Actors and permissions

| Actor | Can | Permission key | Scope (S05) | Status |
|---|---|---|---|---|
| HR viewer | List and read employees and the status history | `employee:read` (view) | Employees of the companies in the actor's access list; others answer 404 | implemented |
| HR operator | Create an employee (with account and first primary assignment), edit personal data, and (module `organization`) manage assignments and contracts | `employee:manage` (manage; depends on `employee:read`) | Same as the viewer | implemented |
| HR state owner | Change the employment state (this also changes the account) | `employee:status:change` (manage; depends on `employee:read`) | Same. Not for the employee of the actor's own account (BR16) | implemented |
| Group administrator | Access every company | `company:access:all` (existing) | Every company | implemented |
| Master data administrator | Manage the reference list `status_change_reason` | `master-data:manage` (existing) | Companies in access list | implemented |
| Any active account | Change its own password (also with the must-change flag) | none (`me`) | Own account | implemented |
| Feature module (code) | Read the employee of an id and its state | none (in-process) | n/a | implemented |

A system position passes every permission check. Do not use it to show a 403 or a hidden control. The operator who creates an
employee also needs to hold every key of the Jabatan that the new account gets (delegation rule S2-F2, BR13 of `organization`).

## Scope

In scope:
- One form creates employee, account, and first primary assignment (BR8, BR9).
- Employee number: generated, never edited (BR3).
- Employment state machine with a reason list and an append-only status history (BR5–BR7).
- The account: created with a default password and a must-change flag, follows the state, company list set at creation (BR10–BR12, BR15).
- Required data list from Settings (BR9).
- Company scope on every read and write (BR14).
- Employee scope in Settings: the column, the reader subject, the impact counts (BR18).
- Parameters and reference lists in the Settings catalog (BR19).

Out of scope: see Problem and impact → Non-goals.

## Business rules

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| BR1 | An employee has exactly one account, and an account belongs to at most one employee. The one exception is a CANCELLED employee: its account is deleted (BR12). The employee stays when its account is suspended. This job has no unlink and no relink. | Issue #12; Q3 reopened (user, 2026-12-22, design batch 1) | DB unique + service | implemented |
| BR2 | Each employee has an internal id (UUID) that never changes. Every relation uses this id, not the number. | Issue #12; Oracle person id | DB constraint | implemented |
| BR3 | The server generates the employee number in this format, with no separator: company code, join date `YYYYMMDD`, and a sequence of 4 digits (example `MDL202612220001`). The company code is the `code` of the employee company in the Settings master data. The join date is the join date of the create request. The sequence counts per company, so `MDL…0001` and `FLB…0001` can both exist. The number stays unique because the company code differs. The digit width (seed 4) is the Settings parameter `employee.number.format`, so HR can widen it. When the sequence of a company passes the width (9999 at width 4), the create answers 422 `EMPLOYEE_NUMBER_EXHAUSTED` and HR widens the width in Settings. No request field sets the number, no endpoint changes it, and it has no history. A later change of the company code does not change an existing number (the company of an employee never changes, BR4). An employee from the old system gets a new number; the old number is not stored. | Q7 reopened (user, 2026-12-22, design batch 1); start bundle (user, 2026-12-22) | service + DB unique | implemented |
| BR4 | The company of an employee is chosen at creation and never changes. A transfer between companies is a non-goal. | Q10 | service | implemented |
| BR5 | The employment states are DRAFT, PRE_ONBOARDING, ACTIVE, SUSPENDED, OFFBOARDING, INACTIVE, CANCELLED. Only these transitions are allowed: DRAFT → PRE_ONBOARDING, DRAFT → CANCELLED, PRE_ONBOARDING → ACTIVE, PRE_ONBOARDING → CANCELLED, ACTIVE → SUSPENDED, SUSPENDED → ACTIVE, ACTIVE → OFFBOARDING, SUSPENDED → OFFBOARDING, OFFBOARDING → INACTIVE. The server refuses every other transition with 422. The form "Buat Karyawan" creates an employee in PRE_ONBOARDING when the join date is in the future, and in ACTIVE when the join date is today or earlier. A daily job moves a PRE_ONBOARDING employee to ACTIVE on its join date. Before that date HR may move it to CANCELLED. DRAFT is for the import (#18) and the lifecycle (#49). | Issue #12; Q4; Q-C (user, 2026-12-22) | service (atomic conditional update) | implemented |
| BR6 | Each transition needs a reason from the reference list `status_change_reason` and writes one status history row (from, to, reason, actor, time, optional note). The history is append-only. A deactivated reason cannot be chosen. | Issue #12; Q4 | service | implemented |
| BR7 | INACTIVE and CANCELLED are final. A final employee is read-only. The API has no delete for an employee. A mistaken record that is already ACTIVE ends as INACTIVE; one still in PRE_ONBOARDING ends as CANCELLED. Rehire is a non-goal. | Q4; D11 | service | implemented |
| BR8 | One create function makes the employee, the user profile, the account, the account company access list, and the first primary assignment in one transaction. If one step fails, nothing is saved. The form and a later import call this function. A repeated submit with the same `idempotency_key` makes one employee. | Design batch 1 (user, 2026-12-22); S11; the import reason of the user (2026-12-22) | service (`db.InTx`) | implemented |
| BR9 | The create function always needs: company, full name, join date, login email, division, position, location, employee type, and work arrangement. It also needs each field that a Settings parameter lists as required (seed: birth date, personal phone, and personal email; start bundle, user, 2026-12-22). A transition to ACTIVE needs the same required fields; a missing field answers 422 with the field names. An edit may not clear an always-required field or a field that `employee.required_fields` lists: the reply is 422 `VALIDATION_ERROR` and names the field. | Issue #12 (minimum data); Q8 re-checked (design batch 2) | service | implemented |
| BR10 | A new account is ACTIVE when its employee is created ACTIVE, and PENDING when its employee is created PRE_ONBOARDING (a login is refused until the account is ACTIVE; ASSUMPTION A5). Its password is the one default password from the process configuration. The account has the flag "must change password". The login email is unique; a taken email answers 409. | Design batch 2 (user, 2026-12-22); accepted risk R1 | service + config | implemented |
| BR11 | The default password is never stored in the database or logs, and no API returns it. The account stores only the argon2id hash. The process refuses to start when the value is empty or fails any rule of the password policy that `PATCH /api/app/me/password` applies to a new password (length, character classes, and every other rule), so the first-login change is always possible. The check calls the same policy function as the change-password endpoint. | S03, S25; design batch 2 | config load | implemented |
| BR12 | The account follows the employment state: SUSPENDED, OFFBOARDING, and INACTIVE suspend the account and revoke its sessions. A move to ACTIVE (from PRE_ONBOARDING or SUSPENDED) sets the account ACTIVE with no password input. CANCELLED deletes the account of an employee that was never ACTIVE. The state change and the account change commit together. | Design batch 2 (user, 2026-12-22); S25 | service (`db.InTx`) | implemented |
| BR13 | An account that belongs to an employee cannot get a new Jabatan, a new status, or a delete from the User menu. Those requests answer 409. A password reset stays allowed. | Design batch 2; Q-B | service (user module) | implemented |
| BR14 | A read or write of an employee outside the company access list of the actor answers 404, and a list leaves the row out. An act-as session uses the list of its target. | ADR 0035 decisions 4, 5; Q9 | service | implemented |
| BR15 | The account of a new employee gets a company access list that holds the company of the employee, and nothing else. | ASSUMPTION A2 (accepted by user, 2026-12-22) | service | implemented |
| BR16 | An actor cannot change the state of the employee that owns the actor's own account. | Issue #14 (no self-approval); Q9 | service | implemented |
| BR17 | Every mutation writes one activity log line in the same transaction. The line holds the employee number and id, the action, and the changed field names. It holds no value of a personal field and no email. | S02; Q1 | service | implemented |
| BR18 | The Settings scope level `employee` works: a version can target one employee, the reader resolves the employee level first, and the impact preview counts employees for company, location, employee type, and employee scopes. | Q11; `docs/modules/settings/data.md:87` | service + DB | implemented |
| BR19 | The number format, the required field list, and the status change reasons are not in code. The first two are parameters in the Settings catalog, the third is a reference list. The default password is process configuration, not a Settings value (user, design batch 2). The code holds only the state table of BR5 and the invariants. | User decision "no hardcode"; issue #12 | catalog seed | implemented |
| BR20 | The record holds only: full name, preferred name, birth date, gender, personal phone, personal email, join date, and the fields of BR1–BR5. The personal email is a contact field; it is not the login. The login email is the account email. It holds no national ID number, bank, tax, health, or salary field. | Q2; UU 27/2022 Pasal 4 | form + DB | implemented |
| BR21 | An edit of personal fields is allowed in every state except the final states. | Q2; BR7 | service | implemented |
| BR22 | A list of employees filters by company, state, division, location, and a search of name or number. The list is paged with the filters in the URL. | Q13 (user) | service | implemented |
| BR23 | While an account has the flag "must change password", every `/api/app/*` route answers 403 `PASSWORD_CHANGE_REQUIRED`, except: change own password, read own profile (`GET /api/app/me`), read own permissions (`GET /api/auth/me`), refresh, and logout (the last three are outside `/api/app` and never pass `RequireActive`). The list is in `api.md` → Allowlist. A successful change of the password clears the flag, revokes the other sessions of the account, and writes one activity log line "password changed at first login". The web app redirects the session to the change-password screen. | Design batch 2 (user: first-login change; orchestrator: mitigations); OWASP ASVS V6 | middleware + `me` | implemented |

## Accepted risks

| ID | Risk | Reason for the choice | Mitigation | Decided |
|---|---|---|---|---|
| R1 | One default password for every new account. Anyone who knows it can log in to an account before its owner changes the password. | The user chose it knowingly. Employees and their accounts will also be created by import (#18), and the import file has no password column, so each imported account gets the same default password. | The flag "must change password" limits a login to the password change (BR23 and AB10). The value is process configuration, never returned by an API, never logged; only the hash is stored. The first-login change is logged. HR tells the employee to log in at once. | user, 2026-12-22 |

## Acceptance criteria

| ID | Rule | Given / when / then | Screen | Covered by |
|---|---|---|---|---|
| AC1 | BR1 | Given employee E with account A, when A is suspended by a state change, then E still exists with its number, and E has one account. | `/employee/$id` | service test |
| AC2 | BR1 | Given account A belongs to employee E, when a second create tries to use the email of A, then the reply is 409 and no employee is made. | `/employee/new` | service test |
| AC3 | BR2, BR3 | Given a create request that holds `employee_number` or `id`, then the reply is 422 and no row is written. A PATCH with `employee_number` answers 422. | - | contract test |
| AC4 | BR3 | Given company code "MDL", width 4, and last sequence 41 of MDL, when HR creates an employee with join date 2026-12-22, then the number is `MDL202612220042`. Given company "FLB" has no employee yet, when HR creates an employee of FLB with join date 2026-12-22, then the number is `FLB202612220001` and the counter of MDL does not change. | `/employee/new` | service test |
| AC5 | BR3 | Given two parallel creates in one company, then the two numbers are different and the sequence parts are consecutive, and each employee has one number. | - | service test (parallel) |
| AC6 | BR4 | Given employee E of company A, when a client sends a different company in an update, then the reply is 422 and the company is unchanged. | - | service test |
| AC7 | BR5 | Given employee E in DRAFT (inserted by a test fixture), when an actor with `employee:status:change` moves E to ACTIVE, then the reply is 422 and the state is DRAFT. | `/employee/$id` | service test |
| AC8 | BR5 | Given employee E in ACTIVE, when two actors move E to SUSPENDED and to OFFBOARDING at the same time, then one request succeeds and the other answers 409, and the history has one row. | - | service test (parallel) |
| AC9 | BR6 | Given employee E in ACTIVE, when HR moves E to SUSPENDED with an active reason, then E is SUSPENDED and one history row exists. With a deactivated reason the reply is 422. | `/employee/$id` | service test |
| AC10 | BR7 | Given E is INACTIVE, when HR edits the name, then the reply is 409 and nothing changes. | `/employee/$id` | service test |
| AC11 | BR8 | Given a valid form, when HR submits it, then one employee, one profile, one account (with Jabatan), one company access row, and one primary assignment exist. | `/employee/new` | service test |
| AC12 | BR8 | Given the assignment write fails (for example no Jabatan for the division and position), when HR submits, then no employee, account, or profile is saved. | `/employee/new` | service test |
| AC13 | BR8 | Given a create request replayed with the same `idempotency_key`, then one employee exists and the second reply is the same employee. With another payload and the same key the reply is 409. | `/employee/new` | service test |
| AC14 | BR9 | Given required fields birth date and personal phone, when HR submits without birth date, then the reply is 422 and the body lists "birth date". | `/employee/new` | service test |
| AC15 | BR9 | Given E in PRE_ONBOARDING with no personal phone, when HR moves E to ACTIVE, then the reply is 422 and lists "personal phone". After the phone is added, the move succeeds. | `/employee/$id` | service test |
| AC16 | BR10 | Given a create with a join date of today, then the employee is ACTIVE, the account is ACTIVE, the flag "must change password" is true, and a login with the default password succeeds. | - | service test |
| AC39 | BR5, BR10 | Given a create with a join date in the future (2027-02-01, today 2026-12-22), then the employee is PRE_ONBOARDING, its account is PENDING, and a login with the default password answers 401 (the same reply as a wrong password; `apps/api/internal/modules/auth/service.go:222`). | `/employee/new` | service test (fixed clock) |
| AC40 | BR5, BR12 | Given the employee of AC39, when the daily job runs on 2027-01-31, then it is still PRE_ONBOARDING. When it runs on 2027-02-01, the employee is ACTIVE, the account is ACTIVE, one status history row exists, and a second run changes nothing. | - | job test (fixed clock) |
| AC17 | BR10 | Given a taken email, when HR submits, then the reply is 409. | `/employee/new` | service test |
| AC18 | BR11 | Given the default password is empty, has fewer than the minimum characters, or fails any other rule of the password policy (for example it lacks a required character class), when the API starts, then it refuses to start and names the variable. No response of any endpoint holds the default password. | - | config test |
| AC19 | BR12 | Given employee E in ACTIVE with an open session, when E moves to SUSPENDED, then the account is SUSPENDED and its refresh tokens are revoked. | `/employee/$id` | service test |
| AC20 | BR12 | Given E in SUSPENDED, when E moves back to ACTIVE, then the account is ACTIVE again with the same password hash. | `/employee/$id` | service test |
| AC21 | BR12 | Given E in OFFBOARDING, when E moves to INACTIVE, then the account stays SUSPENDED. | - | service test |
| AC22 | BR12 | Given E in PRE_ONBOARDING (never ACTIVE), when E moves to CANCELLED, then E is CANCELLED and its account no longer exists. | `/employee/$id` | service test |
| AC23 | BR13 | Given the account of employee E, when an administrator calls the User menu endpoints for role, status, or delete on it, then each reply is 409. A password reset succeeds. | `/users` | service test |
| AC24 | BR14 | Given actor G with company X only and employee E of company Y, when G reads, edits, or changes the state of E, then each reply is 404; the list of G leaves E out. | `/employee` | service test |
| AC25 | BR14 | Given actor H with the all-companies key, when H lists employees, then the list holds employees of every company, also of a company created after the grant. | `/employee` | service test |
| AC26 | BR15 | Given employee E of company X, then the access list of its account holds X only. | - | service test |
| AC27 | BR16 | Given account A owns employee E, when A (with `employee:status:change`) moves E to SUSPENDED, then the reply is 403 and E is unchanged. | `/employee/$id` | service test |
| AC28 | BR17 | Given HR edits the birth date of E, then the activity log line names the number, the id, and the field name "birth date", and holds neither the date nor the email. | - | service test |
| AC29 | BR18 | Given employee E, when a maker submits a Settings value at the scope employee E, then the version is saved and the reader returns it for E first. A value for another employee does not apply to E. | `/system-settings/parameters/$key/versions/new` | service test |
| AC30 | BR18 | Given 3 employees at location L, when a maker previews a value for L, then the preview shows 3. | `/system-settings/parameters/$key/versions/new` | service test |
| AC31 | BR19 | Given the code reads the key `employee.number.format` and the catalog seed lacks it, when the archtest runs, then it fails and names the key. | - | archtest |
| AC32 | BR20 | Given a create request that holds `nik` or `bank_account`, then the reply is 422 and no row is written. | - | contract test |
| AC33 | BR21 | Given E in ACTIVE, when HR edits the preferred name, then the edit is saved. | `/employee/$id` | service test |
| AC34 | BR22 | Given employees in two companies and states, when HR filters company X and state ACTIVE and searches "MDL202612220042", then the list holds the matching employee only, and the URL holds the filters. | `/employee` | service test + UI test |
| AC35 | BR5, BR6 | Given an actor with `employee:manage` but without `employee:status:change`, when the actor changes a state, then the reply is 403. | - | service test |
| AC36 | BR23 | Given an account with the flag, when it logs in with the default password and calls the employee list, then the reply is 403 `PASSWORD_CHANGE_REQUIRED`. Calls to change password, own profile, and logout succeed. AC41 and AC42 cover the rest of the allowlist and the mutation routes. | `/me/change-password` | service test |
| AC37 | BR23 | Given the same account, when it changes the password to a new valid password, then the flag is false, other sessions are revoked, one activity log line exists, and the employee list answers 200 (when the account holds the key). | `/me/change-password` | service test |
| AC38 | BR23 | Given an account with the flag, when it sends a wrong new password (the same as the default password, or below the policy), then the reply is 422 and the flag stays true. | `/me/change-password` | service test |
| AC41 | BR23 | Given an account with the flag that also holds `employee:manage`, when it sends each of: `POST /api/app/employee/employees`, `POST /api/app/employee/employees/{id}/status`, `PATCH /api/app/users/{id}/status`, and `POST /api/app/me/addresses`, then every reply is 403 `PASSWORD_CHANGE_REQUIRED` and nothing changes. | - | service test (table-driven over every route) |
| AC42 | BR23 | Given the same account, when it calls each route of the allowlist (`PATCH /api/app/me/password`, `GET /api/app/me`, `GET /api/auth/me`, `POST /api/auth/refresh`, `POST /api/auth/logout`), then none answers `PASSWORD_CHANGE_REQUIRED`. The allowlist is one list in `api.md`; an archtest fails when a route outside the list lacks the guard. | - | service test + archtest |
| AC43 | BR8 | Given a create with key K that is still running, when a second request with K and the same payload arrives, then it waits for the first and replays its committed result (same status and body). When the first fails, no key row remains and the second runs as a new request. | `/employee/new` | service test (parallel) |
| AC44 | BR3 | Given width 4 and the last sequence 9999 of company MDL, when HR creates an employee of MDL, then the reply is 422 `EMPLOYEE_NUMBER_EXHAUSTED`, no row is saved, and the counter stays at 9999. After HR sets the width to 5, the next create of MDL gets sequence `10000`. | `/employee/new` | service test |
| AC45 | BR3 | Given employee E with number `MDL202612220042`, when the company code of E's company changes to "MDX", then E keeps `MDL202612220042`, and a new employee of that company gets a number that starts with `MDX`. | - | service test |

QA scope: black box AC1–AC45 (two companies, an HR operator, a state owner, an administrator, a clock); white box BR1–BR23. `feature-plan` copies this line into `Execution Context`.

## Abuse cases

| ID | Case | Attack | Expected result | Rule | Test | Status |
|---|---|---|---|---|---|---|
| AB1 | Cross-company read | HR of company X requests an employee id of company Y | 404; not in the list | BR14 | AC24 | implemented |
| AB2 | Double submit | The same create sent twice or in parallel | One employee; the second reply is the same employee | BR8 | AC13 | implemented |
| AB3 | State race | Two parallel transitions from the same state | One success; the history has one row | BR5 | AC8 | implemented |
| AB4 | Self-approval of state | A holder changes the state of the employee that owns its own account | 403 | BR16 | AC27 | implemented |
| AB5 | Privilege escalation through the form | HR chooses a division and position whose Jabatan holds keys that HR lacks, or a system Jabatan | 403; nothing saved | BR8, BR13 of `organization` | AC12 of `organization` | implemented |
| AB6 | Mass assignment | The body carries `id`, `employee_number`, `account_id`, `company_id` on update, `status`, or a sensitive field | 422 | BR3, BR4, BR20 | AC3, AC6, AC32 | implemented |
| AB7 | Number tamper | A client sets or changes the employee number | No field and no endpoint; 422 | BR3 | AC3 | implemented |
| AB8 | Log leak | A personal value or the email reaches the activity log line | The line holds the field names only | BR17 | AC28 | implemented |
| AB9 | Number enumeration | A user guesses numbers to read employees of other companies | 404 for out-of-scope numbers, same reply as for a number that does not exist | BR14 | AC24 | implemented |
| AB10 | Default password abuse | Someone logs in to a new account with the default password and uses the API | The session can only change the password; every other route answers 403 `PASSWORD_CHANGE_REQUIRED` | BR10, BR23 | AC36, AC37 | implemented |
| AB11 | Manual bypass in the User menu | An administrator changes the role, status, or deletes an employee account in the User menu | 409 | BR13 | AC23 | implemented |
| AB13 | Number collision or overflow | Two creates race on one company counter, or the sequence passes the width | Different numbers; 422 `EMPLOYEE_NUMBER_EXHAUSTED` on overflow; nothing saved | BR3 | AC5, AC44 | implemented |
| AB12 | Partial create | A failure after the account insert leaves an account without an employee | The create is one transaction; nothing is saved | BR8 | AC12 | implemented |

## SOP decisions

| Rule | Decision | Reason |
|---|---|---|
| D11 | No hard delete of an employee. A never-active employee that is CANCELLED loses its account (hard delete of the account row). | Records stay for audit (BR7, BR12) |
| D12 | State change is an atomic conditional update on the current state, in the same transaction as the account change | Two parallel changes must not both win (BR5, BR12) |
| S09 | Scope by the company access list; 404 outside | ADR 0035 |
| S11 | `idempotency_key` on the create | A double submit makes one employee (BR8) |
| S14 | State change has its own key (`employee:status:change`), a required reason, and a status history row. The number is not editable, so it needs no key | S14 text; Q7 reopened |
| S17 | The status history is a domain history table: no update and no delete path | S17 |
| S25 | Credentials: the default password is configuration, only the argon2id hash is stored, sessions are revoked on a state change, and the flag limits a new session | Accepted risk R1 |

## Coverage

| # | Category | Status | Source |
|---|---|---|---|
| C1 | Problem and outcome | Clear | Problem and impact; issue #12; design batch 1 and 2 |
| C2 | Actors, permissions, scope | Clear | Q9; ADR 0035; BR14, BR16 |
| C3 | Scope and non-goals | Clear | Q2, Q4, Q7, Q10; Problem and impact |
| C4 | Rules and examples | Clear | BR1–BR23 with AC1–AC45 |
| C5 | Data, lifecycle, delete strategy | Clear | Q3, Q7; BR1–BR3, BR7; D11 |
| C6 | States and transitions | Clear | Q4; BR5–BR7, BR12 |
| C7 | UX flow and list mode | Clear | Q13 (user): list paged, histories in full; screens in `ui.md` |
| C8 | Edge, failure, abuse | Clear | AB1–AB12 |
| C9 | Integrations and background work | Clear | One daily River job `employee-start` (BR5); the Jabatan job is in `organization` (BR12 there); failure: retry, idempotent |
| C10 | Non-functional, privacy, compliance | Clear | Q1, Q2; BR11, BR17, BR20; accepted risk R1; UU 27/2022 |
| C11 | Impact on modules and contract | Clear | Codebase findings → Affected |
| C12 | Terminology | Clear | New terms (Karyawan, Nomor karyawan, Status kerja, Mode kerja) go to `docs/product-context.md` in a plan task |
| C13 | Completion signal | Clear | AC1–AC45 |

## Clarifications

### Session 2026-12-22

- Q1 → A: the job continues. Employee activity log lines hold the number and id, never a personal value (user: default).
- Q2 → A: identity and basic contact only. NIK, bank, tax, health, and salary wait for `data-protection` and `payroll` (user: default). The personal email is not stored; the login email is the account email (design batch 1).
- Q3 → A (reopened): the account is created with the employee, one per employee, in one transaction. `users` holds the profile row of that account. System administrator accounts without an employee stay in the User menu (user, 2026-12-22, design batch 1).
- Q4 → A: seven states with the BR5 table; reasons from `status_change_reason`; INACTIVE and CANCELLED final; no hard delete (user: default).
- Q7 → A (reopened): the number is always generated from the Settings format and never editable. No manual number, no correction, no history. Old-system numbers are dropped (user, 2026-12-22, design batch 1).
- Q8 → A (re-checked): the activation gate for a new account is gone, because the account is ACTIVE at creation. The minimum data is required by the create form and by the move to ACTIVE (BR9) (user, 2026-12-22, design batch 2).
- Q9 → A: keys `employee:read`, `employee:manage`, `employee:status:change`; out-of-scope rows 404; no self state change (orchestrator on user delegation). The fourth key of design question 1 is dropped.
- Q10 → A: the company sticks to the employee (orchestrator on user delegation).
- Q11 → A: this job enables the `employee` scope and the impact counts in Settings (orchestrator on user delegation).
- Q12 → A (reopened): the state controls the account (BR12), and the primary assignment controls the Jabatan (see `organization` BR12). The warning of the old BR19 is dropped (user, 2026-12-22, design batch 2).
- Q13 → A: the employee list is paged with filters in the URL; histories inside the detail show in full (user, 2026-12-22).
- Q-A (password) → A: ACTIVE account, one default password from configuration, flag "must change password"; accepted risk R1; reason: the import (#18) has no password column and each imported account gets the same default password (user, 2026-12-22, design batch 2 and message).
- Q-B (shared code) → A: move the account security rules (`assertRoleAssignable`, the grant lock, the session lock and revoke, account create) from `user` to one shared package that `user` and `employee` call. The create function serves the form and a later import. The minimum data check stays in `employee` (user delegated to the orchestrator, 2026-12-22).
- Q-D (state and account) → A: option 1 (BR12) (user, 2026-12-22, design batch 2).
- ASSUMPTION A1: employee mutations log number and id only. Until the company scope exists in `activity-log`, a log reader of another company sees those lines → the PRD row "Company access scope" lands before a production release; the start bundle shows it.
- ASSUMPTION A2: the company access list of a new account is its employee company only (accepted by user, 2026-12-22).
- Start bundle decisions (user, 2026-12-22), replacing ASSUMPTION A3:
  - Number format: company code, join date `YYYYMMDD`, and a 4-digit sequence, no separator (example `MDL202612220001`). The company code is the `code` of the company in the Settings master data; HR fills it. The repo holds no company name or code. The date is the join date of the create request. The user chose the join date after the personal-data warning that the birth date would be personal data in an identifier.
  - The sequence counts per company. The width (seed 4) is a Settings parameter. The number stays unique because the company code differs.
  - The required-field seed (`employee.required_fields`) is birth date, personal phone (mobile number), and personal email, plus the always-required fields of BR9.
  - Unchanged: the number is generated, never editable, has no history, and the old number is not stored. A company code change does not change an existing number.
  - Consequence for BR20: the record gains the field "personal email" (separate from the login email), because the required-field seed names it.
- ASSUMPTION A4: the default password must pass the whole password policy of the change-password route, not only its length (design review r1, BR11); the start check calls the same policy function → `api.md` states the policy. [Guessing]
- Q-C (initial state) → A (user, 2026-12-22): the form creates the employee in PRE_ONBOARDING when the join date is in the future, and in ACTIVE when it is today or earlier. A daily job moves PRE_ONBOARDING to ACTIVE on the join date. Before then HR may cancel it, and CANCELLED removes the never-active account.
- ASSUMPTION A5: the account of a PRE_ONBOARDING employee is PENDING (never activated; the existing login refuses a non-ACTIVE account), and it becomes ACTIVE with the employee. An ACTIVE employee that was entered by mistake ends as INACTIVE → the report shows it. [Guessing]
- ASSUMPTION A6: no endpoint changes the login email in this job → a change goes to a later job.
- ASSUMPTION A7 (design review r1): the gender values are MALE and FEMALE only, the minimum the record needs (BR20). The enum is closed in the contract; a new value is a later contract change → HR can ask for more. [Guessing]

## Ready

Ready: 2026-12-22, user (second Ready after design batch 1 and 2, with the correction of the initial state, Q-C). 23 rules, 45 examples (AC41–AC43 added by DESIGN review r1; AC44–AC45 and the BR3 format added by the start bundle, user, 2026-12-22), 6 ASSUMPTION (A3 replaced by decisions), 1 accepted risk. The first Ready of 2026-12-22 is replaced.

SA hand-off: the module has screens; `ui.md` is written in the same design commit. Open items for `ARC` are in `flow.md` and `data.md`.

## Open questions

None.

## Open items (known gaps, status `not implemented`)

These gaps exist in the built code. No task covers them yet.

| Gap | Module | Status |
|---|---|---|
| The 90-day hard delete of `employee_create_requests` has no task (`data.md` → Delete strategy). The same gap holds for `contract_expiry_notices` and `organization_requests` of `organization` | `employee`, `organization` | not implemented |
