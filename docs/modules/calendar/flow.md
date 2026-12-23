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

1. Candidate selection. The job selects the ids of requests with `status = 'PENDING'` that touch a date not after the horizon. The horizon is the business date (`BUSINESS_TIME_ZONE`, default `Asia/Jakarta`) plus one day, in keyset batches of 500 by id. The extra day covers a location east of the business zone. This query is a cheap filter and it may select a request whose date has not begun in every zone. It takes no lock and changes nothing.
   1. For each candidate id the job runs one transaction. It takes the calendar lock, then the request row, then the step rows (the same order as the final approval).
   2. Under the locks it reads the status again and checks the touched dates against the business date of each active location of the company in its own time zone (BR8).
   3. Outcome expire: the request is still `PENDING` and a touched date has begun. The job runs `UPDATE calendar_changes SET status = 'EXPIRED', decided_at = now() WHERE id = $1 AND status = 'PENDING'`, sets every open (`WAITING`) step to `EXPIRED` with `decided_by` null in the same transaction, commits, and then notifies.
   4. Outcome leave: the request is no longer `PENDING` (a decision won the race), or no touched date has begun in the zones of its company. The job updates nothing, not the request and not the steps, commits the empty transaction, and takes the next id. The request stays `PENDING` and the job checks it again in the next run.
2. The final approval takes the same locks in the same order (calendar lock, request row, step rows). Under them it checks the dates, as in rule 3, with the business date of each active location of the company in its own time zone (BR8). If a date has begun, the approval sets the request and the open steps EXPIRED, commits, and answers 409 `CHANGE_EXPIRED`. If not, it runs `UPDATE ... SET status = 'APPROVED' WHERE id = $1 AND status = 'PENDING'`. Because the order is the same, one transaction runs first, and the other one sees the final status and finds 0 rows. The race has one result: APPROVED or EXPIRED, never both.
3. A date "touched" by an item is the date of an ADD, the date of the entry of a CHANGE or a REMOVE, and both the old date and the new date of a MOVE. A date has begun when it is not after the most advanced local date of an active location of the company (BR8).
4. If one touched date has begun, the whole request expires. Reason: the approvers decided on the whole set, and a partial apply would change the meaning of the request. The expiry applies no item.
5. The open steps become `EXPIRED` with `decided_by` null. The step check of `data.md` allows this.

### Lock order (D12, L061)

Each lock has its own namespace from the registry in `backend-database` → `references/queries.md`. The calendar entries lock is `7_308_001` (key: the calendar id). The submit idempotency lock is `7_308_002`.

| Writer | Order |
|---|---|
| Submit (T13) | account row `KEY SHARE`, then `7_308_002`, then `7_308_001` |
| Final approval (T14) | `7_308_001`, then the request row `FOR UPDATE`, then the step rows |
| Expiry job (T16), reconcile (T19) | `7_308_001`, then the request row, then the step rows |
| Approval at an earlier step, reject, cancel, escalation | The request row and the step rows only. No calendar lock |

The escalation job uses one conditional `UPDATE` of the step (`WAITING`, `escalated_at IS NULL`, `due_at` not after now, no earlier step waiting, request `PENDING`). It has no clock skew tolerance. A job that finds 0 rows notifies nobody, so a rerun sends nothing.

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
    Worker->>Src: GET the one ICS file (timeout, https, public address, no redirect, size cap)
    Worker->>Worker: read the ICS, keep the requested years, shape check, at most 100 days a year
    alt the fetch or any check fails
      Worker->>DB: run FAILED with error_code, no day stored, snapshot unchanged
    else all years pass
      Worker->>DB: one transaction (BR37)
      Note over Worker,DB: store days and covered years, set SUCCEEDED
      Note over Worker,DB: per calendar that follows the source: take the lock, supersede the pending SYNC request, diff, create one new request
      Worker->>DB: commit all or roll back all
    end
  end
```

The source is one public ICS file (the Google calendar "Hari libur di Indonesia" in the first deployment). Its URL is `HOLIDAY_SOURCE_BASE_URL`, process configuration. The adapter keeps an event only when the first line of its `DESCRIPTION` is `Hari libur nasional`; a `Perayaan` is an observance and is skipped. A `SUMMARY` that starts with `Cuti Bersama` is `COLLECTIVE_LEAVE`; any other kept event is `NATIONAL_HOLIDAY`. `DTEND` is exclusive, so an event of several days gives one day per date. A date outside the requested years is dropped, not an error.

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

Notes from the build (T19 to T21):

- A failed fetch or parse sets the run `FAILED` with a short code (`SOURCE_FETCH_FAILED`, `SOURCE_PARSE_FAILED`), and the job returns nil. It does not retry in a loop.
- A failed promotion rolls back the transaction. The worker then sets the run `FAILED` with the code of the failure (`INVALID_SNAPSHOT`, `DAY_TYPE_MISSING`, `NO_APPROVAL_FLOW`, `TOO_MANY_ITEMS`, `RUN_NOT_ACTIVE`, or `INTERNAL`) in its own transaction.
- The worker uses an insert-only job client. A SYNC request queues its escalation job in the same transaction as the request (J02).
- The Monday cron uses the company time zone: `CRON_TZ=<zone> 0 3 * * 1`. The periodic job has a fixed ID and is unique by args and by a one-minute period.

## F5a. Manual CSV upload (built in T21; replaced by the import in F5 after the platform merge)

The route checks size and type, then runs the checks of BR30 on all lines. It saves nothing on a bad file (422 with line numbers). A good file runs one transaction that is the same as the worker path of F4: the run of kind `CSV` set `SUCCEEDED`, the source days, the covered years (the years of the file), and per calendar that follows the source the supersede, the diff, and one new SYNC request. Nothing applies before approval (F2). The answer is 201 with the run id, the status, and the number of requests created. If a company that follows the source has no approval flow, nothing is stored and the answer is 422 `NO_APPROVAL_FLOW`. Any other failed transaction stores nothing and answers 500. A bad file lists at most 20 issues. A run that is `QUEUED` or `RUNNING` answers 409 `SYNC_RUNNING` first. The upload makes no outbound call.

## F5. Source CSV import (third round, Q-IMP8)

Template, preview, review, execute in a job, status: the same pattern as F8, with the import type `source` and the job `calendar_source_csv_import`. The preview runs in the request: the platform reader, the checks of BR30, and the mapping of BR23 on all rows, then `importrun.Store.Create`. The execute needs a preview with 0 error rows (BR54) and no active worker run (409 `SYNC_RUNNING`). The job has one chunk and one transaction (BR37): the lock of one active run, the run row of kind `CSV` and trigger `UPLOAD` set `SUCCEEDED`, the source days, the covered years (the years of the file), and per calendar that follows the source the supersede, the diff, and one new SYNC request, then `AdvanceTx` with progress 100, all in one commit. A failure rolls back all of it, and River retries. A retry after the commit finds `chunks_done` = 1 and only completes the run record (AC89). Nothing applies before approval (F2). The job makes no outbound call.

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

## F8. Entry import (delta 2026-12-23)

Preview in the request, review, then the execute in a River job. The platform parts are named in [README](README.md) → Platform dependency; the generic flow is `docs/modules/import-platform/flow.md` §1.

```mermaid
sequenceDiagram
  actor HR
  participant BFF
  participant API
  participant DB as Postgres (import_runs and calendar tables)
  participant W as River worker
  HR->>BFF: file and reason
  BFF->>API: POST /import/entries/preview (multipart)
  API->>API: csvimport.ReadUpload: size, rows, header; CheckRow: formula guard
  API->>DB: batched checks: companies, calendars, locations, day types, employee types, live entries, workflows
  API->>DB: importrun.Store.Create (previewed, payload of valid rows and reason)
  API-->>HR: 201 counts, issues, groups, sample rows
  Note over HR: Review. HR confirms valid and error counts
  HR->>BFF: Jalankan Impor
  BFF->>API: POST /import/entries/execute
  API->>DB: one InTx: Enqueue (previewed to queued), InsertTx job (unique by import_id), activity line
  API-->>HR: 202 queued
  loop every 1000 ms
    HR->>API: GET /import/entries/status/{import_id}
  end
  W->>DB: Start (queued to active), decode payload
  loop each calendar group, ascending calendar id
    W->>DB: one InTx: re-check rows, create the request (items, steps, key, activity line, notify job), AdvanceTx
  end
  W->>DB: Complete (result with requests and skipped rows)
```

Rules:

1. The batched checks use one query for each kind of data with `= ANY($1)` (D09). The number of queries does not grow with the rows. No query runs in a loop over rows.
2. The reader runs the size and row caps before any row check (BR45). The caps come from the Settings reader at each call.
3. Per row: `CheckRow` (formula guard), then the company (in the access list, BR41), the target calendar (BR41), the date, the effect and times (BR28), the day type, the employee types, the begun-date check with the time zone of each active location of the company (BR8), then the duplicates in the file and the live entries (BR10). A row with an error issue is not stored.
4. A group is the set of valid rows of one target calendar. The rows after the first `max_items` of a group are error rows `ITEM_LIMIT`. A company with no workflow step gets `NO_APPROVAL_FLOW` on all its rows (BR45, BR46).
5. The execute changes the run, inserts the job, and writes the activity line in one transaction (J02, S02). A second execute finds the state `queued` and answers 409. The unique job is the second guard (J03).
6. The worker does not trust the payload. For each group it runs the same validation function again against the current state (BR47). A row that fails is skipped and goes into `result.issues`. A group with no valid row left makes no request.
7. One group is one transaction: the request with its items, steps, idempotency row, activity line, and notification job, and the progress update (`AdvanceTx`). The key of the request is a UUID v5 of the `import_id` and the calendar id, so a retry makes no second request. A retry starts at `chunks_done` (BR48). The worker builds one span for each calendar group and calls `importrun.RunChunks`, because the chunk of a request is a calendar group and not a row range (README follow-up F1).
8. The last failed attempt sets the run `failed` with a fixed code. The requests that earlier groups created stay (BR42, BR49). The payload is deleted at `completed` and `failed`.
9. The platform cleanup job deletes an expired `previewed` run and a finished run after 7 days.

The source CSV (F5) uses the same pattern with the import type `source` (BR51).
