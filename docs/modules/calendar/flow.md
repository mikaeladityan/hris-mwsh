# Calendar — Flows

Every flow is `planned`. Rules: [README](README.md). Endpoints: [api.md](api.md). Tables: [data.md](data.md).

## F1. Submit a change request (manual)

```mermaid
sequenceDiagram
  actor Maker
  participant API
  participant DB
  participant River
  Maker->>API: POST /changes (items, reason, key)
  API->>DB: read idempotency row (account, key)
  alt same key, same hash
    API-->>Maker: 201 first change
  else same key, other hash
    API-->>Maker: 409 IDEMPOTENCY_KEY_REUSED
  end
  API->>DB: validate items against live entries (BR8, BR22, BR28)
  API->>DB: resolve workflow, copy steps
  API->>DB: insert request, items, steps, idempotency row, activity log
  API->>River: InsertTx notify step 1 holders
  API-->>Maker: 201
```

## F2. Approve and apply

```mermaid
flowchart TD
  A["Approve"] --> B{"Conditional UPDATE of the current step"}
  B -->|"0 rows"| X["409 STEP_NOT_CURRENT or NOT_PENDING"]
  B -->|"1 row"| C{"Last step?"}
  C -->|"no"| D["Open the next step, set due_at, notify holders"]
  C -->|"yes"| E["Take the calendar lock"]
  E --> F{"Request expired?"}
  F -->|"yes"| Y["409 CHANGE_EXPIRED"]
  F -->|"no"| G["Apply items: create, cancel, replace entries and scope rows"]
  G --> H{"BR8 and BR10 still hold?"}
  H -->|"no"| Z["Roll back, 409 CONFLICT with item numbers"]
  H -->|"yes"| I["Set APPROVED, write the activity log, notify the maker"]
```

Apply rules per action:

| Action | Effect on the calendar |
|---|---|
| `ADD` | A new live entry with origin `MANUAL`. |
| `MOVE` | The old entry becomes `CANCELLED`. A new entry on the new date has `moved_from_entry_id`. It copies the source values (BR26). |
| `CHANGE` | The old entry becomes `CANCELLED`. A new entry has `replaces_entry_id`. It copies the source values. |
| `REMOVE` | The entry becomes `CANCELLED`. The source values stay on the row. |

Reject, cancel, and expiry set the final status and notify. They take no calendar lock.

## F3. Time limit and escalation

```mermaid
flowchart LR
  P["River job calendar_step_escalation, at due_at"] --> Q{"Step still WAITING?"}
  Q -->|"yes"| R["Set escalated_at, notify holders of the escalation key"]
  Q -->|"no"| S["Stop"]
  T["Periodic job calendar_expire_changes, hourly"] --> U{"Request PENDING and a date of an item is past?"}
  U -->|"yes"| V["Set EXPIRED"]
```

The escalation key may decide the step after `due_at`. The same conditional update guards it.

## F4. Source sync (weekly or manual)

```mermaid
sequenceDiagram
  participant Cron as River periodic Mon 03:00
  actor HR
  participant API
  participant Worker
  participant Src as Holiday source
  participant DB
  Cron->>Worker: insert calendar_source_sync (fixed ID)
  HR->>API: POST /source/runs
  API->>DB: run QUEUED and River job in one transaction
  API-->>HR: 202
  Worker->>DB: read kill switch and host config
  alt off or no host
    Worker->>DB: run SKIPPED
  else on
    Worker->>DB: run RUNNING
    Worker->>Src: GET years (timeout, https, public address, no redirect, size cap)
    Worker->>Worker: shape check, at most 100 days a year
    alt check fails
      Worker->>DB: run FAILED with error_code, no snapshot change
    else check passes
      Worker->>DB: save source days, run SUCCEEDED
      Worker->>DB: per calendar that follows the source: diff, create one request (origin SYNC)
    end
  end
```

Diff rules for one calendar:

1. A source day with no live entry and no override on its date creates an `ADD` item.
2. A source day with a changed name or kind and an entry of origin `SOURCE` creates a `CHANGE` item.
3. A live entry of origin `SOURCE` that left the source creates a `REMOVE` item.
4. A date with a manual override (origin `MANUAL`, or a cancelled source entry) counts in `skipped_overrides` and gets no item (BR27).
5. A past date counts in `skipped_past` and gets no item.
6. A calendar with no item gets no request.

The worker never writes an entry. Approval applies the items (F2).

## F5. Manual CSV upload

The route checks size and type, then runs the checks of BR30 on all lines. It saves nothing on a bad file (422 with line numbers). A good file saves a run of kind `CSV` with its source days and runs the diff of F4 in the same request, inside one transaction. It makes no outbound call.

## F6. Link a location

```mermaid
flowchart TD
  A["POST /location-assignments"] --> B["Lock the calendar row FOR SHARE"]
  B --> C{"Calendar active and same company?"}
  C -->|"no"| X["422"]
  C -->|"yes"| D{"start_date after the local date of the company?"}
  D -->|"no"| Y["422"]
  D -->|"yes"| E["Close the open assignment at start_date, insert the new one"]
  E --> F{"Overlap?"}
  F -->|"yes"| Z["409 ASSIGNMENT_OVERLAP"]
  F -->|"no"| G["201 and activity log"]
```

## F7. Read by other modules

`platform/calendar` resolves the calendar of a location for a date through the assignment period. It then picks the live entry for the date whose scope matches the employee type, or `*`. No match means a normal work day. The reader reads only the database (BR24).
