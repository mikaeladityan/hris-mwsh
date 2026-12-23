# Act-as — Data

Source of truth after migration: the goose files in `apps/api/migrations/` (table `act_as_grant_divisions`
in `00001_hris_init.sql`) and the `queries.sql` of each module. This file shows the model and the decisions, not every column
type.

## Model

```mermaid
erDiagram
    ACCOUNT ||--o{ ACT_AS_GRANT_DIVISION : "is granted"
    DIVISION ||--o{ ACT_AS_GRANT_DIVISION : "is covered by"
    ACT_AS_GRANT_DIVISION {
        string account_id PK
        string division_id PK
        string granted_by
        datetime created_at
    }
```

A grant (BR2) is the set of `ActAsGrantDivision` rows of one account. An account without rows
has no grant.

## Models

| Prisma model (table) | Purpose | Key constraints | Indexes | Status |
|---|---|---|---|---|
| `ActAsGrantDivision` (`act_as_grant_divisions`) | One granted Division of one grantee | `@@id([account_id, division_id])`; FK `account_id` → `accounts` `onDelete: Cascade`; FK `division_id` → `divisions` `onDelete: Cascade` | `@@index([division_id])` | implemented |

`granted_by` holds the email of the system account that saved the set, for display in the
dialog. It is not an audit trail; the activity log is (BR11, accepted risk R1).

## Session store (Redis, not Postgres)

| Key | Value | TTL | Writer |
|---|---|---|---|
| `act-as:session:<actor account id>` | `sid`, `target_account_id`, `started_at`, `expires_at` | seconds until `expires_at`, plus 86,400 | `me/act-as` service: start (replaces the key); every end path deletes it with an atomic compare-and-delete on `sid` |

One key per actor gives "one active session per actor" (Q20). The act-as token carries the
`sid`; a token whose `sid` differs from the key, or with no key, is ended (BR10). The session
is active only while `expires_at` is in the future; the TTL only cleans up. The extra day lets
the web app end an expired session and write its end entry (BR11).

Every end path (manual, replaced, expired, BR10) deletes the key with one atomic
compare-and-delete on `sid` (a Redis Lua script). Only the call that deletes the key writes the
end entry, so two parallel end paths write one entry (PLAN r1 F1). A Redis outage ends every
act-as session: the check fails closed.

## Normalization

| Model (table) | Determinants | Check | Form |
|---|---|---|---|
| `ActAsGrantDivision` (`act_as_grant_divisions`) | (`account_id`, `division_id`) | `granted_by` and `created_at` describe the pair; no column depends on a part of the key alone | BCNF |

## Delete strategy (D11)

| Model | Strategy | Archive / retention | Reason |
|---|---|---|---|
| `ActAsGrantDivision` | hard delete: PUT replaces the set; DELETE removes every row of the account | none; the activity log records the grant and the revoke | ASSUMPTION A3; a revoked grant has no state to restore |
| (Account hard delete) | cascade | – | A deleted account has no grant |
| (Division hard delete) | cascade | – | `division.service.ts:265` deletes only a Division without Roles, so it holds no eligible target |

## Data rules

- The primary key `(account_id, division_id)` stops a duplicate Division in one grant.
- The service refuses a grant for an account whose Position is a system Position (409); the
  database cannot express it, because the Position is two joins away.
- The PUT replaces the set in one `prisma.$transaction` after a row lock on the grantee account,
  so two parallel saves end with one complete set (D13).
- Eligibility (BR3, BR4) is computed, never stored: the Division tree, the `rank`, and the
  account status change without a write to this table.
