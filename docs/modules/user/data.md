# User — Data

Delta for the company access scope. The schema source is the goose files in `apps/api/migrations/` and the sqlc queries
(`apps/api/internal/modules/user/queries.sql`, `apps/api/internal/platform/db/queries.sql`). This job adds **no table, column,
or index to the account side**: `account_companies` already exists (`apps/api/migrations/00003_settings.sql:38-48`) and
holds the company access list. The only schema change of the job is on `logging_activities`
([`activity-log` data](../activity-log/data.md)). Every item is `implemented`.

## Model

```mermaid
erDiagram
    ACCOUNTS ||--o{ ACCOUNT_COMPANIES : "access list"
    COMPANIES ||--o{ ACCOUNT_COMPANIES : "granted to"
    ACCOUNTS }o--|| ROLES : holds
    ROLES }o--|| POSITIONS : has
    EMPLOYEES |o--o| ACCOUNTS : owns
```

## Tables

| Table | Purpose in this job | Key constraints | Indexes | Migration file | Status |
|---|---|---|---|---|---|
| `account_companies` | The scope source. Read by `rbac.CompanyScope` and by every filter below | `PRIMARY KEY (account_id, company_id)`; FK account `ON DELETE CASCADE`; FK company `ON DELETE RESTRICT` | `PRIMARY KEY`, `(company_id)` | `00003_settings.sql` (exists) | implemented |

No change to `accounts`, `roles`, `positions`, `users`, or `employees`.

## Queries

| Query (sqlc name) | Used by | Notes (lock, join, page) | Status |
|---|---|---|---|
| `ListUsers`, `CountUsers` (change) | user list | New params `scope_all bool`, `company_ids text[]`, `without_company bool`. Predicate for a non-all actor: the account has a row in `account_companies` with `company_id = ANY(company_ids)`, its Role holds no `company:access:all`, and its Position is not a system one. `without_company`: no `account_companies` row, no all-key, not a system Position. `company_count` is a scalar subquery limited to the scope. Same `WHERE` in rows and count (BR12 pattern) | implemented |
| `GetUser` (change) | detail, mutations | Same predicate with `id`; no row answers 404 | implemented |
| `ListActAsEligibleIDs` (change) | list flags | Adds the scope predicate of BR5 (see below) | implemented |
| `FindActAsTarget` (change, `platform/db/queries.sql`) | act-as start, resume, and every act-as request (act-as BR10) | Adds the same predicate; one query stays one query | implemented |
| `ListRbacAccounts`, `CountRbacAccounts` (change, module `rbac`) | Akun section | The same predicate; developer rows leave for a non-system actor | implemented |
| `ListRoles` (change, module `rbac`) | Jabatan list | `account_count` subquery limited to the scope | implemented |
| `ReadCompanyScope` (exists) | `rbac.CompanyScope` | One indexed read per request that needs the scope | implemented |
| `ListCompanyActiveByIds` (new copy in `platform/db/queries.sql`) | `platform/rbac` check "company ids are assignable", used by user create | Exists today only in `modules/rbac/queries.sql:349`. A module never imports another module (A02), so the second user (`user`) takes the shared place and `rbac` switches to it in the same change (DRY, second use) | implemented |
| `InsertAccountCompanies` (new copy in `platform/accountadmin/queries.sql`) | `accountadmin.InsertCompanies`, used by user create | Exists today in `modules/rbac/queries.sql:361`; `modules/employee/queries.sql:52` inserts one company by its own query and stays (surgical change). One statement, `unnest` of the ids, no loop (N+1) | implemented |

The act-as predicate (BR5) for a target `t` and an actor scope: `scope_all`, or (the target has at least one
`account_companies` row, and no row of the target has `company_id` outside `company_ids`, and the target Role holds no
`company:access:all`). A target with an empty list is therefore not a target of a non-all actor, and BR1 and BR5 agree.

## Normalization

No new table. The company of an account is stored once, in `account_companies` (BCNF: key `(account_id, company_id)`, no
other column). The log row stores its company as a copy at write time (`activity-log` data).

## Delete strategy (D11)

No change. An account stays a hard delete (`DELETE /users/{id}/hard`); its `account_companies` rows go with it
(`ON DELETE CASCADE`). The log rows of the account stay (they hold the email, not the id).

## Data rules

- The list of an account has no CHECK that forbids an inactive company. The service refuses a new link to an inactive
  company (422) and keeps an existing one (`rbac` precedent `assertCompaniesAssignable`).
- A hard delete of a company is refused while any `account_companies` row points to it (`ON DELETE RESTRICT`). The log
  keeps no foreign key to a company (`activity-log` data), so a company deletion never needs a log update.
- Accounts that exist before the release keep an empty list. No migration fills it (BR7, ASSUMPTION A1).

## Delta 2026-12-24: links (implemented)

`user` owns no new table. The table `account_links` and the column `accounts.activated_at` are described in [`auth/data.md`](../auth/data.md) → "Account links". The `user` list and detail queries read the latest link state of each
account through the shared `platform/accountlink` read (one lateral join, one row per account, no N+1). The phone of the WhatsApp button is `users.phone`.
The `user` query `UpdateAccountPassword` belongs to the `user` store, so the redeem (in `platform/accountlink`) and `me/password` cannot share it: `me` already has its own `SetAccountPassword` (`me/profile.go:192`), and the redeem gets a platform function (`auth/api.md` → Removed endpoints). The function `resetPassword`, its caller, and the `user` query go when this was the last caller (A04, A08; aa-s3-F7).
