# Employee — Flow

Every item is `implemented`. Rules: [README](README.md) (BR, AC). Endpoints: [api.md](api.md). Tables: [data.md](data.md).

## State machine (BR5, BR12)

```mermaid
stateDiagram-v2
    [*] --> DRAFT
    DRAFT --> PRE_ONBOARDING: create, join date in the future
    DRAFT --> ACTIVE: create, join date today or past
    DRAFT --> CANCELLED
    PRE_ONBOARDING --> ACTIVE: start job on join date
    PRE_ONBOARDING --> CANCELLED
    ACTIVE --> SUSPENDED
    ACTIVE --> OFFBOARDING
    SUSPENDED --> ACTIVE
    SUSPENDED --> OFFBOARDING
    OFFBOARDING --> INACTIVE
```

The form never leaves a record in DRAFT. The create function writes the first history row (`DRAFT` to the first state) in the same transaction.

| From → To | Actor | Account effect | Sessions |
|---|---|---|---|
| DRAFT → PRE_ONBOARDING | create function | Account created `PENDING`, flag `must_change_password` = true | none |
| DRAFT → ACTIVE | create function | Account created `ACTIVE`, flag = true | none |
| PRE_ONBOARDING → ACTIVE | start job, or HR | Account set `ACTIVE`; required fields re-checked (BR9) | none |
| PRE_ONBOARDING → CANCELLED | HR | Account deleted (BR12) | none |
| ACTIVE → SUSPENDED / OFFBOARDING | HR | Account set `SUSPENDED` | revoked |
| SUSPENDED → ACTIVE | HR | Account set `ACTIVE`, no password input | none |
| SUSPENDED → OFFBOARDING | HR | Account stays suspended | none |
| OFFBOARDING → INACTIVE | HR | Account stays suspended | none |

The two job-owned moves use the reason item `START_DATE`. The first history row of a create (`DRAFT` to the first state) uses the reason item `EMPLOYEE_CREATED` (migration `00010`, `data.md`). An HR move needs a reason (BR6). A self state change gives 403 (BR16).

## Business date

The business date is "today" in the zone `BUSINESS_TIME_ZONE` (process configuration, default `Asia/Jakarta`). The list, the detail, the edit, `GET /api/app/employee/form-config`, and the daily jobs read it in that zone. A create reads it in the time zone of the chosen first location: this decides ACTIVE or PRE_ONBOARDING and the date part of the number. Settings values that a write reads (priority, backdate limit, fixed-term cap) use the business date of the write, not the start date of the assignment.

## Create sequence (BR8, BR10, BR11)

```mermaid
sequenceDiagram
    participant HR as HR user
    participant API as POST /employees
    participant DB as Postgres
    HR->>API: body + idempotency_key
    API->>DB: BEGIN (db.InTx)
    API->>DB: 1. request lock (advisory xact lock on actor + key); waits if the first request still runs
    API->>DB: read employee_create_requests (actor, key)
    alt row exists, same hash
        API->>DB: COMMIT (nothing written)
        API-->>HR: replay of the committed result (201, same body)
    else row exists, other hash
        API->>DB: ROLLBACK
        API-->>HR: 409 IDEMPOTENCY_KEY_REUSED
    else no row
        API->>DB: check company scope
        API->>DB: 5. RBAC_GRANT lock, assignable Jabatan check (organization BR13)
        API->>DB: read company code (companies.code, plain read)
        API->>DB: 6. counter upsert (employee_number_counters of the company; row lock until COMMIT)
        API->>DB: format number: code + join date YYYYMMDD + sequence padded to the width (422 EMPLOYEE_NUMBER_EXHAUSTED on overflow, rollback)
        API->>DB: accountadmin.Create (hash default password, flag true; new account, no contention)
        API->>DB: INSERT employee with the number (new row, no contention; step 3 is this insert)
        API->>DB: INSERT profile, company access row, status history
        API->>DB: placement.CreatePrimary (first assignment)
        API->>DB: INSERT employee_create_requests (key, hash, employee id)
        API->>DB: COMMIT
        API-->>HR: 201 (no password in the body)
    end
```

The key row is inserted in the same transaction as every create record. A failed create rolls back all of it, so no key row remains and a retry runs as a new request. A replay reads only a committed row. A parallel request with the same key waits on step 1, then finds the committed row and replays it.

## Lock order (D14, one order for every employee and assignment transaction)

Every transaction of `employee` and `organization` that takes more than one lock takes them in this order. It also holds for the Jabatan job. [`organization/flow.md`](../organization/flow.md) cites this section.

| Step | Lock | Taken by |
|---|---|---|
| 1 | Request lock (advisory xact lock on actor + idempotency key) | create employee, add assignment, add contract |
| 2 | Company advisory lock (manager cycle check) | add assignment with a manager |
| 3 | Employee row (`FOR UPDATE`) | state change, add assignment, add contract, start job, Jabatan job |
| 4 | Account session lock of the employee account | state change (suspend), Jabatan change |
| 5 | `RBAC_GRANT` | create, Jabatan change |
| 6 | Number counter row of the company (`employee_number_counters`, locked by the upsert) | create only |

Step 6 is the last step and only the create transaction takes it. The counter row is held until COMMIT. A second create of the same company waits on it after it took steps 1 and 5 in ascending order. The holder of the counter row needs no lock of steps 1 to 5 any more, so it always finishes and releases the row. No transaction takes a lower step after step 6, so no wait cycle can form. Creates of two companies use two counter rows and do not wait on each other for the number.

The User menu takes only steps 4 and 5 in that same relative order, so it cannot deadlock with these transactions. The create transaction skips step 4 on purpose: the account is new in the same transaction, so it has no session and no other transaction can hold its session lock. The create path takes step 1, then step 5 (`RBAC_GRANT`, before `accountadmin.Create`). The new employee row is also uncontended, so step 3 is the insert itself. Every other transaction keeps the full order, steps 1 to 5 in ascending order, for the steps it needs.

## Restricted session (BR23)

1. The account logs in with the default password. The login answer holds `must_change_password: true`.
2. `RequireActive` reads the flag with the account status. A true flag gives 403 `PASSWORD_CHANGE_REQUIRED` on every route except an allowlist: change password, own profile, refresh, logout.
3. The BFF sends the browser to `/me/change-password`.
4. `PATCH /api/app/me/password` clears the flag, revokes the other sessions, and writes the log line "password changed at first login".

A missing allowlist entry fails closed. A new route is blocked until someone adds it on purpose.

## Jobs

| Job | Schedule | Work | Idempotency |
|---|---|---|---|
| `employee-start` | daily, `BUSINESS_TIME_ZONE` (default `Asia/Jakarta`), fixed periodic ID | Select `PRE_ONBOARDING` rows with `join_date <= today`. For each, one transaction: conditional UPDATE, account `ACTIVE`, history row `START_DATE`. A row that fails the BR9 check stays and gets a log line | The conditional UPDATE (D12) makes a rerun safe |

## Cross-module calls

| Caller | Callee | Rule |
|---|---|---|
| `employee` | `platform/accountadmin` (create, set status, delete, revoke) | A02: the module imports shared code, never `user` |
| `employee` | `platform/placement` (first primary assignment, Jabatan resolve) | Shared with `organization` |
| `user` | `platform/accountadmin` | Role, status, and delete answer 409 `ACCOUNT_MANAGED_BY_EMPLOYEE` for a linked account (BR13) |
| `auth`, `me` | `accounts.must_change_password` | Expose the flag; the password change clears it |

The caller passes `store.DBTX`; the shared code never opens its own transaction (A08).
