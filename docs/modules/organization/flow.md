# Organization — Flow

Every item is `planned`. Rules: [README](README.md). Endpoints: [api.md](api.md). Tables: [data.md](data.md).

## Add an assignment (BR3, BR8, BR12, BR13)

```mermaid
sequenceDiagram
    participant HR
    participant API as POST /assignments
    participant DB as Postgres
    HR->>API: body + idempotency_key
    API->>DB: BEGIN
    API->>DB: scope check, final-state check (BR14)
    API->>DB: lock employee row, advisory lock (company, if manager set)
    API->>DB: validate references active, priority, backdate, location company
    API->>DB: manager cycle check
    API->>DB: CloseLiveAssignment (previous row, same type)
    API->>DB: InsertAssignment (exclusion refuses same-priority overlap)
    alt new row is primary and effective today
        API->>DB: account lock, RBAC_GRANT, resolve Jabatan, assignable check, update, revoke sessions
    end
    API->>DB: activity log, COMMIT
    API-->>HR: 201
```

Lock order (D14): account session lock, then `RBAC_GRANT`, then the employee row. When the Jabatan step runs, the code takes the account locks first, then the employee row. The plan fixes the exact call order in `placement`.

## Jabatan follows the primary assignment (BR12)

| Trigger | Action |
|---|---|
| A primary row effective today is added | Same transaction as above |
| A primary row starts in the future | Job `organization-jabatan-sync` applies it on the start date |
| A temporary or travel row becomes effective | No account change (AC19) |

Job `organization-jabatan-sync`: daily, `Asia/Jakarta`, fixed periodic ID. It reads `ListJabatanSyncCandidates`. For each row, one transaction applies the BR13 rules. A refusal (no Jabatan, protected role, subset rule) writes a log line and leaves the account unchanged. A rerun is safe: the candidate query returns only rows that still differ.

## Contract add (BR17–BR19)

1. Check scope, final state, and type active.
2. Lock the employee row.
3. Compute the end date rules of the category (BR17).
4. For category FIXED_TERM, run `SumFixedTermDays` and compare with the limit (BR19).
5. Close the previous live contract when the new one replaces it (BR20).
6. Insert. The inclusive-range exclusion refuses an overlap (409).

## Contract expiry job (BR22)

Job `organization-contract-expiry`: daily, `Asia/Jakarta`, fixed periodic ID.

1. Select live contracts whose last day is within W days.
2. For each contract, find HR accounts with `employee:read` whose company access list holds the employee company.
3. Insert one `contract_expiry_notices` row per (contract, last day, account) with `ON CONFLICT DO NOTHING`. Send the in-app notification only for a new row.

A second run on the same day inserts nothing (AC31). The job never changes an employee state (BR21).

## Cross-module calls

| Caller | Callee | Rule |
|---|---|---|
| `organization` | `platform/placement`, `platform/accountadmin` | Shared code, caller passes `DBTX` (A02, A08) |
| `organization` | Settings reader and reference lists | Through the shared settings reader in `platform/` |
| `employee` | `platform/placement` | First primary assignment at create |
| Settings reader | `organization` effective assignment | Subject filled from the effective assignment (BR26); the reader reads the table through a query owned by `platform/`, planned in the Settings delta |
