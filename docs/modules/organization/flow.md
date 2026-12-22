# Organization — Flow

Every item is `implemented`. Rules: [README](README.md). Endpoints: [api.md](api.md). Tables: [data.md](data.md).

## Add an assignment (BR3, BR8, BR12, BR13)

```mermaid
sequenceDiagram
    participant HR
    participant API as POST /assignments
    participant DB as Postgres
    HR->>API: body + idempotency_key
    API->>DB: BEGIN
    API->>DB: 1. request lock (actor + key); replay a committed result
    API->>DB: scope check, final-state check (BR14)
    API->>DB: 2. company advisory lock (only when a manager is set)
    API->>DB: 3. lock employee row
    API->>DB: validate references active, priority, backdate, location company
    API->>DB: manager cycle check
    API->>DB: CloseLiveAssignment (previous row, same type)
    API->>DB: InsertAssignment (exclusion refuses same-priority overlap; stores decided_by_account_id)
    alt new row is primary and effective today
        API->>DB: 4. account session lock, 5. RBAC_GRANT, resolve Jabatan, assignable check, update, revoke sessions
    end
    API->>DB: insert organization_requests row, activity log, COMMIT
    API-->>HR: 201
```

Lock order (D14): one order for every transaction of `employee` and `organization`, written once in [`employee/flow.md` → Lock order](../employee/flow.md). The steps are numbered in the diagram: request lock (1), company advisory lock (2), employee row (3), account session lock (4), `RBAC_GRANT` (5). A transaction takes only the steps it needs, always in ascending order. The Jabatan job follows the same order. The plan fixes the call order in `placement`.

## Jabatan follows the primary assignment (BR12)

| Trigger | Action |
|---|---|
| A primary row effective today is added | Same transaction as above |
| A primary row starts in the future | Job `organization-jabatan-sync` applies it on the start date |
| A temporary or travel row becomes effective | No account change (AC19) |

Business date: the zone is `BUSINESS_TIME_ZONE` (default `Asia/Jakarta`). The assignment and contract reads, the cancel and add checks of "today", and the daily jobs use it. The Settings values of a write (priority, backdate limit N, fixed-term limit L) are read on the business date of the write, not on the start date of the row. A create of an employee uses the zone of the chosen location ([`employee/flow.md` → Business date](../employee/flow.md)).

Job `organization-jabatan-sync`: daily, `BUSINESS_TIME_ZONE` (default `Asia/Jakarta`), fixed periodic ID. It reads `ListJabatanSyncCandidates`. For each row, one transaction locks in the order above (employee row, account session lock, `RBAC_GRANT`) and checks again, as BR13 says:

1. The target Jabatan is not a developer or system Jabatan.
2. The actor in `decided_by_account_id` is active and its current keys cover the keys of the target Jabatan (S2-F2).
3. A Jabatan exists for the pair (BR12).

When a check fails, the job leaves the account and the row unchanged, writes one log line (employee number and reason), and inserts one notification for each `employee:manage` holder in the company scope, deduplicated per (row, day) (AC41). The notification links to `/employee/<id>`. The next run checks again (AC42). A rerun is safe: the candidate query returns only rows that still differ.

## Contract add (BR17–BR19)

1. Check scope, final state, and type active.
2. Lock the employee row.
3. Compute the end date rules of the category (BR17).
4. For category FIXED_TERM, run `SumFixedTermDays` and compare with the limit (BR19).
5. Close the previous live contract when the new one replaces it (BR20).
6. Insert. The inclusive-range exclusion refuses an overlap (409).

## Contract expiry job (BR22)

Job `organization-contract-expiry`: daily, `BUSINESS_TIME_ZONE` (default `Asia/Jakarta`), fixed periodic ID.

1. Select live contracts whose last day is within W days.
2. For each contract, find the accounts with `employee:manage` whose company access list holds the employee company (README BR22).
3. Insert one `contract_expiry_notices` row per (contract, last day, account) with `ON CONFLICT DO NOTHING`. Send the in-app notification only for a new row. The notification links to `/organization/contracts/expiring`.

A second run on the same day inserts nothing (AC31). The job never changes an employee state (BR21).

## Cross-module calls

| Caller | Callee | Rule |
|---|---|---|
| `organization` | `platform/placement`, `platform/accountadmin` | Shared code, caller passes `DBTX` (A02, A08) |
| `organization` | Settings reader and reference lists | Through the shared settings reader in `platform/` |
| `employee` | `platform/placement` | First primary assignment at create |
| Settings reader | `organization` effective assignment | Subject filled from the effective assignment (BR26); the reader reads the table through a query owned by `platform/` (Settings delta, `implemented`) |
