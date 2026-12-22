# Employee — Flow

Every item is `planned`. Rules: [README](README.md) (BR, AC). Endpoints: [api.md](api.md). Tables: [data.md](data.md).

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

The two job-owned moves use the reason item `START_DATE`. An HR move needs a reason (BR6). A self state change gives 403 (BR16).

## Create sequence (BR8, BR10, BR11)

```mermaid
sequenceDiagram
    participant HR as HR user
    participant API as POST /employees
    participant DB as Postgres
    HR->>API: body + idempotency_key
    API->>DB: INSERT employee_create_requests ON CONFLICT DO NOTHING
    alt key exists, same hash
        API-->>HR: stored result (201 replay)
    else key exists, other hash
        API-->>HR: 409 IDEMPOTENCY_KEY_REUSED
    else new key
        API->>DB: BEGIN (db.InTx)
        API->>DB: check company scope, assignable Jabatan (organization BR13)
        API->>DB: nextval(employee_number_seq)
        API->>DB: accountadmin.Create (hash default password, flag true)
        API->>DB: INSERT employee, profile, company access row
        API->>DB: placement.CreatePrimary (first assignment)
        API->>DB: INSERT status history
        API->>DB: COMMIT
        API-->>HR: 201 (no password in the body)
    end
```

Lock order (D14): account session lock, then `RBAC_GRANT`, then the employee row. The create path locks only the first two, because the employee row is new.

## Restricted session (BR23)

1. The account logs in with the default password. The login answer holds `must_change_password: true`.
2. `RequireActive` reads the flag with the account status. A true flag gives 403 `PASSWORD_CHANGE_REQUIRED` on every route except an allowlist: change password, own profile, refresh, logout.
3. The BFF sends the browser to `/change-password`.
4. `PATCH /api/app/me/password` clears the flag, revokes the other sessions, and writes the log line "password changed at first login".

A missing allowlist entry fails closed. A new route is blocked until someone adds it on purpose.

## Jobs

| Job | Schedule | Work | Idempotency |
|---|---|---|---|
| `employee-start` | daily, `Asia/Jakarta`, fixed periodic ID | Select `PRE_ONBOARDING` rows with `join_date <= today`. For each, one transaction: conditional UPDATE, account `ACTIVE`, history row `START_DATE`. A row that fails the BR9 check stays and gets a log line | The conditional UPDATE (D12) makes a rerun safe |

## Cross-module calls

| Caller | Callee | Rule |
|---|---|---|
| `employee` | `platform/accountadmin` (create, set status, delete, revoke) | A02: the module imports shared code, never `user` |
| `employee` | `platform/placement` (first primary assignment, Jabatan resolve) | Shared with `organization` |
| `user` | `platform/accountadmin` | Role, status, and delete answer 409 `ACCOUNT_MANAGED_BY_EMPLOYEE` for a linked account (BR13) |
| `auth`, `me` | `accounts.must_change_password` | Expose the flag; the password change clears it |

The caller passes `store.DBTX`; the shared code never opens its own transaction (A08).
