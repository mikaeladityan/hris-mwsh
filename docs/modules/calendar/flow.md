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
  A["Approve"] --> C{"Current step is the last step?"}
  C -->|"no"| B1{"Lock request row, conditional UPDATE of the step: 1 row?"}
  B1 -->|"0 rows"| X["409 STEP_NOT_CURRENT or NOT_PENDING"]
  B1 -->|"1 row"| D["Open the next step, set due_at, notify holders"]
  C -->|"yes"| E["1 calendar lock, 2 request row, 3 step rows"]
  E --> B2{"Conditional UPDATE of the step: 1 row?"}
  B2 -->|"0 rows"| X
  B2 -->|"1 row"| T{"Any date an item touches has begun?"}
  T -->|"yes"| W["Set request EXPIRED and open steps EXPIRED, commit, 409 CHANGE_EXPIRED"]
  T -->|"no"| F{"Final UPDATE of the request WHERE status = PENDING: 1 row?"}
  F -->|"0 rows"| Y["Roll back, 409 CHANGE_EXPIRED, CHANGE_SUPERSEDED, or NOT_PENDING"]
  F -->|"1 row"| G["Apply items: create, cancel, replace entries and scope rows"]
  G --> H{"BR8 and BR10 still hold?"}
  H -->|"no"| Z["Roll back, 409 CONFLICT with item numbers"]
  H -->|"yes"| I["Commit, write the activity log, notify the maker, or for SYNC the holders of the first step key"]
```

Apply rules per action (the origin rules are BR35):

| Action | Effect on the calendar |
|---|---|
| `ADD` | A new live entry with origin `MANUAL` and no source values. |
| `MOVE` | The old entry becomes `CANCELLED`. A new live entry on the new date keeps every attribute of the old one, has `moved_from_entry_id`, the origin `MANUAL`, and copies the source values (BR38). |
| `CHANGE` (MANUAL request) | The old entry becomes `CANCELLED`. A new entry with the changed attributes has `replaces_entry_id`, the origin `MANUAL`, and copies the source values. |
| `CHANGE` (SYNC request) | The old entry becomes `CANCELLED`. A new entry has `replaces_entry_id`, the origin `SOURCE`, and the new source values. |
| `REMOVE` | The entry becomes `CANCELLED` by this request. The source values stay on the row. |

Reject and cancel set the final status and the open steps `SKIPPED`, and notify. They take no calendar lock. Expiry has its own transaction (F3). A supersede runs inside the reconcile of F4.

## F3. Time limit and escalation

```mermaid
flowchart LR
  P["River job calendar_step_escalation, at due_at"] --> Q{"Step still WAITING?"}
  Q -->|"yes"| R["Set escalated_at, notify holders of the escalation key"]
  Q -->|"no"| S["Stop"]
  T["Periodic job calendar_expire_changes, hourly"] --> U["Select candidate ids: PENDING requests whose earliest touched date may have begun in some zone"]
  U --> L["Per id, one transaction: calendar lock, request row lock, step rows lock"]
  L --> M{"Still PENDING and a touched date has begun, checked again under the locks?"}
  M -->|"no"| N["Leave PENDING, change nothing, commit"]
  M -->|"yes"| V["UPDATE request SET EXPIRED WHERE status = PENDING"]
  V --> X["Open steps to EXPIRED, decided_by null; commit; notify the maker or the SYNC recipients"]
```

The escalation key may decide the step after `due_at`. The same conditional update guards it.

Expiry rule (BR39):

1. Candidate selection. The job selects the ids of requests with `status = 'PENDING'` whose earliest touched date (rule 3) is not after the latest possible local date in any time zone that a location of the company uses, that is, `now()` converted to the most advanced zone of the active locations of the company. This query is a cheap filter and it may select a request whose date has not begun in every zone. It takes no lock and changes nothing.
   1. For each candidate id the job runs one transaction. It takes the calendar lock, then the request row, then the step rows (the same order as the final approval).
   2. Under the locks it reads the status again and checks the touched dates against the business date of each active location of the company in its own time zone (BR8).
   3. Outcome expire: the request is still `PENDING` and a touched date has begun. The job runs `UPDATE calendar_changes SET status = 'EXPIRED', decided_at = now() WHERE id = $1 AND status = 'PENDING'`, sets every open (`WAITING`) step to `EXPIRED` with `decided_by` null in the same transaction, commits, and then notifies.
   4. Outcome leave: the request is no longer `PENDING` (a decision won the race), or no touched date has begun in the zones of its company. The job updates nothing, not the request and not the steps, commits the empty transaction, and takes the next id. The request stays `PENDING` and the job checks it again in the next run.
2. The final approval takes the same locks in the same order (calendar lock, request row, step rows). Under them it checks the dates, as in rule 3, with the business date of each active location of the company in its own time zone (BR8). If a date has begun, the approval sets the request and the open steps EXPIRED, commits, and answers 409 `CHANGE_EXPIRED`. If not, it runs `UPDATE ... SET status = 'APPROVED' WHERE id = $1 AND status = 'PENDING'`. Because the order is the same, one transaction runs first, and the other one sees the final status and finds 0 rows. The race has one result: APPROVED or EXPIRED, never both.
3. A date "touched" by an item is the date of an ADD, the date of the entry of a CHANGE or a REMOVE, and both the old date and the new date of a MOVE. A date has begun when it is not after the most advanced local date of an active location of the company (BR8).
4. If one touched date has begun, the whole request expires. Reason: the approvers decided on the whole set, and a partial apply would change the meaning of the request. The expiry applies no item.
5. The open steps become `EXPIRED` with `decided_by` null. The step check of `data.md` allows this.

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
    Worker->>Worker: shape check of every year, at most 100 days a year
    alt any year or any check fails
      Worker->>DB: run FAILED with error_code, no day stored, snapshot unchanged
    else all years pass
      Worker->>DB: one transaction (BR37)
      Note over Worker,DB: store days and covered years, set SUCCEEDED
      Note over Worker,DB: per calendar that follows the source: take the lock, supersede the pending SYNC request, diff, create one new request
      Worker->>DB: commit all or roll back all
    end
  end
```

Diff rules for one calendar:

0. The diff reads the live entries only. It never reads pending requests, because the supersede step removes the pending SYNC request first (BR34).
1. A source day with no live entry and not protected creates an `ADD` item.
2. A source day with a changed name or kind and a live entry of origin `SOURCE` creates a `CHANGE` item.
3. A live entry of origin `SOURCE` that left the source creates a `REMOVE` item.
4. A protected date counts in `skipped_overrides` and gets no item. A date is protected when a live MANUAL entry is on it, a MANUAL entry has it as source date, or a MANUAL request cancelled the SOURCE entry on it (BR35). A MANUAL replacement entry stays as it is.
5. A past date counts in `skipped_past` and gets no item.
6. A calendar with no item gets no request. Its pending SYNC request, if any, is still superseded.

A pending SYNC request is superseded on every successful run, so a date is in at most one pending SYNC request and no duplicate exists. A pending MANUAL request is not touched (BR34).

The worker never writes an entry. Approval applies the items (F2).

## F5. Manual CSV upload

The route checks size and type, then runs the checks of BR30 on all lines. It saves nothing on a bad file (422 with line numbers). A good file runs one transaction that is the same as the worker path of F4: the run of kind `CSV` set `SUCCEEDED`, the source days, the covered years (the years of the file), and per calendar that follows the source the supersede, the diff, and one new SYNC request. Nothing applies before approval (F2). The answer is 201 with the run id, the status, and the number of requests created. If the transaction fails, nothing is stored and the answer is 500. A run that is `QUEUED` or `RUNNING` answers 409 `SYNC_RUNNING` first. The upload makes no outbound call.

## F8. Entry import (delta 2026-12-23)

Preview and execute are two calls, both in the request (BR49).

```mermaid
sequenceDiagram
  actor HR
  participant BFF
  participant API
  participant Cache as Preview cache
  participant DB
  HR->>BFF: upload file and reason
  BFF->>API: POST /entry-import/preview (multipart)
  API->>API: platform reader: size, rows, header, formula check
  API->>DB: batched checks: companies, calendars, locations, day types, employee types, live entries, workflows, holders
  API->>Cache: parsed rows with the actor id and a TTL
  API-->>HR: 201 import_id, counts, groups, first page of rows
  HR->>BFF: Ajukan (import_id, reason)
  BFF->>API: POST /entry-import/execute
  API->>Cache: read the preview of the actor
  API->>DB: one InTx: keys, validate again, create one request per calendar
  API-->>HR: 201 requests[]
```

Rules:

1. The batched checks use one query for each kind of data with `= ANY($1)` (D09). The count is fixed and does not grow with the rows. No query runs in a loop over rows.
2. The reader runs the size and row caps before any row check (BR45). The caps come from the Settings reader at each call.
3. Per row: resolve the company (in the access list, BR41), then the target calendar (BR41), then the date, the effect and times (BR28), the day type, the employee types, the begun-date check with the time zone of each active location of the company (BR8), then the duplicates in the file and the live entries (BR10).
4. A group is the set of valid rows of one target calendar. The group errors are `ITEM_LIMIT` (BR45) and `NO_APPROVAL_FLOW` (BR46).
5. The execute does not trust the cache. It runs the same validation function again on the cached rows against the current state (BR47). A failure answers 409 `IMPORT_STALE` and rolls back.
6. The execute creates the requests with the submit function of F1, one call for each group, inside one `db.InTx` (BR42). The request key is a UUID v5 of the `import_id` and the calendar id (BR48). The notification jobs go in through `InsertTx` in the same transaction (J02).
7. A repeat of the execute with the same `import_id` finds the keys and returns the stored requests. The cache entry stays until its TTL, so a lost answer can be repeated.
8. Time budget: the plan test runs the maximum caps (2,000 rows, 20 calendars of 100 rows) and fails over 5 seconds. A failure moves the execute to a River job (Q-IMP1): the route then answers 202, the worker runs steps 5 to 7 with `import_id` and the actor in the job args (J04), and a status endpoint reports `queued`, `active`, `completed`, `failed`, and `progress` 0 to 100.

The source CSV (F5) reads its file with the same platform reader (BR51). Its steps after the read do not change.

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
