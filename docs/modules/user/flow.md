# User — Flows

Delta for the company access scope. The flows of the module `user` that this job changes. Cross-module calls are listed
here because `user` is the calling module. Every item is `implemented`. No River job is added or changed. No new advisory
lock namespace is added; the registry (`.agents/skills/backend-database/references/queries.md` → Lock namespace registry)
stays as it is.

## Read scope on a request

```mermaid
sequenceDiagram
    participant W as apps/web (BFF)
    participant A as apps/api
    participant D as Postgres
    W->>A: GET /api/app/users with the BFF credential
    A->>A: Authenticate, RequireActive, RequirePerm user:read, Validate
    A->>D: rbac.CompanyScope(actor): all-key check, else ReadCompanyScope
    A->>D: ListUsers and CountUsers with scope_all and company_ids
    A-->>W: 200 rows inside the scope
```

The scope is read on each request and never from the token. In an act-as session `auth.User` holds the target, so the
scope is the one of the target (ADR 0035 point 4).

## Create an account (BR3)

```mermaid
sequenceDiagram
    participant A as service createUser
    participant D as Postgres (one db.InTx)
    A->>A: hash the password (outside the transaction, as today)
    A->>D: begin
    A->>D: accountadmin.LockRbacGrant (existing RBAC_GRANT lock, first write step)
    A->>D: CompanyScope(actor) in the same transaction
    A->>A: company ids outside the scope then 404, empty list for a non-all actor then 422
    A->>D: AssertRoleAssignable (existing S2-F2)
    A->>D: accountadmin.Create, InsertUserProfile, accountadmin.InsertCompanies (one statement)
    A->>D: activity log rows, one per company (activity-log BR-L1), same transaction
    A->>D: commit
```

- Locks, in order: `RBAC_GRANT` (exists, registry `7_301_003`). The new account has no other writer, so the company
  insert needs no extra lock. The FK to `companies` takes a key share on each company row, so a hard delete of a company
  waits for the commit.
- Order of the failures: 403 (key), 422 (shape), 404 (company outside the scope), 422 (empty list), 403 (S2-F2), 409 (email).
- A failure after the account insert rolls back the account, the profile, the list, and the log rows (AC9).
- Cleanup: none; no side effect leaves the transaction.
- The shared create function of `employee` (`accountadmin.Create`) is unchanged. `employee` keeps its own list insert
  (BR15 of `employee`).

## Hard delete of an account (BR2)

`DELETE /api/app/users/{id}/hard` (`hardDelete`, `apps/api/internal/modules/user/service.go`) reads the target with the
same scope predicate as `GetUser`, inside the transaction of the service, before any delete. The order inside the
transaction: the existing locks, then the scope read of the actor (`rbac.CompanyScope`), then `GetUser` for the target
with the scope predicate. No row answers 404 with the text of a missing account, and the transaction ends with no change.
A row in scope goes on to the existing checks (S2-F2, the protected-target rule, the self rule, the employee-owned rule)
and then to the delete. The log row of the delete carries the companies the account held (`activity-log` flow, writers).
The same order holds for every other mutation route of `user` (profile, role, status, reset-password, act-as grant); the
delete is named here because it is the only one that removes the row that the scope check reads.

## Act-as eligibility (BR5)

```mermaid
sequenceDiagram
    participant G as Guard (every request with an act-as token)
    participant D as Postgres
    G->>D: read the actor own scope (CompanyScope of the real actor)
    G->>D: FindActAsTarget with the scope predicate (act-as BR10 check)
    D-->>G: the target, or no row
    G->>G: no row then end the session, answer as today
```

- The real actor is `auth.User.Act`; the scope for this check is the **actor** scope, not the target scope. The rest of
  the request uses the target scope.
- Cost: one extra indexed read of `account_companies` per act-as request. A non-act-as request does not pay it.
- A change of the target list that moves it outside the actor scope ends the session on the next request (the same path
  as a revoked grant).
- `docs/modules/act-as/` needs a delta for BR4, BR5, BR10 and its `api.md`. This job does not write it (ownership). The
  plan has a docs task for it.

## Release step for old accounts (BR7)

Scope: accounts with an empty list, except system accounts, developer accounts, and accounts that hold `company:access:all`
(the set of the filter "Tanpa perusahaan", BR11).

| Step | Who | Check |
|---|---|---|
| 1 | The system account | Names at least one holder of `company:access:all` (a group administrator) before the release. A system position already covers this |
| 2 | The group administrator | Opens `/user`, picks the filter "Tanpa perusahaan", and sets the list of each account in "Akses Perusahaan" (module `rbac`) |
| 3 | The group administrator | Done criterion: the filter "Tanpa perusahaan" shows 0 rows (AC24). Only then do the administrators of other companies start |
| After release (follow-up, not part of done) | The group administrator | Asks each company administrator to confirm the list at the first login |

Until step 2, a non-all administrator with an empty list sees no account and no log row. The release note says so. The
count of accounts with an empty list is read from the development data in the plan (A4, L552).

## Cross-module calls

| Caller | Called | Why |
|---|---|---|
| `user` | `platform/rbac` (`CompanyScope`, "company ids assignable") | scope on every route; create check |
| `user` | `platform/accountadmin` (`InsertCompanies`, new) | list insert on create |
| `user` | `platform/activity` (`LogTxCompanies`, new) | one log row per company ([`activity-log` flow](../activity-log/flow.md)) |
| `platform/rbac` (`FindActAsTarget`) | `platform/db` | scope predicate |

## Delta 2026-12-24: links (planned)

The issue, the void, and the redeem flows are in [`auth/flow.md`](../auth/flow.md) → "Account links". The `user` part:

| Caller → callee | Trigger | Lock | Notes |
|---|---|---|---|
| `user` handler → `platform/accountlink` (issue, void) | `POST` and `DELETE /users/{id}/access-link` | `RBAC_GRANT` is **not** taken (no role change); the account session lock only (step 4), after the scope and protected-target checks of `user` | the order of checks: key 403, own account 403, scope 404, employee-owned 409, state 409 |
| `user` create → `platform/accountadmin` | `POST /users` | as today | passes `MustChangePassword: true` (UA-BR1); the 30-day deadline of employee BR37 counts the account |

The old `resetPassword` function and its flow (typed hash, `ResetSessions`) are removed. The redeem calls the same `ResetSessions` (`PASSWORD_RESET`).
