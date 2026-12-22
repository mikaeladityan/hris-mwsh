# CSV Import Platform — Data

Status: planned ([plan](../../plans/2026-12-23-csv-import-platform.md)). Rules: [README](README.md). The goose file in `apps/api/migrations/` is the schema source. This page names the columns and the constraints.

## Table `import_runs` (planned)

One row per import run of the simple imports (calendar, schedule, Data Master). The employee import keeps its own tables (BR20).

```mermaid
erDiagram
    import_runs {
        uuid id PK "import_id"
        text module "owner module, e.g. calendar"
        text import_type "one per import, e.g. calendar_entries"
        text owner_account_id FK "accounts.id, S05 owner"
        text state "previewed queued active completed failed"
        smallint progress "0 to 100"
        int total_rows
        int chunk_total "number of spans"
        int chunks_done
        text mode "module value, null when none"
        text payload_hash "sha256 of payload"
        jsonb preview "counts, issues, sample rows"
        jsonb payload "valid rows; null after a final state"
        jsonb result "counters and execute issues"
        text failed_code "fixed code, null unless failed"
        timestamptz expires_at "preview expiry"
        timestamptz created_at
        timestamptz updated_at
    }
```

| Column | Constraint | Reason |
|---|---|---|
| `id` | primary key, `uuid` made by the API (`uuid.NewString()`) | It is the `import_id` and the River unique key |
| `module`, `import_type` | `NOT NULL`, `CHECK (module <> '' AND import_type <> '')` | BR10 owner and type scope |
| `owner_account_id` | `TEXT NOT NULL`, foreign key to `accounts(id)` `ON DELETE CASCADE` (the type equals `accounts.id`) | S05. An email can change and another account can take the old email, so the owner is the account id, never the email. The job args carry the same account id |
| `state` | `CHECK (state IN ('previewed','queued','active','completed','failed'))` | BR12 |
| `progress` | `CHECK (progress BETWEEN 0 AND 100)` | BR12 |
| `total_rows` | the count of valid rows in the payload (the chunk basis; `Enqueue` refuses 0, BR21). `CHECK (total_rows >= 0)`; at most the platform ceiling is a Go check, not a CHECK | A Settings change must not break old rows |
| `chunk_total`, `chunks_done` | `CHECK (chunk_total >= 1 AND chunks_done >= 0 AND chunks_done <= chunk_total)` | BR13 resume; progress is `chunks_done * 100 / chunk_total` |
| `payload` | null allowed; `CHECK (state IN ('previewed','queued','active') OR payload IS NULL)` | BR15: no payload after a final state |
| `failed_code` | `CHECK ((state = 'failed') = (failed_code IS NOT NULL))` | A failure always has a fixed code |
| `expires_at` | `NOT NULL` | The cleanup job reads it |

Indexes: primary key; `(owner_account_id, created_at DESC)` for the foreign key and the owner list; `(state, updated_at)` for the cleanup job. A run is read by primary key plus the owner check. The cleanup job reads `previewed` rows by `(state, updated_at)`, so the design has no `expires_at` index.

Delete strategy (D11): hard delete by the cleanup job. A run is a transient work record. The business result is in the module tables and in the activity log. Rows with state `previewed` are deleted when `expires_at` has passed. Rows with state `completed` or `failed` are deleted when `updated_at` is older than 7 days (BR16).

Transitions (atomic conditional `UPDATE`, one per move; a move that matches no row is a conflict):

| From | To | Writer |
|---|---|---|
| (none) | `previewed` | `Store.Create` |
| `previewed` | `queued` | `Store.Enqueue`, in the transaction that calls `InsertTx` |
| `queued` | `active` | `Store.Start`; a retry that finds `active` keeps it |
| `active` | `active` | `Store.AdvanceTx` (progress), in the chunk transaction |
| `active` | `completed` | `Store.Complete` (progress 100, payload null) |
| `queued` or `active` | `failed` | `Store.Fail` (payload null) |

Callers to check before the contract lock (design checklist: moves into existing tables, grep of CHECK and test deletes): the table is new, has one foreign key (`owner_account_id` to `accounts`, cascade), and no existing code reads it. `[Certain]` by `rg import_runs` on staging: no hit.
