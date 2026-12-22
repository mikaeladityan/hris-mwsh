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
| Sensitive data reader (r2, planned) | Reveal the NIK and the addresses of one employee (one activity line per reveal); with `employee:manage` also edit them | `employee:sensitive:read` (view; depends on `employee:read`) | Same as the viewer | planned |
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
| BR3 | The server generates the employee number in this format, with no separator: company code, join date `YYYYMMDD`, and a sequence of 4 digits (example `MDL202612220001`). The company code is the `code` of the employee company in the Settings master data. The join date is the join date of the create request. The sequence counts per company, so `MDL…0001` and `FLB…0001` can both exist. The number stays unique because the company code differs. The digit width (seed 4) is the Settings parameter `employee.number.format`, so HR can widen it. When the sequence of a company passes the width (9999 at width 4), the create answers 422 `EMPLOYEE_NUMBER_EXHAUSTED` and HR widens the width in Settings. No request field sets the number, no endpoint changes it, and it has no history. A later change of the company code does not change an existing number (the company of an employee never changes, BR4). An employee from the old system gets a new number; the old number is not stored. **[r2 changed, planned]** For the form and the API this stays true. The import takes the number of the old system from the file when a row has one, and generates one only for an empty cell (BR42). | Q7 reopened (user, 2026-12-22, design batch 1); start bundle (user, 2026-12-22) | service + DB unique | implemented |
| BR4 | The company of an employee is chosen at creation and never changes. A transfer between companies is a non-goal. | Q10 | service | implemented |
| BR5 | The employment states are DRAFT, PRE_ONBOARDING, ACTIVE, SUSPENDED, OFFBOARDING, INACTIVE, CANCELLED. Only these transitions are allowed: DRAFT → PRE_ONBOARDING, DRAFT → CANCELLED, PRE_ONBOARDING → ACTIVE, PRE_ONBOARDING → CANCELLED, ACTIVE → SUSPENDED, SUSPENDED → ACTIVE, ACTIVE → OFFBOARDING, SUSPENDED → OFFBOARDING, OFFBOARDING → INACTIVE. The server refuses every other transition with 422. The form "Buat Karyawan" creates an employee in PRE_ONBOARDING when the join date is in the future, and in ACTIVE when the join date is today or earlier. A daily job moves a PRE_ONBOARDING employee to ACTIVE on its join date. Before that date HR may move it to CANCELLED. DRAFT is for the import (#18) and the lifecycle (#49). **[r2 changed, planned]** One more transition, used only by the import for a row with a Resign Date: DRAFT → INACTIVE (BR46). | Issue #12; Q4; Q-C (user, 2026-12-22) | service (atomic conditional update) | implemented |
| BR6 | Each transition needs a reason from the reference list `status_change_reason` and writes one status history row (from, to, reason, actor, time, optional note). The history is append-only. A deactivated reason cannot be chosen. | Issue #12; Q4 | service | implemented |
| BR7 | INACTIVE and CANCELLED are final. A final employee is read-only. The API has no delete for an employee. A mistaken record that is already ACTIVE ends as INACTIVE; one still in PRE_ONBOARDING ends as CANCELLED. Rehire is a non-goal. | Q4; D11 | service | implemented |
| BR8 | One create function makes the employee, the user profile, the account, the account company access list, and the first primary assignment in one transaction. If one step fails, nothing is saved. The form and a later import call this function. A repeated submit with the same `idempotency_key` makes one employee. | Design batch 1 (user, 2026-12-22); S11; the import reason of the user (2026-12-22) | service (`db.InTx`) | implemented |
| BR9 | The create function always needs: company, full name, join date, **[r2 changed, planned: the login email is no longer required, BR43]**, division, position, location, employee type, and work arrangement. It also needs each field that a Settings parameter lists as required (seed: birth date, personal phone, and personal email; start bundle, user, 2026-12-22). A transition to ACTIVE needs the same required fields; a missing field answers 422 with the field names. An edit may not clear an always-required field or a field that `employee.required_fields` lists: the reply is 422 `VALIDATION_ERROR` and names the field. | Issue #12 (minimum data); Q8 re-checked (design batch 2) | service | implemented |
| BR10 | A new account is ACTIVE when its employee is created ACTIVE, and PENDING when its employee is created PRE_ONBOARDING (a login is refused until the account is ACTIVE; ASSUMPTION A5). Its password is the one default password from the process configuration. The account has the flag "must change password". The login email is unique; a taken email answers 409. **[r2 changed, planned]** Without an email the account gets the placeholder of BR43, and the check runs only for a real email. A row of the import with a Resign Date gets an account SUSPENDED (BR46). | Design batch 2 (user, 2026-12-22); accepted risk R1 | service + config | implemented |
| BR11 | The default password is never stored in the database or logs, and no API returns it. The account stores only the argon2id hash. The process refuses to start when the value is empty or fails any rule of the password policy that `PATCH /api/app/me/password` applies to a new password (length, character classes, and every other rule), so the first-login change is always possible. The check calls the same policy function as the change-password endpoint. | S03, S25; design batch 2 | config load | implemented |
| BR12 | The account follows the employment state: SUSPENDED, OFFBOARDING, and INACTIVE suspend the account and revoke its sessions. A move to ACTIVE (from PRE_ONBOARDING or SUSPENDED) sets the account ACTIVE with no password input. CANCELLED deletes the account of an employee that was never ACTIVE. The state change and the account change commit together. | Design batch 2 (user, 2026-12-22); S25 | service (`db.InTx`) | implemented |
| BR13 | An account that belongs to an employee cannot get a new Jabatan, a new status, or a delete from the User menu. Those requests answer 409. A password reset stays allowed. | Design batch 2; Q-B | service (user module) | implemented |
| BR14 | A read or write of an employee outside the company access list of the actor answers 404, and a list leaves the row out. An act-as session uses the list of its target. | ADR 0035 decisions 4, 5; Q9 | service | implemented |
| BR15 | The account of a new employee gets a company access list that holds the company of the employee, and nothing else. | ASSUMPTION A2 (accepted by user, 2026-12-22) | service | implemented |
| BR16 | An actor cannot change the state of the employee that owns the actor's own account. | Issue #14 (no self-approval); Q9 | service | implemented |
| BR17 | Every mutation writes one activity log line in the same transaction. The line holds the employee number and id, the action, and the changed field names. It holds no value of a personal field and no email. | S02; Q1 | service | implemented |
| BR18 | The Settings scope level `employee` works: a version can target one employee, the reader resolves the employee level first, and the impact preview counts employees for company, location, employee type, and employee scopes. | Q11; `docs/modules/settings/data.md:87` | service + DB | implemented |
| BR19 | The number format, the required field list, and the status change reasons are not in code. The first two are parameters in the Settings catalog, the third is a reference list. The default password is process configuration, not a Settings value (user, design batch 2). The code holds only the state table of BR5 and the invariants. | User decision "no hardcode"; issue #12 | catalog seed | implemented |
| BR20 | The record holds only: full name, preferred name, birth date, gender, personal phone, personal email, join date, and the fields of BR1–BR5. The personal email is a contact field; it is not the login. The login email is the account email. It holds no national ID number, bank, tax, health, or salary field. **[r2 changed, planned]** The national ID number (NIK) is now a field, with the protection of BR44, and the record gets the personal fields of BR49. Bank, tax, BPJS, and salary stay out; the blood type is a personal field (BR44 notes it as health-related). | Q2; UU 27/2022 Pasal 4 | form + DB | implemented |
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

## Import delta (job `employee-import`, discovery 2026-12-22)

Status: designed in draft (discovery Ready 2026-12-22, see `### Import Ready`; design docs written 2026-12-22, DESIGN review open; see `### Import: design`). **Revision r2 (2026-12-23, user decisions after a legacy review) is written and waits for the user: the build of the pipeline is paused, and the Ready of r2 is not given (see `### Import revision r2`).** The rows above stay as built, except the rows that r2 changes (BR5, BR9, BR10, BR20: marked "changed r2" in their own row below the table in `### Import revision r2`). The new rows continue the numbering: BR24–BR41 (r1) and BR42–BR52 (r2), AC46–AC84 (r1) and AC85–AC119 (r2), AB14–AB24 (r1) and AB25–AB31 (r2). Design scope `product`, tier Full, input issue #18, neighbor issue #16.

Marking: a rule or example that r2 changes starts its text with **[r2 changed]**; a new r2 row starts with **[r2 new]**; a point that waits for a user answer carries **[OPEN Qn]** (list: `## Open questions`). The reference for the business rules of r2 is the legacy HRIS documents (`PRD.md` §3.2, §16–§18; the owner named them as the reference, user, 2026-12-23).

### Import: problem and impact

- Problem: HR creates employees one by one in the form "Buat Karyawan". A deployment with hundreds of employees has no safe bulk path. A direct bulk insert has no staged preview, no approval step, and no duplicate guard.
- Who has it: HR operators of each company (upload), HR managers (approve).
- Outcome: HR uploads one CSV file. The server stages and validates it, shows a preview with row errors, and a holder of the approve key approves it. A background job then creates every employee with the same create function as the form (BR8), all or nothing.
- Success signal: the same file uploaded twice creates no duplicate employee; one invalid row stops the publish and saves nothing; only an account with the approve key can approve, and every step is in the activity log; a new account that keeps the default password is disabled after the set period.
- Non-goals: update of an existing employee by import; XLSX; import of assignments, contracts, or history (the first assignment comes from the row); a password column; a number column (the Talenta NIP is a separate column, BR42); import of salary, bank, tax, or BPJS data (the Talenta columns are read and discarded, BR45) **[r2 changed: the national ID (NIK) is now imported, BR44]**; account activation by one-time code (issue #16, PRD row `auth`); undo of a published batch (HR uses the state machine, BR5); export that round-trips into the import.
- Affected modules and data: `employee` (new batch tables, routes, job, the create function gets a variant that runs inside a caller transaction); `settings` (three parameters, two reference reads); `auth` and `me` (the auto-disable touches `accounts.must_change_password`); `notification` (a message to HR); `rbac` (new keys); `activity-log` (new lines); `apps/web` (import wizard, template download, reactivate action).
- Dependencies on parallel jobs (named only, not designed here): `feature/company-access-scope` (user, rbac, activity-log) — the activity lines of this job hold counts and ids only, so a log reader of another company is not a leak (ASSUMPTION A1 above still applies); `feature/calendar-privacy` — none.

### Import: codebase findings

Exists:
- The create function: `Service.Create` opens its own transaction and calls `createRecords(ctx, tx, q, user, in, fullName, passwordHash)`, which already takes a transaction (`apps/api/internal/modules/employee/create.go:41-99`, `:102-111`). The import can call `createRecords` once per row inside one transaction. The actor comes from `requestUser(ctx)` (`create.go:42`).
- The default password is read once and hashed before the transaction (`create.go:55-59`); `accounts.must_change_password` exists (`apps/api/migrations/00006_employee.sql:15`).
- River: a periodic job with a fixed id, unique by state, three attempts (`apps/api/internal/modules/employee/jobs.go:15-45`, schedule 00:05 WIB `:62-78`); job kinds in `apps/api/internal/platform/jobs/jobs.go`. The worker registers jobs in `apps/api/cmd/worker/jobs.go`.
- Create request fields: company, division, position, location, employee type, work arrangement, join date, full name, login email, optional preferred name, gender, birth date, phone, personal email, manager (`apps/api/internal/contract/api.gen.go:2784-2819`). The request holds UUIDs; a CSV cannot hold UUIDs for HR, so the import maps codes or names to ids (BR26).
- Settings parameters `employee.number.format` and `employee.required_fields` (`apps/api/internal/platform/hrsettings/hrsettings.go:21-23`). Master data and reference lists give company code, location, employee type, and work arrangement (`docs/modules/settings/README.md`).
- Notifications and Web Push exist (`docs/modules/notification/`); the Settings workflow engine exists but its list of processes comes from seeds (`docs/modules/settings/README.md` BR2, Q13).
- Permission keys of this module: `employee:read`, `employee:manage`, `employee:status:change` (`packages/contract/permissions.yaml:22-38`).
- Allowlist of routes while the flag is true (`api.md` → Allowlist): an account with the flag cannot call any import route (BR23).

Not found:
- No import code in HRIS. The skill `import-pipeline` is a pattern with no implementation; it assumes a Redis preview cache and CSV only. Its result retention (J10) and cache store are open choices (`references/reference-implementations.md` → Choices).
- No column in `accounts` that records since when an account is ACTIVE with the flag, and none that marks an account as disabled by the password rule. A design task adds them.
- No endpoint or screen that reactivates an account without an employee state change.
- Development data: not read (worker, no approved `psql` prompt). The count of active holders of `employee:manage` per company is unknown (L552): the notification recipients of BR38 are counted at design time.

Practice (accessed 2026-12-22):
- Practice: CSV cells that start with `=`, `+`, `-`, `@`, tab, or carriage return can run as a formula when someone opens a file in a spreadsheet. A system rejects or neutralizes them. Source: OWASP, CSV Injection, <https://owasp.org/www-community/attacks/CSV_Injection>; CWE-1236 [Likely] (mitigation text not read in full; a secondary source gave the character list).
- Practice: stage first, validate, show errors per row, then publish in one transaction; do not write rows during the upload. Source: the repo skill `import-pipeline` §0 (preview → execute → status) and issue #18 scope [Certain for the repo rule; external ERP practice not sourced in this session].
- Practice: a default credential is forced to change at first use; a limit on its lifetime is good hygiene but the standard gives no number. Source: OWASP ASVS 5.0 V6, CWE-1392 (see Codebase findings above). NIST SP 800-63B-4, <https://pages.nist.gov/800-63-4/sp800-63b> was searched; the search result did not show an initial-password lifetime The period of 30 days is a user decision (Q5, 2026-12-22).
- Practice: the deployment analysis asks for separation of duties on attendance corrections (`input-analisis.md`, section VII). For the import the user decided that approval follows RBAC only: the uploader may approve when its account holds the approve key (Q3, 2026-12-22). The activity log is the trail. Risk: one person can upload and approve alone; the approve key grant is the control.

Recommendation: a staging table in Postgres (an approval can wait days, so a Redis TTL cache does not fit); one River job that calls `createRecords` for every row in one transaction; two permission keys; one column list in the contract that serves the validator and the template.

### Import: challenge (weak points)

1. Issue #18 says "an import does not activate accounts automatically". The user decision of 2026-12-22 gives every imported account the default password and the flag. These conflict unless the approval is the activation gate. Resolved by the user decision Q2 (BR29).
2. The PRD row says Excel; the pipeline skill accepts CSV only. User decision Q1: CSV only.
3. The auto-disable rule applies to every account with the flag, also accounts from the form. It changes the promise of BR12 ("the account follows the employment state") and needs a flag that tells an auto-disabled account from a suspended employee. Decided by the user (Q5); the mark column is a design task.
4. One transaction for 500 rows holds the number counter row of each company until commit (`create.go:92-93`, lock step 6). Two imports of one company, or an import and a form, wait for each other. It is acceptable at the seed cap; the cap is a parameter. Risk noted for `ARC`.
5. A published employee has the default password until the first login. A larger batch means a larger group of accounts with a known password. The auto-disable (BR37) is the mitigation; accepted risk R1 covers it.

### Import: business rules

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| BR24 | **[r2 changed]** The import reads one CSV file (UTF-8, one header row; a byte-order mark is allowed; the separator is a comma or a semicolon, read from the header line) into one batch. The file is at most **5 MiB** (fixed security limit, S06; was 2 MiB) and at most `employee.import.max_rows` data rows (Settings parameter, seed **1,000**; was 500). A file over the size limit answers 413; a file over the row limit answers 413 `IMPORT_ROW_LIMIT`; both before any row check. Rows whose first cell starts with `#` are comment rows: they are not data and do not count. Rows whose cells are all empty are ignored. No other file type is accepted. | User decision Q1; skill `import-pipeline` §2; issue #18 (max rows is a parameter); user decision 7 (2026-12-23); legacy `PRD.md` §18.1 (separator, empty rows) | service | planned |
| BR25 | The batch has one owner (the uploader) and one company scope: every company that a row names is in the company access list of the uploader (BR14). A row that names a company outside the list gets the row error "company not found" (the same text as for an unknown code, AB9 pattern). | ADR 0035 decisions 4, 5 | service | planned |
| BR26 | **[r2 changed]** The column list of the HRIS template is one ordered list in the contract (the single source). The validator and the template both read it. Columns (27; template version 2): `company_code`, `employee_number`, `full_name`, `preferred_name`, `email`, `join_date`, `resign_date`, `birth_date`, `birth_place`, `gender`, `religion`, `marital_status`, `blood_type`, `nik`, `phone`, `personal_email`, `address_id_card`, `address_residential`, `division`, `position`, `location_code`, `employee_type`, `work_arrangement`, `manager_number`, `grade`, `employee_class`, `job_level`. Master data columns hold the code or the exact name (not an id); the server maps them to ids. The column `employee_number` is the optional NIP of the old system (BR42: a value is stored as the employee number, an empty cell gets a generated number). The list has no password, id, state, or account column; the sensitive columns are `nik`, `address_id_card`, and `address_residential` (BR44). A file in the HRIS template with a missing required header, a duplicate header, or an unknown header answers 400 and names the header. The list has a version number; the batch stores the version and the format (BR45) it used. | Issue #18 (versioned template); BR3; user decisions 1, 5, 10 (2026-12-23); legacy `PRD.md` §18.2 | contract + service | planned |
| BR27 | **[r2 changed: new columns, the example row has no real-looking NIK or address]** The template download returns a CSV file with the exact header row of BR26, then a comment row `#WAJIB/OPSIONAL` that marks each column required or optional, and one comment row `#CONTOH` with a made-up example. Comment rows follow BR24. The required marks come from the same list as the validator, plus `employee.required_fields` of Settings (BR9). The example NIK is `0000000000000000` and the example addresses are the words "Jalan Contoh 1"; no example holds a real person. The download needs the import key (BR30) and writes no activity line. The Talenta format has no template: the Talenta export is the file (BR45). | User decision 2026-12-22 (template from the start); user decision Q6 for the comment rows | service + contract | planned |
| BR28 | **[r2 changed]** The preview checks every row with the rules of the create function: required fields (BR9), formats (email when present, dates, NIK, phone, the fixed lists of BR45), master data codes, location of the company, the login email is free when present (BR10), the file employee number is free and has a valid format (BR42, BR34), the division exists, the Jabatan of the division and position exists or is to be created (BR50), and an existing Jabatan is assignable by the uploader (BR13 of `organization`, delegation S2-F2). A row with a `resign_date` needs only the always-required fields (BR46). Checks read the database in batches, not one query per row (D09). Each error holds `row_number`, the column, and a fixed Indonesian message; a message never repeats the cell value. A text cell that starts with `=`, `+`, `-`, `@`, tab, or carriage return is an error. **The one exception: the column `phone` accepts a leading `+` when the whole cell is `+` followed by digits only (BR48).** | BR9, BR10; OWASP CSV injection; D09; AB8 pattern; user decision 12 (2026-12-23, technical rule by the orchestrator) | service | planned |
| BR29 | The batch states are STAGED, SUBMITTED, APPROVED, PUBLISHING, PUBLISHED, REJECTED, CANCELLED, FAILED, and EXPIRED. Allowed moves: STAGED → SUBMITTED, STAGED → CANCELLED, SUBMITTED → APPROVED, SUBMITTED → REJECTED, SUBMITTED → CANCELLED, APPROVED → PUBLISHING, PUBLISHING → PUBLISHED, PUBLISHING → FAILED, and (STAGED or SUBMITTED) → EXPIRED. Every move is an atomic conditional update on the current state. PUBLISHED, REJECTED, CANCELLED, FAILED, and EXPIRED are final. **[r2 changed]** The staged rows of a batch are deleted in the same transaction as the move to PUBLISHED, REJECTED, CANCELLED, or EXPIRED (BR36); FAILED **[OPEN Q6]**. Nothing is an employee and no account exists before PUBLISHING ends: the approval is the activation gate. | Issue #18 flow; D12; user decision Q2 | service | planned |
| BR30 | Permission keys: `employee:import` (level manage; depends on `employee:read`) uploads, previews, submits, cancels, downloads the template, and reads every batch of its companies; `employee:import:approve` (level manage; depends on `employee:read`) approves or rejects a batch and reads every batch of its companies. A holder of only one key cannot do the other's action (403). Only the uploader continues, submits, or cancels a batch. The check order is 401, 403 permission, 404 scope, 403 not uploader, then the state check; another account that holds `employee:import` answers 403. Reading a batch outside the company scope answers 404. | Issue #18; L243; S01, S05 | `RequirePerm` + service | planned |
| BR31 | Submit needs a batch in STAGED with zero error rows and at least one row that is not a duplicate. Approval follows RBAC only: any account with `employee:import:approve` may approve, also the account that uploaded the batch. The approver holds the company access of every company in the batch. A reject needs a reason text. Approve and reject store the actor, the time, and the content hash of the staged rows that the actor saw; if the staged rows changed after submit, the approval answers 409. | User decision Q3 (RBAC only, no separation of uploader and approver); issue #18 flow | service | planned |
| BR32 | Approve inserts one River job in the same transaction (`InsertTx`), unique by batch id. The job creates every non-duplicate row with the create function variant that runs in the job transaction (BR8, BR10): same number format, same account rules, same first assignment. **[r2 changed]** The variant also writes the new personal columns (BR44, BR45, BR49), takes the employee number from the file when the row has one (BR42), accepts a row without email (BR43), creates the missing positions and Jabatan first (BR50), and creates a row with a `resign_date` directly as INACTIVE (BR46). The job deletes the staged rows at the end of the same transaction (BR36). One transaction holds all rows (up to 1,000 rows; the measurement is repeated at 1,000, `flow.md` rule 9). One failed row makes the job roll back and the batch FAILED with a fixed reason and the row number; no employee, account, or counter change stays. | Issue #18 AC ("one failed row cancels the publish"); skill `import-pipeline`; ADR 0034 | River worker + `db.InTx` | planned |
| BR33 | The worker checks everything again before the first write (L142): batch state APPROVED, content hash, row validation (**[r2 changed]** the file employee number and the email, when present, still free; the uploader still holds the keys of BR50 when a Jabatan is to be created; location and codes still valid, required fields of the moment, Jabatan still assignable by the uploader), and the row limit. A row that now fails fails the whole batch (BR32). The actor of the create function for delegation checks is the uploader; the activity lines name the uploader and the approver. | L142; BR13 of `organization` | worker | planned |
| BR34 | Duplicates: **[r2 changed: the key is the employee number from the file, not the email]** a row whose `employee_number` cell (the NIP of the old system, BR42) already is the employee number of an employee is a DUPLICATE row, compared without case. It is not an error. It is skipped at publish and shown in the preview and the result. The check covers every employee in every state, including INACTIVE. Two rows in one file with the same number, also a row with a `resign_date`: the second is an error. A row whose email already belongs to an account, and whose number is new or empty, is an ERROR (email taken); it is no longer a duplicate. A row with the same full name and birth date as an existing employee of the same company, but another number, is a WARNING that the uploader must acknowledge before submit. **A row with an empty `employee_number` has no duplicate key** (user decision 2026-12-23: an empty cell gets a generated number): only the name and birth date warning guards it, so the same file uploaded twice creates those rows twice (accepted consequence, AB27). No import field updates an existing employee. | Issue #18 (repeat does not duplicate); L248; ASSUMPTION A11 | service | planned |
| BR35 | Importing the same file again makes a new batch in which every row is DUPLICATE **[r2 changed: by employee number; true only for rows that have a number in the file (BR34)]**. Submit is refused for it (BR31: no row to create). An approve that repeats (double click, retry) publishes once: the state update and the unique job allow one run. Each created employee uses the idempotency key derived from batch id and row number, so a job retry after a commit that was lost creates nothing twice. | Issue #18 AC; S11; J03 | service + DB | planned |
| BR36 | A staged batch holds personal data of people who may never be created, and now holds NIK and addresses (BR44). **[r2 changed: no 30-day keep]** The staged rows are deleted in the same transaction as the move of the batch to PUBLISHED, REJECTED, CANCELLED, or EXPIRED (user decision 9). A batch in STAGED or SUBMITTED with no action for `employee.import.expiry_days` (Settings parameter, seed **7**; replaces `employee.import.retention_days`, seed 30) becomes EXPIRED, and its rows are deleted at once. FAILED: when the rows go is **[OPEN Q6]**. The batch header (counts, actor, times, template version, format, reason) stays for audit. The API never returns the uploaded file; the preview returns the row values to the uploader and to the readers of the batch, with NIK masked and no address (BR44). After the final state the row list is empty and the page shows the counts only. | UU 27/2022 (data minimization) [Likely]; D11; ASSUMPTION A13 | job + service | planned |
| BR37 | An account with `must_change_password` = true is disabled (status SUSPENDED, sessions revoked) when `employee.password_change.deadline_days` (Settings parameter, seed 30) days have passed since the account became ACTIVE with the flag. The deadline is that moment plus `deadline_days` days. A daily River job runs at one fixed time (00:30 WIB, after `employee-start`), so the disable happens at the first job run on or after the deadline, never before it. The employee stays in its state (ACTIVE). An account that is PENDING (employee PRE_ONBOARDING) is not counted. The rule applies to every account with the flag, from the form and from the import. | User request and decision Q5, 2026-12-22; BR10, BR23 | River job | planned |
| BR38 | When the job disables an account, it writes one activity line (employee number and id, no personal value) and one in-app notification (and Web Push) to every account that holds `employee:manage` for the company of the employee. The message names the employee number and says that the account is disabled and HR can enable it again. The notification holds no email and no password. | User decision Q5 (who is notified) | job + `notify` | planned |
| BR39 | An account disabled by BR37 is marked with a reason, so it is not confused with an account suspended by an employee state change. HR with `employee:manage` enables it again with the action "Aktifkan kembali akun" on the employee detail. The action works only when the employee is ACTIVE and the account is disabled by BR37; it sets the account ACTIVE, keeps the flag and the password, starts a new period, and writes one activity line. A move of the employee to SUSPENDED, OFFBOARDING, or INACTIVE keeps the account suspended; a move back to ACTIVE (BR12) does not clear the BR37 mark. | BR12, BR13, BR16; user decision Q5 (re-enable button) | service | planned |
| BR40 | The batch and the result are read by status polling: state, progress, counts (rows, created, duplicate, error), and per-row reasons. A batch of the uploader's company list appears in a list with the filters state and uploader, paged with the filters in the URL. The result of a FAILED batch names the first failed row only. | Skill `import-pipeline` §2; Q13 | service | planned |
| BR41 | Every import step writes one activity log line in the same transaction: upload (counts), submit, approve, reject, cancel, publish (counts), fail, expire, and the auto-disable and reactivation of BR37–BR39. A line holds the batch id, counts, and the actor. It holds no cell value, no email, no NIP, no NIK, and no address (**[r2 changed]** NIP, NIK, and address added; BR44). | S02; BR17 | service | planned |
| BR42 | **[r2 new; replaces decision 1 of the same day by the user's answer to Q4]** The employee number of the old system (the Talenta NIP, "Employee ID") IS the employee number: there is no separate NIP column. In an import row: (1) A non-empty `employee_number` cell is stored as the employee number, with edge spaces removed and letters in upper case. Its format is 1 to 40 characters of `A-Z`, `0-9`, `.`, `_`, `/`, `-`; the first character is a letter or digit (so no formula character starts it); no space and no `@`. (2) An empty cell gets a generated number as BR3 says today. (3) A file number is refused (ERROR) when it has the shape of a generated number: the code of any company (active or not), then 8 digits that form a real date, then 1 to 9 digits. This keeps a file number and a generated number from colliding. (4) The number stays unique across every company and state (the existing `UNIQUE`); the generator is the second guard: when a formatted generated number already exists, it takes the next sequence value (at most 10 tries, then 422 `EMPLOYEE_NUMBER_EXHAUSTED`), and a parallel insert that still collides answers 409 and the publish fails with `NUMBER_TAKEN`. (5) A row with a file number takes no value from the counter of its company. (6) No form or API create takes a number: BR3 and AC3 stay true for them; only the import path of the create function takes one. (7) After the create the number never changes (BR3). The database check of the number format becomes the format of (1) (`data.md`). | User decision 1 as changed by the user answer to Q4 (2026-12-23: "NIP Talenta ... menggantikan No induk karyawan ... if kosong atau baru ... generate saja"); BR3; D03 | service + DB unique | planned |
| BR43 | **[r2 new]** Email is optional for an employee, in the import and in the form "Buat Karyawan" (user answer Q2, 2026-12-23: one create function, BR8). `accounts.email` stays `NOT NULL` and unique. An employee without email gets the placeholder `<employee number in lower case>@no-email.invalid` in `accounts.email` (the domain is reserved by RFC 2606 and never delivers). The UI and the API show no email for a placeholder (`account.email` is `null`). Every email field that a person types (form, import, User menu) refuses the domain `no-email.invalid`. The "taken" check of BR10 runs only for a real email. The login accepts one identifier: the real login email or the employee number, compared without case. A new table `login_identifiers` holds one row per identifier (kind EMAIL or EMPLOYEE_NUMBER, the lower-case value, the account) with a database `UNIQUE` on the value across both kinds, so a number can never equal an email and one identifier resolves to exactly one account (`data.md`). A placeholder has no identifier row. The login reply for a wrong identifier or a wrong password is one message that names neither (existing rule: a dummy hash for an unknown identifier). This is a **cross-module change and a security change**: it changes `auth` (login request, rate-limit key, lookup), the shared account code (`platform/accountadmin` writes the identifier rows), `user` (an account create writes the identifier row), `employee` (the form: empty email allowed; BR9, BR10 change), the login contract, and a data backfill of the identifier table for existing accounts (`api.md` → Changes to endpoints of other modules). Open item for `ARC`: no endpoint sets an email on an account that has the placeholder. A number is not a secret and the default password is shared: see **[OPEN Q5]** (accepted risk R1b). | User answer Q2 = B with sub-answer 1 (2026-12-23); user decision 2; RFC 2606 [Certain]; BR8 | auth + accountadmin + DB unique | planned |
| BR44 | **[r2 new]** NIK (national ID, 16 digits as text), `address_id_card`, and `address_residential` are sensitive personal data. Protection: (1) A list never holds them. The detail holds `nik_masked` (all digits but the last 4 replaced) for a holder of `employee:read`, and no address. (2) The full values come only from an explicit call "reveal" that needs the new key `employee:sensitive:read` (level view; depends on `employee:read`); every reveal writes one activity line with the employee id and number and the field names, never a value; the company scope applies (404 outside). (3) A write of these fields (the edit) needs `employee:manage` and `employee:sensitive:read`: a person cannot overwrite what the person cannot see. The import writes them through the create function under `employee:import`. (4) The import preview and the row list show NIK masked and no address, also to the uploader; the issue messages never hold a value. (5) No NIK, address, or email in the activity log, `slog` lines, notifications, URLs, River job arguments, error messages, or any export; a future export excludes them unless a later decision adds them (S18). (6) The uploaded file is not stored; the staged rows are deleted when the batch ends (BR36). (7) The columns are plain text; masking, the key, and the log rules above are the protection. Disk and backup encryption is a deployment control, and field encryption is not part of this job (user answer Q3 = A, 2026-12-23). Religion, marital status, blood type, birth place, grade, class, and job level are personal fields that show with `employee:read`; blood type is health-related and religion is a general personal category in the law [Likely]. Both can move into the sensitive set by changing one constant list (`ARC` decides; [Guessing] that the owner wants them open to HR viewers). | User decision 5 and answer Q3 = A (2026-12-23); UU 27/2022 Pasal 4 (general and specific personal data; secondary sources, article text to confirm with Legal) [Likely]; S02, S03, S05, S18; BR17; D11; OWASP ASVS 4.0.3 chapter V7 (no sensitive data in logs) | service + DB + `RequirePerm` | planned |
| BR45 | **[r2 new]** The server reads two file formats and names the detected format in the preview ("Templat HRIS" or "Ekspor Talenta"). The format is Talenta when the header row equals the 35 Talenta headers, in order, without case and edge spaces (the list is in the table of `### Import revision r2` and in `GET .../import/config`); else it is the HRIS template (BR26). The Talenta columns map as in the table below; the financial columns (NPWP, PTKP, tax status, bank name, bank account, account holder, BPJS Ketenagakerjaan, BPJS Kesehatan), Age, Length Of Service, Phone, and Nationality Code are read only to be thrown away: they are never staged, logged, or returned. The Talenta file has no company or work arrangement column, so the upload form takes both as batch parameters (the company must be in the uploader's list). Employee ID is the employee number (BR42), Organization is the division (it must exist), Job Position is the position (BR50). Text values of religion, gender, marital status, and blood type map to the fixed lists with the value table below; a text that matches no entry is a WARNING and the field stays empty (the Talenta rule "dikosongkan dan dilaporkan"). Status Employee, Organization, and Branch Name match the employee type (name or code), the division (name), and the location (name or code, inside the company) of the deployment, tidied and compared without case; a miss is an ERROR. | User decision 6 (2026-12-23); legacy `PRD.md` §3.2 (value table), §16 (35 columns, OD-13), §18.2 | service + contract | planned |
| BR46 | **[r2 new]** A row with a `resign_date` is imported as an INACTIVE employee, for history (user decision 10). It needs only the always-required fields of BR9 (not `employee.required_fields`), and `resign_date` must not be before `join_date`. The create function makes it directly in INACTIVE with the transition DRAFT → INACTIVE (this changes BR5; only the import uses it), one status history row with the reason `EMPLOYEE_CREATED`, the column `resign_date`, a first primary assignment that ends on the resign date, the account SUSPENDED (flag true, no period of BR37, no sessions), and the company access list as BR15. The row counts as a normal creatable row and a normal DUPLICATE when its number exists; with an empty number it takes a generated number of its company (BR42). It does not take part in the password deadline. | User decision 10 (2026-12-23); legacy `PRD.md` §16 (Resign Date) | service | planned |
| BR47 | **[r2 new]** The server tidies the text of `full_name`, `preferred_name`, `birth_place`, and `position` (the name of a position, also one that BR50 creates) before it checks and stores a row; the preview shows the tidied value. Steps: remove edge spaces and collapse double spaces; then check each word in order: (1) a word with all letters capital and at most 3 letters (digits do not count) stays as it is, unless the whole cell has no lower-case letter (then steps 2 to 4 apply); (2) a word with a dot stays as typed; (3) the words bin, binti, van, de, and al are lower case; (4) otherwise the first letter is capital and the rest lower case; a letter after a hyphen is capital, a letter after an apostrophe is not. Other columns are not tidied (NIK, employee number, email, phone, address, codes). The staged row keeps the raw cell and the tidied value; the publish uses the tidied value. The function is one shared pure function (`platform/`), so the forms can adopt it later; this job does not change the forms. | User decision 11 (2026-12-23); legacy `PRD.md` §17 (Perapian Nama) | service (shared function) | planned |
| BR48 | **[r2 new]** The column `phone` accepts a cell that is an optional `+` followed by 6 to 19 digits (at most 20 characters). A leading `+` is valid only in this form. Every other text cell that starts with `=`, `+`, `-`, `@`, tab, or carriage return stays an error (BR28). Reason: a `+` followed by digits only cannot form a spreadsheet formula. | User decision 12 (orchestrator, technical, 2026-12-23); OWASP CSV Injection | service | planned |
| BR49 | **[r2 new]** Personal columns that the employee record gets: `birth_place`, `religion`, `marital_status`, `blood_type`, `nik`, `address_id_card`, `address_residential`, `grade`, `employee_class`, `job_level`, and `resign_date` (BR46). Religion, marital status, and blood type are fixed lists in the code, like gender: religion = ISLAM, CHRISTIAN, CATHOLIC, HINDU, BUDDHIST, CONFUCIAN, OTHER; marital status = SINGLE, MARRIED, DIVORCED, WIDOWED; blood type = A, B, AB, O (a trailing `+` or `-` is dropped). Grade, class, and job level are free text of at most 50 characters. All are optional. Nationality is not stored (the owner did not list it). | User decision 5 (2026-12-23); legacy `PRD.md` §3.2 | DB + service | planned |
| BR50 | **[r2 new]** A `position` text (a Talenta "Job Position") that matches no position, or a (division, position) pair that has no Jabatan: the import creates what is missing (user answer Q1 = B, 2026-12-23). Facts: a Jabatan is one (division, position) pair that holds permission keys; divisions, positions, and Jabatan have no company (`organization`, `rbac`), so "inside an existing company" means inside an existing division. Rules: (1) The division must exist and be visible; a missing division is a row ERROR. The import never creates a division. (2) The position name is tidied (BR47) and matched to existing positions without case; a system position is never chosen. A missing position is created at the last rank, as the RBAC screen does (`CreatePosition`: rank = highest rank + 1); the import never changes another rank, and HR reorders on the RBAC screen. Its cross-division flag is false (the default of the RBAC screen) [Guessing: `ARC` confirms]. (3) A missing pair gets a Jabatan with **no permission key** (`CreateRole`), so an account that gets it holds only self-service access and the delegation rule (S2-F2) cannot be broken. (4) The uploader needs both existing keys `system:position:manage` (to create a position) and `system:role:manage` (to create a Jabatan); no new key. A row that needs a creation, when the uploader lacks the key, is an ERROR at preview and a failure at publish (BR33); the approver needs neither key (approval is by key only, BR31). (5) The preview lists every new position and Jabatan, and they count as a WARNING for the acknowledgement of BR34 ("Jabatan baru"). The approve dialog names the count. (6) The creation happens in the publish transaction only, before the first row, in the order of the first row that needs it; nothing is created at upload. A failed batch creates nothing. (7) Locks: `DIVISION_TREE` then `POSITION_ORDER` (the order of the RBAC screen), then `RBAC_GRANT`; they are taken only when the batch needs a creation, and held to COMMIT (`flow.md`). (8) At most `employee.import.max_new_positions` new positions per batch (Settings parameter, seed 20, bounds 0 to 200; 0 turns the creation off): a typo in a file makes a permanent position, because a used position cannot be deleted. Over the limit is a row ERROR on the rows beyond it. (9) This is a **security change and a cross-module change**: the create code of `rbac` (`CreatePosition`, `CreateRole`) moves to a shared `platform/` package that `rbac` and `employee` call (A02, A08; the same step as Q-B for the account code), and a new write path into the RBAC tables exists. The activity line of the publish holds the count of positions and Jabatan created, and `rbac` gets one line per created object with the batch id. | User answer Q1 = B and decision 8 (2026-12-23); `rbac` `service_position.go` (`CreatePosition`), `service_role.go` (`CreateRole`); `organization` BR12, BR13; S02, S14 | service + shared `platform/` code | planned |
| BR51 | **[r2 new]** The manager cell (`manager_number`, Talenta "Manager") is matched to an existing employee: first by employee number (the Talenta NIP is the employee number, BR42), and for a Talenta file then by a full name that only one employee has. A cell with no match is a WARNING and the manager stays empty (HR sets it later; before r2 this was an error). A manager who is a row of the same file is not found, because the employee does not exist yet (open item for `ARC`: ordering rows by manager is not designed here). | Legacy `PRD.md` §16, §18.2 (Atasan tidak ditemukan: Catatan); BR28 pattern | service | planned |
| BR52 | **[r2 new]** The limits scale to 1,000 rows. The publish transaction keeps `lock_timeout` 10 s and `statement_timeout` 30 s; the River job `Timeout` rises to 300 s (was 120 s). The measurement task publishes a fixture of 1,000 rows (three companies, some with manager, some with `resign_date`, some without email) through the real worker. Pass: total time at most 60 s and at most 40 statements per row. On a fail the task lowers the seed of `employee.import.max_rows` to the largest multiple of 50 that passes and stops; AC46, AC57, and AB22 are then reopened (the stop rule of the plan stays). | User decision 7 (2026-12-23); `flow.md` rules 6 to 9 | worker + plan task | planned |

### Import: acceptance criteria

Examples use the company code MDL (company X, actor U uploads, actor M approves), width 4, today 2026-12-22.

| ID | Rule | Given / when / then | Screen | Covered by |
|---|---|---|---|---|
| AC46 | BR24 | **[r2 changed: 500 → 1,000, and depends on the 1,000-row measurement, BR52]** Given the row limit 1,000, when U uploads a file with 1,001 data rows, then the reply is 413 `IMPORT_ROW_LIMIT` and no batch exists. A file with 1,000 data rows and 3 comment rows (first cell `#...`) is accepted. | `/employee/import` | service test |
| AC47 | BR24 | **[r2 changed: 2 → 5 MiB]** Given a file over 5 MiB, or an XLSX file, then the reply is 413, or 400 for the wrong type, and no batch exists. | `/employee/import` | service test |
| AC48 | BR25 | Given U has company X only, when a row names company Y (an existing code) and a row names an unknown code, then both rows get the same error "company not found". | `/employee/import` | service test |
| AC49 | BR26 | **[r2 changed: `email` and `employee_number` are now optional columns]** Given a HRIS-template file without the header `full_name`, or with a header `password`, `id`, `account_id`, or `status`, then the reply is 400 and names the header; no batch exists. A file without the headers `email` and `employee_number` is accepted. | `/employee/import` | contract test |
| AC50 | BR26 | Given a valid row with division "HR" and position "Staff", then the preview maps both names to ids; a name that matches no row is a row error. | `/employee/import` | service test |
| AC51 | BR27 | Given U holds `employee:import`, when U downloads the template, then the first row equals the column list of BR26 in order, the second row is `#WAJIB/OPSIONAL` marks (required columns include the fields of `employee.required_fields`), and the third row is `#CONTOH`. Uploading the unchanged template creates a batch with 0 data rows and the reply 400 "file kosong". | `/employee/import` | service test |
| AC52 | BR27, BR30 | Given an account without `employee:import`, when it downloads the template, then the reply is 403. Without session, 401. | - | route test |
| AC53 | BR26, BR27 | Given a column is added to the column list in the contract, then the template and the validator include it without another code change; a test fails when the template header differs from the validator list. | - | contract test + archtest |
| AC54 | BR28 | Given a row with an empty required field (birth date, as required by Settings), a malformed email, and a join date `22-12-2026`, then the preview lists one error per problem with the row number and the column, and no message holds the cell value. | `/employee/import` | service test |
| AC55 | BR28 | Given a row whose full name is `=HYPERLINK("x")`, then the row has an error and the batch cannot be submitted. | `/employee/import` | service test |
| AC56 | BR28 | **[r2 changed: a missing Jabatan is created, BR50 and AC96–AC98]** Given a Jabatan whose keys U lacks, then the row has an error; for the second case the same rule as the form (403 in the form) shows as a row error and the batch is not submittable. | `/employee/import` | service test |
| AC57 | BR28 | **[r2 changed: 500 → 1,000]** Given 1,000 rows, then the preview checks emails and master data with a fixed number of queries (not one per row). | - | service test (query count) |
| AC58 | BR29 | Given a batch in STAGED, when U calls approve, then the reply is 409 and the state is unchanged. A batch in PUBLISHED cannot be cancelled (409). | `/employee/import/batches/$id` | service test |
| AC59 | BR29 | Given a batch in SUBMITTED, then no employee and no account of its rows exist. | - | service test |
| AC60 | BR30 | Given an actor with `employee:import:approve` only, when it uploads, then 403. Given an actor with `employee:import` only, when it approves, then 403. | - | service test |
| AC61 | BR30 | Given U's batch and actor V of the same company with `employee:import` only, when V reads the batch, then the reply is 200 (read-only; V cannot continue, submit, or cancel it: 403). A holder of the approve key in company X reads it. A holder of either key in company Z reads 404. | `/employee/import/batches/$id` | service test |
| AC62 | BR31 | Given U uploaded and submitted batch B and U also holds the approve key, when U approves B, then the reply is 202 with state `APPROVED` (queued; the job then moves it to `PUBLISHING`) and the activity log names U as uploader and approver. Given U lacks the approve key, then the reply is 403 and B stays SUBMITTED. | `/employee/import/batches/$id` | service test |
| AC63 | BR31 | Given M approves a batch with companies X and Z and M has access to X only, then the reply is 404 and B stays SUBMITTED. | - | service test |
| AC64 | BR31 | Given a batch with an error row, or with only DUPLICATE rows, when U submits, then 422 and B stays STAGED. Given a reject without a reason, then 422. | `/employee/import/batches/$id` | service test |
| AC65 | BR31 | Given M opens the preview, then a different staged content is written before M approves (test fixture), when M approves, then 409. | - | service test |
| AC66 | BR32 | Given an approved batch with 3 valid rows of company MDL, when the job runs, then 3 employees exist with numbers `MDL202612220001` to `MDL202612220003` (join date today, last sequence 0), 3 ACTIVE accounts with the flag true, one primary assignment each, and the batch is PUBLISHED with counts created 3. | `/employee/import/batches/$id` | worker test |
| AC67 | BR32 | Given an approved batch in which row 3 fails at publish (a fixture removes its location after approve), when the job runs, then no employee, no account, and no counter change exist, the batch is FAILED, and the result names row 3 and holds no cell value. | `/employee/import/batches/$id` | worker test |
| AC68 | BR32 | Given a batch row with join date 2027-02-01, when the job runs, then the employee is PRE_ONBOARDING and the account is PENDING (BR10). | - | worker test |
| AC69 | BR33 | Given a row that was valid at preview, when another employee takes its email before the job runs, then the batch is FAILED, nothing is created, and the other employee is unchanged. | - | worker test |
| AC70 | BR33 | Given the uploader lost a key of the row's Jabatan after approve, when the job runs, then the batch is FAILED and nothing is created. | - | worker test |
| AC71 | BR34 | **[r2 changed: the key is the employee number]** Given an existing employee with number `2021000123` and a batch with a row whose `employee_number` is `2021000123` (any case) and two new rows, when U submits and M approves, then the result is created 2, duplicate 1, and the existing employee is unchanged. A row whose number is new but whose email belongs to an account is an ERROR, not a duplicate. | `/employee/import/batches/$id` | worker test |
| AC72 | BR34 | **[r2 changed: number, not email]** Given two rows with the same `employee_number` in one file, then the second row has an error; two rows with the same real email also give an error on the second. Given a row with the name and birth date of an existing employee of company X and a new or empty number, then the row has a warning, and submit answers 422 until the uploader acknowledges it. | `/employee/import` | service test |
| AC73 | BR35 | **[r2 changed: rows with a number]** Given the same file (3 new rows, each with an `employee_number`) is imported and published once, when U uploads it again, then the preview shows 3 DUPLICATE rows and 0 creatable rows, and submit answers 422; the employee count is unchanged. | `/employee/import` | service test |
| AC74 | BR35 | Given two approve calls at the same time for batch B, then one answers 200 and the other 409, and one job exists. Given the job runs twice (retry after a lost commit), then one employee per row exists. | - | service test (parallel) + worker test |
| AC75 | BR36 | **[r2 changed: rows go at the final state; expiry 7 days]** Given a batch with staged rows, when it reaches PUBLISHED, REJECTED, or CANCELLED, then its rows are deleted in the same transaction and its header stays (counts, actor, times). Given `employee.import.expiry_days` 7 and a STAGED or SUBMITTED batch last updated on 2026-12-22 10:00 WIB, when the cleanup runs on 2026-12-29 00:20 WIB (before the 7 days end) then it stays; on 2026-12-30 00:20 WIB (the first run on or after 2026-12-29 10:00) it becomes EXPIRED and its rows are deleted. A rolled-back publish leaves the rows. | - | job test (fixed clock) |
| AC76 | BR37 | Given an account ACTIVE with the flag since 2026-12-22 10:00 WIB and deadline 30 days (2027-01-21 10:00 WIB), when the daily job (00:30 WIB) runs on 2027-01-21, then the account is still ACTIVE (00:30 is before 10:00). When the first run on or after the deadline, the run of 2027-01-22 00:30, executes, then the account is SUSPENDED, its sessions are revoked, and a second run changes nothing. | - | job test (fixed clock) |
| AC77 | BR37 | Given the same account changed its password on 2026-12-25 (flag false), when the job runs on 2027-01-22, then the account stays ACTIVE. Given a PENDING account (employee PRE_ONBOARDING, join date 2027-02-01), when the job runs on 2027-01-15, then it stays PENDING; the period starts when the start job makes it ACTIVE (2027-02-01 00:05 WIB), so the deadline is 2027-03-03 00:05 WIB (February 2027 has 28 days). The run of 2027-03-02 00:30 leaves it ACTIVE, and the run of 2027-03-03 00:30, the first run on or after the deadline, disables it. | - | job test (fixed clock) |
| AC78 | BR38 | Given AC76 disables the account of company X, then one notification exists for each account that holds `employee:manage` in company X, none for a holder of another company only, and one activity line exists without personal values. | - | job test |
| AC79 | BR39 | Given the account disabled by BR37 and employee E ACTIVE, when HR with `employee:manage` enables it again, then the account is ACTIVE, the flag is still true, a new period starts, and one activity line exists. For an account suspended by a state change to SUSPENDED the same action answers 409. | `/employee/$id` | service test |
| AC80 | BR39 | Given E moves to SUSPENDED and back to ACTIVE while the account carries the BR37 mark, then the account stays disabled and HR must use the reactivation action. | `/employee/$id` | service test |
| AC81 | BR40 | Given a batch in PUBLISHING, when U polls the status, then the reply holds state, progress, and counts, and stops changing after PUBLISHED or FAILED. A foreign batch id answers 404. | `/employee/import/batches/$id` | service test |
| AC82 | BR41 | Given any step of BR41, then one activity line exists with the batch id and counts, and no cell value or email. | - | service test |
| AC83 | BR30, D-G, D-H | Given U uploaded batch B (STAGED, company X) and actor V holds `employee:import` or `employee:import:approve` with company X in its list, when V opens B, then the detail answers 200 with `uploaded_by_me` false and the page is read-only with the notice "Belum diajukan"; no wizard step, Setujui, Tolak, Lanjutkan, or Batalkan Batch shows. When V calls submit or cancel on B, then the reply is 403 and B stays STAGED. When actor Z has no access to company X, then every call answers 404, also for submit and cancel, even when Z holds `employee:import`. The check order is 401, then 403 permission, then 404 scope, then 403 not uploader, then the state check (409 or 422): V calls cancel on a PUBLISHED batch of U and gets 403, not 409. (Added by DESIGN review r1.) | `/employee/import/batches/$id` | service test + UI test |
| AC84 | BR30, D-H | Given the batch B of AC83, when V opens the wizard continue route `/employee/import?batch=<B>`, then the page shows the standard not-found page and no wizard step. When U (the uploader) opens it while B is STAGED, then step 2 shows; when B is SUBMITTED or later, then the route shows not-found for U too and U uses the batch page. (Added by DESIGN review r1.) | `/employee/import` | UI test |
| AC85 | BR42 | **[r2 new]** Given a row with `employee_number` `2021000123` (typed ` 2021000123 `, or `abc-77` in lower case), then the preview shows `2021000123` (or `ABC-77`), and after the publish the employee number is that value and the sequence counter of its company did not move. Given an empty cell, then the number is generated (`MDL202612220001`). Given `-5`, `A B`, `A@B`, or 41 characters, then the row has an error. | `/employee/import` | service test + worker test |
| AC86 | BR42 | **[r2 new]** Given company MDL, then a row with `employee_number` `MDL202612220042` or `mdl202612220042` has an error "Format nomor dipakai untuk nomor otomatis" (code + a real date + digits). `MDL202613450042` (month 13) and `ZZZ202612220042` (no company with code ZZZ) are accepted. Given a generated number that already exists (a company with code `ZZZ` is added later), then the generator takes the next sequence value, and after 10 skips the create answers 422 `EMPLOYEE_NUMBER_EXHAUSTED`. | `/employee/import` | service test |
| AC87 | BR42, BR3 | **[r2 new]** Given the form or API create with `employee_number` in the body, then the reply is 422 as AC3. Given an edit with the number, 422. | - | contract test |
| AC88 | BR43 | **[r2 new]** Given a form create and an import row with an empty email, then the employee and the account exist, `accounts.email` is `<number lower case>@no-email.invalid`, the detail shows no email, and no `login_identifiers` row of kind EMAIL exists. Given an email typed as `x@no-email.invalid` in the form, the import, or the User menu, then 422. | `/employee/new`, `/employee/import` | service test |
| AC89 | BR43 | **[r2 new]** Given an account with the email `a@x` and number `MDL202612220001`, when it logs in with `A@X`, with `a@x`, with `mdl202612220001`, or with `MDL202612220001`, then each login succeeds on the same account. Given an unknown identifier and a known identifier with a wrong password, then the replies, the status, and the work done (one hash check) are the same. A second account cannot get an identifier equal to an existing one (database unique). | `/login` | service test |
| AC90 | BR44 | **[r2 new]** Given an employee with NIK `3201010101010001` and an address, when a holder of `employee:read` only reads the list and the detail, then the list has no NIK and no address and the detail has `nik_masked` `************0001` and no address. When a holder of `employee:sensitive:read` calls reveal, then the values return and one activity line exists with the employee id, the number, and the field names but no value. Outside the company scope the reveal answers 404. Without the key it answers 403. | `/employee/$id` | service test |
| AC91 | BR44 | **[r2 new]** Given an edit with `nik` or an address, when the actor holds `employee:manage` but not `employee:sensitive:read`, then 403 and nothing changes. A NIK that is not 16 digits answers 422 with no value in the message. | `/employee/$id` | service test |
| AC92 | BR44, BR41 | **[r2 new]** Given an import with NIK and addresses, then the preview and the row list show NIK masked and no address, for the uploader and for a reader; no issue message, activity line, `slog` line, notification, or job argument holds a NIK, an address, or an email (a test scans the captured logs and the activity rows for the fixture values). | `/employee/import` | service test + worker test |
| AC93 | BR45 | **[r2 new]** Given a file whose header row equals the 35 Talenta headers in order (any case), then the preview says "Ekspor Talenta"; the upload needs the parameters company and work arrangement (400 without them); no financial column value (NPWP, bank, BPJS) is staged, logged, or returned. A file whose header differs from both formats answers 400 and names the first unknown header. | `/employee/import` | service test |
| AC94 | BR45 | **[r2 new]** Given Talenta cells `Muslim`, `Pria`, `Single`, and `A+`, then the staged values are ISLAM, MALE, SINGLE, and A; `Protestan` gives CHRISTIAN; `Budha` gives BUDDHIST. Given `Agnostik`, then the field stays empty and the row has a WARNING. Given Status Employee `Permanent` and no employee type named `Permanent` (name or code), then the row has an ERROR. | `/employee/import` | service test |
| AC95 | BR46 | **[r2 new]** Given a row with join date 2020-01-01 and `resign_date` 2024-06-30 and no birth date (Settings requires it), then the row is READY, and after the publish the employee is INACTIVE with `resign_date` 2024-06-30, one history row DRAFT → INACTIVE (reason `EMPLOYEE_CREATED`), an assignment that ends on 2024-06-30, and the account SUSPENDED with no deadline. Given `resign_date` before `join_date`, then the row has an error. The same row uploaded again is a DUPLICATE when it had a number. | `/employee/import/batches/$id` | worker test |
| AC96 | BR50 | **[r2 new]** Given U holds `system:position:manage` and `system:role:manage`, and a row with an existing division "Gudang" and the position "admin gudang" (no such position), then the preview lists the new position "Admin Gudang" and a new Jabatan under "Jabatan baru", and counts a WARNING. After the publish the position has the last rank, the Jabatan has no permission key, the account of the employee holds it, and one activity line per created object exists. | `/employee/import/batches/$id` | worker test |
| AC97 | BR50 | **[r2 new]** Given U lacks `system:role:manage` (or the position key), when a row needs a new position or Jabatan, then the row has an error. Given U lost a key after approve, then the batch is FAILED with `JABATAN_CREATE_FORBIDDEN` and nothing is created. Given the division is missing or hidden, then the row has an error and the import creates no division. | `/employee/import` | service test + worker test |
| AC98 | BR50 | **[r2 new]** Given `employee.import.max_new_positions` 2 and rows that need 3 new positions, then the rows of the third position have an error. Given a failed publish (row 5 fails after row 2 needed a new position), then no position, Jabatan, employee, account, or counter exists. Given a new position named `Staff` that matches the existing `STAFF` (tidied, without case), then no position is created. | `/employee/import` | worker test |
| AC99 | BR47 | **[r2 new]** Given `BUDI  SANTOSO`, `Ahmad Bin ABDULLAH`, `dr. rina s.kom`, `SRI WAHYUNI`, `Sri Wahyuni SE`, `toko-bali`, and `NUR'AINI` as full names, then the preview shows `Budi Santoso`, `Ahmad bin Abdullah`, `dr. Rina s.kom`, `Sri Wahyuni`, `Sri Wahyuni SE`, `Toko-Bali`, and `Nur'aini`; the raw cell stays in the staged row, and the publish stores the tidied value. | `/employee/import` | unit test |
| AC100 | BR48, BR28 | **[r2 new]** Given `phone` cells `+628123456789` and `08123456789`, then both are valid. Given `+62 812`, `+`, `+62812abc`, `=1+1`, `-62812`, then each has an error. Given `full_name` `+John`, then an error (BR28). | `/employee/import` | unit test |
| AC101 | BR49 | **[r2 new]** Given a row with religion `Hindu`, marital status `Menikah`, blood type `AB-`, grade `G3`, class `A`, job level `Staff`, birth place `jakarta barat`, then the employee has HINDU, MARRIED, AB, `G3`, `A`, `Staff`, `Jakarta Barat`. Given grade of 51 characters, then an error. | `/employee/import/batches/$id` | worker test |
| AC102 | BR51 | **[r2 new]** Given a manager cell that is the number of an existing employee of the company, then the manager is set. Given a cell that matches nobody, or the number of a row of the same file, then a WARNING and the manager stays empty. | `/employee/import` | service test |
| AC103 | BR52 | **[r2 new]** Given a fixture batch of 1,000 READY rows (three companies, some managers, some `resign_date`, some without email), then the real worker publishes them in at most 60 s and at most 40 statements per row, or the task lowers `employee.import.max_rows` and stops (AC46, AC57, AB22 reopen). | - | worker test (measurement) |
| AC104 | BR36 | **[r2 new]** Given a batch in FAILED, then its rows follow **[OPEN Q6]**. Given a PUBLISHED batch, when a reader opens it, then the page shows counts only, the row tabs are hidden, and the Alert says the rows were deleted at the end of the batch. | `/employee/import/batches/$id` | UI test |
| AC105 | BR29, BR36 | **[r2 new]** Given an approve whose job commits, then PUBLISHED and the row delete commit together; given a crash before commit, then the batch stays APPROVED, the rows stay, and the retry runs. Given the job runs again after commit, then it stops at the state check (the rows are gone, the batch is PUBLISHED). | - | worker test |
| AC106 | BR43 | **[r2 new]** Given 30 failed logins with the identifier `MDL202612220001` from one IP, then the IP limit answers 429 as before; the rate-limit key uses the lower-case identifier, so `mdl202612220001` and `MDL202612220001` share one counter. | `/login` | service test |
| AC107 | BR33 | **[r2 new]** Given a row whose file number was taken by another employee after approve, then the batch is FAILED with `NUMBER_TAKEN`, nothing is created, and the other employee is unchanged. | - | worker test |
| AC108 | BR43, R1b | **[r2 new]** Given an imported account that still holds the default password and has the flag, then the login by number works and every route except the allowlist answers 403 `PASSWORD_CHANGE_REQUIRED` (as BR23). Mitigation tests of **[OPEN Q5]** follow its answer. | `/login` | service test |
| AC109 | BR26, BR27 | **[r2 new]** Given the template of version 2, then its header equals the 27 columns of BR26 in order, the required marks include `full_name`, `join_date`, `division`, `position`, `location_code`, `employee_type`, `work_arrangement`, `company_code` and the fields of `employee.required_fields`, and `email` and `employee_number` are optional. | `/employee/import` | service test + archtest |

QA scope of the import delta: black box AC46–AC109 (two companies, an uploader, an approver, an administrator, a clock); white box BR24–BR52. AC85–AC109 are r2 rows. Note: a 429 case is QA black box only (L190). A queued action answers 202 and the job status, not the service status (L358): approve answers 202 with `APPROVED` (queued; design correction D-A, see `### Import: design`).

### Import: abuse cases

| ID | Case | Attack | Expected result | Rule | Test | Status |
|---|---|---|---|---|---|---|
| AB14 | Approval without the key | An account without `employee:import:approve` approves a batch (also a holder of the upload key) | 403; the batch stays SUBMITTED. The uploader with the approve key may approve (accepted: RBAC only, Q3) | BR30, BR31 | AC60, AC62 | planned |
| AB15 | Tamper after review | Staged rows change between the approver's view and the approve | 409; nothing published | BR31 | AC65 | planned |
| AB16 | Formula injection | A cell starts with `=`, `+`, `-`, `@` | Row error; nothing staged as valid | BR28 | AC55 | planned |
| AB17 | Cross-company row | A row names a company outside the list; or reads another company's batch | Same error as an unknown code; 404 | BR25, BR30 | AC48, AC61 | planned |
| AB18 | Email enumeration through errors | The preview tells which emails exist in other companies | A duplicate row shows only for emails that exist; the message is the same for any company and holds no name or employee data | BR34 | AC71 | planned |
| AB19 | Mass assignment by columns | The file has `password`, `employee_number`, `state`, `account_id`, or a sensitive column | 400 with the header name | BR26 | AC49 | planned |
| AB20 | Privilege escalation by the file | A row picks a division and position whose Jabatan holds keys that the uploader lacks | Row error at preview; failure at publish | BR28, BR33 | AC56, AC70 | planned |
| AB21 | Double publish | Two approves, or a job retry | One publish; one employee per row | BR35 | AC74 | planned |
| AB22 | Oversize or slow file | A huge file (over 5 MiB) or 10,000 rows to exhaust memory and the counter lock **[r2 changed: 5 MiB, cap 1,000]** | 413 before row checks; row cap | BR24 | AC46, AC47 | planned |
| AB23 | Personal data left in staging | Rows stay forever **[r2 changed]** | Rows are deleted at the final state and after the 7-day expiry; the header stays; NIK and addresses never leave staging except into the employee record | BR36 | AC75 | planned |
| AB24 | Lockout abuse | Someone tries to reach the auto-disable of other accounts, or HR re-enables forever | Only the job disables; only `employee:manage` of the company re-enables; each is logged | BR37–BR39 | AC78, AC79 | planned |
| AB25 | **[r2 new]** Number takeover by file | A file row carries the number of another employee, or a number that has the shape of a future generated number, to block or hijack the sequence | An existing number is a DUPLICATE (skipped, nothing changes); a generated shape is an ERROR; the unique constraint and the generator skip are the last guards | BR42 | AC85, AC86 | planned |
| AB26 | **[r2 new]** Login by number against the shared default password | An attacker walks numbers (`MDL202612220001`, `…0002`, or sequential NIP) and logs in with the default password | Flagged accounts reach only the change-password allowlist (BR23); the IP and identifier rate limits apply; the risk stays open until the user answers **[OPEN Q5]** | BR43 | AC106, AC108 | planned (waits) |
| AB27 | **[r2 new]** Double import of rows without a number | The same file, rows with an empty `employee_number`, uploaded twice | Both uploads create the employees (accepted by the user: an empty cell is generated); the name and birth date WARNING is the only guard | BR34, BR42 | AC72 | accepted |
| AB28 | **[r2 new]** Sensitive data read by a viewer | A holder of `employee:read` reads NIK or addresses from the list, the detail, the import rows, the logs, or a notification | Masked NIK only; no address; reveal needs `employee:sensitive:read` and writes one line | BR44 | AC90, AC92 | planned |
| AB29 | **[r2 new]** Position flood | A file with hundreds of new position names, or typos, to fill the RBAC catalog | Only an uploader with both RBAC keys; at most `max_new_positions` per batch; a warning that the approver sees; zero keys on every new Jabatan | BR50 | AC96, AC97, AC98 | planned |
| AB30 | **[r2 new]** Placeholder email abuse | A person types `x@no-email.invalid` to make an account with no mailbox, or to take another placeholder | Every email field refuses the domain; a placeholder derives from the unique number | BR43 | AC88 | planned |
| AB31 | **[r2 new]** Resign rows as a back door | A resign row reactivates a person or makes an active login | The account is SUSPENDED with no period; no state moves except the one DRAFT → INACTIVE of the create | BR46 | AC95 | planned |

### Import: coverage

| # | Category | Status | Source |
|---|---|---|---|
| C1 | Problem and outcome | Clear | Import delta → problem; issue #18 |
| C2 | Actors, permissions, scope | Clear | BR25, BR30, BR31; ADR 0035; keys proposed per L243 (names are a design detail) |
| C3 | Scope and non-goals | Clear | Import non-goals; Q1, Q4 |
| C4 | Rules and examples | **Partial (r2)** | BR24–BR52 with AC46–AC109; r2 rows wait for Q5, Q6, Q7 |
| C5 | Data, lifecycle, delete strategy | Partial | Staging rows go at the final state (BR36, r2); the table design is in `data.md`. The flag columns of BR37 and BR39 are a design task. FAILED rows: Q6 |
| C6 | States and transitions | Clear | BR29 |
| C7 | UX flow and list mode | Clear | Wizard steps from the skill; Q7 (valid-value table on the import screen); Q8 (batch list paged, filters in the URL); screens go to `ui.md` |
| C8 | Edge, failure, abuse | Clear | AB14–AB24 |
| C9 | Integrations and background work | Clear | River jobs: publish (BR32), cleanup (BR36), auto-disable (BR37); retry safety BR33, BR35 |
| C10 | Non-functional, privacy, compliance | **Partial (r2)** | BR24, BR36, BR41, BR44; UU 27/2022 (Q7 legal check); login risk Q5 |
| C11 | Impact on modules and contract | **Clear (r2 widened)** | Import delta → affected; three new keys (`employee:import`, `employee:import:approve`, `employee:sensitive:read`); new paths in `employee.yaml`; changes in `auth`, `user`, `rbac`, `settings` (r2 section) |
| C12 | Terminology | Partial | New terms for `docs/product-context.md`: Batch import (Impor karyawan), Template impor, Akun dinonaktifkan karena password default. Added in a plan task |
| C13 | Completion signal | Clear | AC46–AC109 (AC83 and AC84 added by DESIGN review r1; AC85–AC109 added by r2) |

### Import: clarifications

#### Session 2026-12-22 (import)

User decisions on round 1 (2026-12-22). The assumptions A8, A9, A11, and A12 of the first draft are replaced by these decisions. Items still marked ASSUMPTION wait for round 2 or the Ready stop.

- Q1 → A: CSV only. The template download is CSV too (user, 2026-12-22).
- Q2 → A: publish behaves like the form, through the same create function: ACTIVE or PRE_ONBOARDING by join date, account rules of BR10. The approval is the gate: nothing exists before it (user, 2026-12-22). Reading of issue #18 "does not activate accounts automatically": no account is active before the approval.
- Q3 → A: the two-step flow stays (upload and preview, submit, approve or reject). Approval follows RBAC only: the account that uploaded a batch MAY approve it when it holds `employee:import:approve`. There is no rule that the approver differs from the uploader and no approval by two people. The activity log is the trail (user, 2026-12-22). No Settings workflow engine.
- Q4 → A: the match key is the login email. An existing email is DUPLIKAT and skipped; no update. The same name and birth date with a different email is a warning that the reviewer acknowledges. Any other validation error cancels the whole publish (user, 2026-12-22).
- Q5 → A: auto-disable after 30 days, counted from the day the account becomes ACTIVE with the flag; a Settings parameter; all flagged accounts (form and import); the account becomes SUSPENDED and its sessions are revoked; the employee stays ACTIVE; in-app and Web Push notification to the holders of `employee:manage` of the employee company; HR re-enables the account with a button on the employee detail (user, 2026-12-22).

- Decided by the user earlier (2026-12-22, hr-core): no password column; the default password from `NEW_ACCOUNT_DEFAULT_PASSWORD` with the flag; the number is generated (company code, join date, 4-digit sequence per company) and never imported.
- Decided by the user (2026-12-22, coordinator message): the template download is in scope from the start (BR27).
- Requested by the user (2026-12-22): automatic disable of accounts that never changed the default password (BR37–BR39).
- Note: the first draft numbered A8, A9, A11, and A12; the user decisions above replace them. A10 and A14 are replaced by Q6–Q8. The remaining ASSUMPTION rows (A13, A15, A16) keep their numbers.
- Q6 → A (user, 2026-12-22): the template is a CSV with the header row, a `#WAJIB/OPSIONAL` row, and a `#CONTOH` row. A row whose first cell starts with `#` is ignored by the parser and does not count (BR24, BR27).
- Q7 → A (user, 2026-12-22): a table of the valid master data values (companies, divisions, positions, locations, employee types, work arrangements) shows on the import screen, limited to the companies in the access list of the uploader. It reads the existing `/lookups`.
- Q8 → A (user, 2026-12-22): the batch list is paged; the filters state and uploader are in the URL.
- Q-import-scope → A (user, 2026-12-23): every holder of `employee:import` or `employee:import:approve` reads every batch of a company in the actor's company scope (out of scope: 404). Only the uploader continues, submits, or cancels a batch. BR30 and AC61 follow this answer (decision D-G).
- ASSUMPTION A13: `employee.import.max_rows` seed 500; `employee.import.retention_days` seed 30; `employee.password_change.deadline_days` seed 30 (user, Q5). All are Settings parameters, registered in the catalog by a seed (BR19 pattern). The 2 MiB size limit is a fixed security limit. [Guessing for the two import numbers]
- ASSUMPTION A15: one batch may hold several companies of the uploader's list; the approver needs access to all of them (BR31). [Guessing]
- ASSUMPTION A16: the staged rows live in a Postgres table, not in a Redis cache, because approval can wait for days. `ARC` confirms at design. [Likely]

### Import Ready

**Revision r2 (2026-12-23): the Ready below covers BR24–BR41 as r1 wrote them. The r2 rows (BR42–BR52 and the rows marked "r2 changed") have no Ready yet; the user gives it after the open questions Q5 to Q7.**

Ready: 2026-12-22, user (import delta). 18 rules (BR24–BR41), 37 examples at the Ready (AC46–AC82; AC83 and AC84 were added by DESIGN review r1), 11 abuse cases (AB14–AB24), 3 ASSUMPTION (A13, A15, A16). Rounds 1 and 2 (Q1–Q8) are user decisions.

SA hand-off: the import has screens (import wizard, batch list and detail, template download, valid-value table, re-enable button on the employee detail). `ui.md` is written in the design phase (`feature-design` step 6 part A); PRD row `ready`, Next `SA`. Open items for `ARC`: a staging table in Postgres (A16); one transaction for all rows and the counter row lock per company (Challenge item 4); the create variant that runs in a caller transaction (`createRecords`); the mark column and the "active since" column for BR37–BR39; the approve and import key names and levels; the row-limit, retention, and deadline parameters in the Settings catalog; the dependency on `feature/company-access-scope` for `activity-log`. SA roster for the design phase: doc author `claude:sonnet`, doc reviewer `codex:gpt-6-luna` (read-only).

### Import: design

Session scope: `module` (one module, `employee`; the Settings parameters are a delta in `settings`). Tier Full. The design follows `ui.md` first, then `api.md`, `data.md`, `flow.md`.

Approach: one staging table pair in Postgres, one River job that creates all rows in one transaction through the existing `createRecords`, two permission keys, and one account column pair for the password deadline. The reason: the rules ask for the same create function as the form (BR32), an approval that can wait for days (a Redis cache with a TTL does not fit, A16), and all-or-nothing (BR32). The alternative "one request per row with the form endpoint" fails BR32 (no single transaction) and the alternative "a bulk insert of employees without the create function" breaks DRY and BR10.

Design answers (user, 2026-12-22, design batch 1): screen structure = wizard (Unggah, Periksa, Ajukan) plus batch pages; entry = the menu "Lainnya" of `/employee`; warnings = one check for all; row table = paged, 25 per page, status tabs.

Design corrections and notes (found while designing; none changes the meaning of a rule):

| ID | Item | Decision |
|---|---|---|
| D-A | AC62 and the QA scope note said that approve answers 202 with state `PUBLISHING`. BR29 has the separate move APPROVED → PUBLISHING, made by the worker | Approve answers 202 with `APPROVED`. The text of AC62 and of the QA note is corrected above. The rule BR29 is unchanged |
| D-B | BR35 says that each created employee uses an idempotency key derived from batch id and row number | The outcome (a retry creates nothing twice) is kept. The guards are the batch state transition in the publish transaction and the partial unique index on `employee_import_rows.employee_id`, not a key row per employee (`flow.md` → Design note on BR35). `ARC` and the reviewer confirm |
| D-C | BR30 and BR40 say the approver reads every batch of its companies | A batch is visible to a reader only when every resolved company of its rows is in the reader's list; otherwise 404 (BR25, BR31). Stated in `api.md` |
| D-G | DESIGN review r1, finding d2-F1 (accepted by the orchestrator): the read scope of a batch | A holder of `employee:import` or `employee:import:approve` reads every batch in its company scope. Only the uploader continues, submits, or cancels a batch (403 for another account). The last sentence of BR30 and the example AC61 say that an importer without the approve key gets 404 for the batch of another uploader. The user confirmed this row on 2026-12-23; BR30 and AC61 now say the same |
| D-H | DESIGN review r1, finding d2-F2 | The batch page of someone else's STAGED batch is read-only with a notice; the wizard continue route shows not-found (AC83, AC84) |
| D-D | Q8 asks for a filter by uploader | The control is "Semua" or "Saya" (`uploader=me`). A choice of a named person needs a lookup of accounts and stays out of this job |
| D-E | BR27 does not fix the cell layout of the comment rows | The first cell of each comment row is `#` followed by the value for the first column: `#WAJIB` or `#OPSIONAL` (the mark of the first column), and `#MDL` (the example of the first column). The other cells hold the mark or the example of their own column. Row 1 is the header row (`ui.md`, `api.md`) |
| D-F | The columns for the deadline (`default_password_since`, `locked_for_default_password_at`) | Two nullable columns on `accounts` with CHECK constraints (`data.md`). The employee state change to ACTIVE leaves a locked account SUSPENDED (AC80); this changes the account effect table of BR12 for that one case. The README rows BR12 and AC19–AC21 stay true for an account without the mark |

### Import: SOP decisions

| Rule | Decision | Reason |
|---|---|---|
| D09 | Deviation: the publish loop calls `createRecords` once per row. Resolved ids come from the staging, so no master data query runs in the loop | BR32 needs the one create function; the cap and the job context bound the cost. An estimate, hard limits, the fallback, and an early measurement task are in `flow.md` rules 6 to 9 |
| D11 | Batches never deleted; **[r2 changed]** rows hard deleted in the transaction of the final state (PUBLISHED, REJECTED, CANCELLED, EXPIRED) and after `employee.import.expiry_days` (seed 7) for an idle batch | BR36, S17 |
| D12 | Every batch move is a conditional UPDATE on the current status; the account lock is a conditional UPDATE | BR29, BR37 |
| D13 | CHECK constraints tie counters, status, and error rows; partial unique index on `employee_id`; CHECKs for the two account columns | `data.md` |
| D14 | Lock step 0 (batch row) before every other step; companies and counters in ascending id | `flow.md` → Lock order of the import |
| H06 | Additive contract changes only (`account.locked_for_default_password`, `password_change_due_at`, new paths) | `api.md` |
| J02, J03, J04, J09 | Publish job inserted with `InsertTx`, unique by batch id, args hold the batch id; periodic jobs have fixed ids and run on `Asia/Jakarta` time | `flow.md` |
| J10 | The result of the publish lives in the batch row (counts, failed row, failed code), not in the River job | `data.md` |
| S01, S05 | Two keys; the batch scope is every resolved company in the actor's list; out of scope is 404 | BR25, BR30 |
| S02 | One activity line per step and per job run; no cell value, no email | BR41 |
| S06, S19 | Upload with its own **5 MiB** limit (r2) in `uploadPaths`; text type check; random names are not needed because the file is not stored | BR24 |
| S11 | No `idempotency_key` on the import calls: each write is a state transition with a conditional UPDATE, so a replay answers 409. No replay of a first result is promised | BR35, L363 |
| S14 | Approval is by key only; no separation of uploader and approver (user decision Q3). The log is the trail | Q3 |
| S18 | The template download is a fixed file with no row data; the formula-escaping rule applies to the upload (BR28), not to an export | BR27, BR28 |
| S25 | One hash of the default password for every account of a batch | `flow.md` rule 3, R1 |

### Import revision r2 (2026-12-23, legacy review)

Why: the owner named the legacy HRIS repository as the reference for business rules. The user took 12 decisions on 2026-12-23 and answered four questions the same day. The Ready of 2026-12-22 is **not** valid for the rows marked r2; the user gives a new Ready after the open questions below. The build is paused. Rows are marked in place ("r2 changed", "r2 new").

| # | User decision (2026-12-23) | Rules and docs |
|---|---|---|
| 1 | The employee number: the Talenta NIP IS the employee number (changed by the answer to Q4: no separate NIP column). A row with a number stores it; an empty cell, and every form create, gets a generated number. The duplicate key is the employee number | BR42, BR34, BR3 (note); `data.md`; `api.md` |
| 2 | Email is optional (import and form). Login accepts the email or the employee number (answer Q2 = B, sub-answer 1; the Talenta NIP is the number, so there are two kinds). A placeholder email keeps `accounts.email` `NOT NULL` | BR43, BR9, BR10; `api.md` → other modules |
| 3 | Default password and the must-change flow stay as in hr-core | BR10, BR23, BR37; risk R1b: OPEN Q5 |
| 4 | Two-step flow STAGED → SUBMITTED → APPROVED, RBAC only | BR29, BR31 (unchanged) |
| 5 | All legacy employee columns; NIK and addresses are sensitive (answer Q3 = A) | BR44, BR49, BR20 |
| 6 | Own template and the Talenta export (35 columns), detected by header, with a value table | BR45; tables below |
| 7 | 1,000 rows and 5 MiB; River publish; T10 measured again at 1,000 | BR24, BR52; `flow.md` rules 6–9 |
| 8 | Jabatan not found: the import creates the position and a Jabatan with zero keys in an existing division (answer Q1 = B) | BR50 |
| 9 | Staged rows deleted at PUBLISHED, REJECTED, CANCELLED, EXPIRED; expiry after 7 days | BR36, BR29; FAILED: OPEN Q6 |
| 10 | A row with a Resign Date is imported as INACTIVE | BR46, BR5 |
| 11 | Tidy names; the preview shows the tidied name | BR47 |
| 12 | A phone cell may start with `+` (digits only after it); every other text column keeps the formula rule | BR48, BR28 |

Rows of the built core module that r2 changes (all `planned`; the status of the old row says `implemented`): BR3 (note), BR5 (DRAFT → INACTIVE, import only), BR9 (the login email leaves the always-required list), BR10 (placeholder, no email check without email), BR20 (NIK is allowed). The form "Buat Karyawan" changes in one place: the email field is optional (`ui.md`). The code that this touches is built: the tasks of the plan that must change are listed in the hand-off report of this revision.

Cross-module and security changes of r2 (each one is named in the rule that holds it):

| Change | Module | Kind | Rule |
|---|---|---|---|
| Login by identifier (email or employee number), a `login_identifiers` table with a unique key, new rate-limit key | `auth`, `platform/accountadmin`, `user` | cross-module, **security** | BR43 |
| Placeholder email, the domain `no-email.invalid` refused in every email field | `employee`, `user`, `me`, `auth` | cross-module | BR43 |
| A position and a Jabatan with no key are created by the import; the create code of `rbac` moves to shared `platform/` code | `rbac`, `employee`, `platform` | cross-module, **security** | BR50 |
| New key `employee:sensitive:read`; the reveal call; masked NIK | `employee`, `rbac` (permission catalog) | **security** | BR44 |
| A file number replaces the generated number for a row; the format CHECK of `employee_number` is relaxed | `employee` | data integrity | BR42 |
| New Settings parameters and one renamed (settings delta) | `settings` | config | `settings/README.md` |

Talenta export: the 35 headers, in this order, and where each goes (BR45). "Discard" means the cell is read and thrown away: it is never staged, logged, or returned.

| # | Talenta header | Goes to |
|---|---|---|
| 1 | Employee ID | `employee_number` (BR42) |
| 2 | Full Name | `full_name` (tidied) |
| 3 | Organization | `division` (must exist) |
| 4 | Job Position | `position` (BR50) |
| 5 | Job Level | `job_level` |
| 6 | Join Date | `join_date` |
| 7 | Resign Date | `resign_date` (BR46) |
| 8 | Status Employee | `employee_type` (name or code of a reference item; a miss is an ERROR) |
| 9 | Email | `email` |
| 10 | Birth Date | `birth_date` |
| 11 | Age | discard |
| 12 | Birth Place | `birth_place` (tidied) |
| 13 | Citizen ID Address | `address_id_card` |
| 14 | Residential Address | `address_residential` |
| 15–22 | NPWP, PTKP Status, Employee Tax Status, Bank Name, Bank Account, Bank Account Holder, BPJS Ketenagakerjaan, BPJS Kesehatan | discard (financial; legacy OD-06) |
| 23 | NIK (NPWP 16 Digit) | `nik` |
| 24 | Mobile Phone | `phone` |
| 25 | Phone | discard (HRIS keeps one personal phone) [Guessing: the owner may want it kept] |
| 26 | Branch Name | `location_code` (location name or code inside the company) |
| 27 | Religion | `religion` |
| 28 | Gender | `gender` |
| 29 | Marital Status | `marital_status` |
| 30 | Blood Type | `blood_type` |
| 31 | Nationality Code | discard (the owner did not list it) |
| 32 | Length Of Service | discard (derived) |
| 33 | Manager | `manager_number` (BR51) |
| 34 | Grade | `grade` |
| 35 | Class | `employee_class` |

Value table (the same text rules as the legacy PRD §3.2; match without case, edge spaces, and double spaces; text outside the table gives a WARNING and an empty field). The lists are fixed in code, like gender.

| Stored value | Texts that map to it |
|---|---|
| ISLAM | Islam, Muslim, Moslem |
| CHRISTIAN | Kristen, Protestan, Christian, Protestant |
| CATHOLIC | Katolik, Catholic |
| HINDU | Hindu |
| BUDDHIST | Buddha, Budha, Buddhist |
| CONFUCIAN | Konghucu, Khonghucu, Confucius |
| OTHER | Lainnya, Other, Others |
| MALE | Laki-laki, Laki laki, Pria, Male |
| FEMALE | Perempuan, Wanita, Female |
| SINGLE | Belum menikah, Belum kawin, Lajang, Single |
| MARRIED | Menikah, Kawin, Married |
| DIVORCED | Cerai hidup, Divorced |
| WIDOWED | Cerai mati, Widow, Widower, Widowed |
| A, B, AB, O | The same letters; a trailing `+` or `-` is dropped |

Status Employee has no fixed table: the deployment names its employee types (Settings reference list `employee_type`, no seed), and the import matches the name or code (no hard-coded business value; user rule "tanpa hardcode"). A deployment whose type names differ from Talenta edits the file or its type names. Open item for `ARC`: an alias parameter if that proves too hard.

### Import: clarifications, session 2026-12-23 (r2)

- User decisions 1–12 above (the orchestrator relayed them; decision 12 is the orchestrator's technical rule).
- Q1 → B (user): create the position and the Jabatan with zero keys in an existing division. BR50.
- Q2 → B, sub-answer 1 (user): placeholder email; `accounts.email` stays `NOT NULL`; login through `login_identifiers`; the form also takes an empty email. BR43.
- Q3 → A (user): plain columns, masking, the key `employee:sensitive:read`, one activity line per reveal, no sensitive value in logs, exports, notifications, or issue messages. BR44.
- Q4 → changed decision 1 (user text: "NIP Talenta ... menggantikan No induk karyawan ... if kosong atau baru ... generate saja"): no NIP column; the NIP is the employee number. The collision rule is mine (BR42 items 3 and 4: a refusal of the generated shape, and the unique constraint with a generator skip). No material choice remains for it.
- Not asked, decided in the design (the owner can change them): Talenta "Phone" is discarded; nationality is not stored; the manager that is a row of the same file is not resolved (BR51); the reason of the INACTIVE history row is `EMPLOYEE_CREATED` (no new seed row); the cap `max_new_positions` (BR50); the template has 27 columns (no `job_title`, because the position is created, not noted).

## Open questions

The user answers of 2026-12-23 closed Q1 to Q4. These remain; the coordinator was not available to ask them, so **no choice is made** and every rule below waits for the answer:

| ID | Question | Options (recommendation first) | Blocks |
|---|---|---|---|
| Q5 | R1b: login by employee number plus one shared default password. Numbers are guessable (`MDL202612220001`, sequential Talenta NIP). An attacker who walks numbers reaches any imported account that has not changed its password yet. The 30-day deadline (BR37) is the only limit today [Likely: the real exposure is the first days after an import] | A (recommended): accept the risk with monitoring: an activity line and a notification to `employee:manage` holders when one IP fails on many identifiers, and a shorter deadline for the imported accounts (a second parameter). B: a flagged account may log in only with its real email; an account without email logs in by number only. C: accept as is (R1 text extended) | BR43, AB26, AC108 |
| Q6 | FAILED batch: the user listed PUBLISHED, REJECTED, CANCELLED, EXPIRED for the row delete, not FAILED. FAILED is final and is never retried | A (recommended): delete the rows with the same rule as the others (personal data, no further use; the uploader uploads the file again). B: keep the rows until the expiry of 7 days (an HR user can read what failed; the failed row number and code already show) | BR29, BR36, AC104 |
| Q7 | Legal check of BR44 (UU 27/2022 article numbers, retention of NIK, the status of blood type and religion) | A (recommended): the owner or Legal reviews before production; the design holds one constant list for the sensitive set. B: no review in this job | BR44 |

Points for `ARC` and the DESIGN review (not questions to the user): D-B (BR35 key); the D09 deviation and the time of 1,000 rows in one transaction (`flow.md`); the form fields for the number and the email later; how HR sets a real email on a placeholder account (BR43); the lock window of `DIVISION_TREE` and `POSITION_ORDER` in the publish (BR50); `is_cross_division` default of a created position (BR50); the sensitive set constant (BR44); the manager that is a row of the same file (BR51); the alias parameter for employee types.

## Open items (known gaps, status `not implemented`)

These gaps exist in the built code. No task covers them yet.

| Gap | Module | Status |
|---|---|---|
| The 90-day hard delete of `employee_create_requests` has no task (`data.md` → Delete strategy). The same gap holds for `contract_expiry_notices` and `organization_requests` of `organization` | `employee`, `organization` | not implemented |
