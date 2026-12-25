# Settings — Flows

Every item is `implemented (`docs/plans/2026-12-22-settings.md`)`. Platform placement: ADR 0036. Company scope: ADR 0035.

## Business dates and time zones

- The reader gets the business date from its caller: the local date of the transaction (Q12).
- `max_local_today` is the latest local date over the active locations, each in its own IANA zone.
  With no active location, the zone of the environment variable `BUSINESS_TIME_ZONE` applies
  (default `Asia/Jakarta`, `platform/config`; J09).
- BR9 check: `effective_from > max_local_today`. So the earliest start is the day after the latest local
  date. The screens show it as `earliest_effective_from`.
- BR11 and BR18 use the same test: a start date "has begun" when `effective_from <= max_local_today`.
- The service takes a clock, so tests fix the time (AC14, AC15, AC25).

## Scope write rule

| Scope level | Bound to one company | Read | Write |
|---|---|---|---|
| `company` | yes | `settings:read` + the company in scope | `settings:manage` + the company in scope |
| `location` | yes (its company) | same, by the company of the location | same |
| `employee` (later) | yes (the employee's company) | same | same |
| `global`, `division`, `position`, `employee_type` | no: one version applies to every company | `settings:read` | `settings:manage` + `company:access:all` |

BR27 covers every scope that is not bound to one company (D5). A division can serve several companies
(Q9), so a division value changes every company that uses the division.

## Version lifecycle

```mermaid
stateDiagram-v2
    [*] --> scheduled: create (not sensitive) or approve (sensitive)
    scheduled --> scheduled: correct before start
    scheduled --> cancelled: cancel before start
    scheduled --> effective: start date begins (derived)
    effective --> ended: effective_to passes (derived)
    cancelled --> [*]
    ended --> [*]
```

| Transition | Who | Guard | Side effects |
|---|---|---|---|
| → scheduled (create) | maker | BR3, BR4, BR9, scope write rule, idempotency key; advisory lock on `(key, scope_key)` | close the open-ended version (BR10); history row (BR19); activity log |
| scheduled → scheduled (correct) | maker | still future (BR11, BR12); no open pending change | history row `correct` with old and new value |
| scheduled → cancelled | maker | still future; no open pending change | `cancelled_at`; give the previous version back its earlier end date (BR12, AC18); history row `cancel` |
| scheduled → effective → ended | – | dates only | none (status is derived) |

For a sensitive entry, each of the three writes creates a pending change instead (BR14). The approval
then runs the same transaction as the direct write.

Lock order (D14). Every path takes its locks in this order, so no two paths wait on each other:

1. The scope lock: `LockParameterScope` on `(key, scope_key)`, or the lock on the workflow process key or
   the template key.
2. The pending change row: the conditional `UPDATE` of `DecideChangeStep`, or the insert of a new change.

An approval reads the change without a lock to learn its target and scope, takes lock 1, then runs
`DecideChangeStep`. The expiry job and a reject take no scope lock; they change only the change row with a
conditional `UPDATE … WHERE status = 'pending'`.
A reject and the expiry job wait on no lock after the change row, so they cannot close a wait cycle. When
an approval holds the scope lock and waits on a change row that a reject holds, the reject commits first.
The approval's `DecideChangeStep` then updates 0 rows and answers 409 (BR17).

## Pending change lifecycle

```mermaid
stateDiagram-v2
    [*] --> pending: submit (settings:manage)
    pending --> pending: approve a step that is not the last
    pending --> approved: approve the last step
    pending --> rejected: reject any step
    pending --> expired: start date begins first (job or decide)
    approved --> [*]
    rejected --> [*]
    expired --> [*]
```

| Transition | Who | Guard | Side effects |
|---|---|---|---|
| → pending | maker, not in act-as (BR37) | the same checks as the direct write; one open change per target and scope; the workflow version of the change's company, else the all-companies version (BR22) | copy the steps of the workflow version effective on the submit date (BR22); `impact` snapshot; set step 1 `due_at`; insert escalation job with `InsertTx`; notify the holders of step 1 (BR25); activity log |
| pending → pending | checker of the current step, not in act-as (BR37) | not the maker (BR15); password (BR16); `DecideChangeStep` updates one row (BR17); still future (BR18) | next step `due_at`; escalation job for it; notify its holders |
| pending → approved | checker of the last step | same | apply the change in the same transaction (version create, correct, or cancel; workflow or template version); history row with maker and checker; notify the maker |
| pending → rejected | checker of the current step | not the maker; `note` optional (D9) | history row; notify the maker |
| pending → expired | job, or a decide call | `effective_from <= max_local_today` | 409 `CHANGE_EXPIRED` to the decide call; notify the maker |

A step with a `condition` that is false for the change gets `skipped` at submit. A change keeps at least
one step: when every step is skipped, the submit answers 422.

The approver of a step is an account that holds the step's permission key and has the change's company
in scope. For a change at a scope not bound to one company, the approver also needs `company:access:all`.
A system position passes.

## Main flow: sensitive value

```mermaid
sequenceDiagram
    actor M as Maker
    actor C as Checker
    participant W as apps/web (BFF)
    participant A as apps/api settings
    participant Q as worker (River)
    M->>W: Ajukan (value, start date, reason)
    W->>A: POST /parameters/{key}/versions (idempotency_key)
    A->>A: validate (BR3, BR4, BR9, scope); db.InTx: change, steps, impact, notifications, InsertTx escalation job, settings_requests
    A-->>W: 202 pending change
    A->>Q: escalation job at step due_at
    C->>W: Setujui (password)
    W->>A: POST /changes/{id}/approve
    A->>A: verify password; db.InTx: DecideChangeStep, apply version (lock, BR10), history, notify maker
    A-->>W: 200
    Q->>A: job runs: step still waiting? notify escalation holders once (escalated_at)
```

## Reader

```mermaid
sequenceDiagram
    participant F as modules/<feature>
    participant R as platform/settings Reader
    participant P as Postgres
    F->>R: Resolve(tx, Key, Subject{company, location, division, position, employee_type}, business date)
    R->>P: ResolveSettingValue (one statement, division ancestors by recursive CTE)
    P-->>R: value, version id, or no row
    R-->>F: value + version id, or ErrNoValue
```

Cache (D10, ADR 0036 decision 4). Each process keeps the versions of each key it read and the division
parent map in memory, tagged with the `settings_revision` value it saw. Each `Resolve` first reads that
one row. When the revision changed, the reader drops the whole cache and reads again. A commit raises the
revision in its own transaction, so every read that starts after the commit sees it (BR34). A read that
starts before the commit may return the old value; BR34 asks only for the next read. On a miss the
reader stores the fresh rows under the revision it read first, so a commit between the two queries makes
the next read drop them. The parent map holds only `id`, `parent_id`, and `deleted_at`; a division id
that the map lacks is a miss. No message bus
takes part, so a lost message cannot leave a stale value.

A feature record that uses a value stores the version id next to it, so the record keeps the value it
used (success signal of README).

## Catalog sync

`cmd/migrate` runs goose, then the catalog sync of ADR 0036. The sync upserts `settings_parameters`,
`reference_list_kinds`, `workflow_processes`, and `templates` from the module registries. It inserts
the first version of a seeded workflow or template once, when the key has no version. The first
workflow version of `settings.change_approval` has one step: approver `settings:approve`, escalation
`company:access:all`. Its time limit and the template texts are seed data that an administrator then
changes through a pending change. Without this seed no sensitive change could be approved.

## Jobs and cross-module calls

| Name | Job kind (`apps/api/internal/platform/jobs/jobs.go`) | Trigger | Unique rule / idempotency | Retry |
|---|---|---|---|---|
| Step escalation | `settings_step_escalation` | `InsertTx` at each step start, `ScheduledAt` = `due_at` | unique args `(change_id, step_order)`; the worker exits when the step is no longer `waiting` or `escalated_at` is set (J03) | River default |
| Expire pending changes | `settings_expire_changes` (periodic, fixed `ID`) | every hour | conditional `UPDATE … WHERE status = 'pending' AND effective_from <= max_local_today` | River default |

| Caller | Callee | Call | Reason |
|---|---|---|---|
| `modules/settings` | `platform/rbac` | `CompanyScope(ctx, user)` | ADR 0035 |
| `modules/settings` | `platform/notify` | `Insert(ctx, tx, accountIDs, title, message, link)` | BR25 |
| `modules/settings` | `platform/activity` | `LogTx` | S02 |
| `modules/rbac` | `platform/rbac` | `CompanyScope` and the account company write | ADR 0035, D2 |
| future feature modules | `platform/settings` | `Reader.Resolve` | BR5–BR7 |
| `modules/settings` | `platform/csvimport` | `csvimport` reader and template, `importrun` store and chunk runner (planned) | BR41–BR56 (see Delta: Data Master import) |

## Delta: Data Master import

Status: `planned` ([plan](../../plans/2026-12-23-master-data-import.md)). Rules: `README.md` BR41–BR59. The same flow runs in `organization` (contract types) and `rbac` (divisions, positions); each module keeps its own routes, queries, and job kind (A04).

### Parts of the shared platform that this job uses

This job writes no parser, no template writer, no run store, no progress bar, and no upload control. It uses these parts of the merged platform (PR #95; docs: [`import-platform`](../import-platform/README.md)). The names below match the code on `staging` (checked 2026-12-23).

| Need | Platform part | Used for |
|---|---|---|
| N1 | `csvimport.Spec`, `ReadUpload`, `Read`, `Limits{MaxBytes, MaxRows}` (`apps/api/internal/platform/csvimport/`): byte and row limit, BOM, separator, header check, `#` comment rows, blank rows | BR41, BR43 |
| N2 | `csvimport.CheckRow`, `Issues` (`NewIssues`, first 200 kept, exact counters), `Issue{Row, Column, Code, Severity}`; the formula guard `CheckFormula` (`=`, `@`, tab, CR; `+` and `-` unless a number or a phone) | BR50, BR56 |
| N3 | `csvimport.ServeTemplate` and `WriteTemplate`: BOM, CRLF, header row, `#` note rows | BR44 |
| N4 | `importrun.Store` (`apps/api/internal/platform/importrun/`: `Create`, `Get` with owner scope `Scope`, `GetStatus`, `Enqueue`, `Start`, `AdvanceTx`, `Complete`, `Fail`), table `import_runs` (platform migration 00029): preview 30 minutes, result 7 days, payload = valid rows | BR50, BR54, BR59 |
| N5 | `importrun.RunChunks` with `FixedSpans` and `ChunkWriter` (one transaction per chunk with the progress update, resume at `chunks_done`), `HandleWorkError`, `ToStatus`, the daily `import_run_cleanup` job (`RegisterCleanup`) | BR42, BR51 |
| N6 | Contract components `ImportPreview`, `ImportRowIssue`, `ImportEnqueued`, `ImportRunStatus`, `ImportRunResult` (also `ImportSampleRow`, `ImportRunState`, `ImportIssueSeverity`) in `packages/contract/openapi/components/import.yaml` | `api.md` |
| N7 | Web (`apps/web/src/components/import/`): `ImportWizard` (the page body), `TemplateDownloadButton`, `CsvUploadPanel`, `ImportProgress`, `ImportRowErrors` (paged 20 per page), `deriveImportStep`, `ImportSteps`, `importConfirmText`; `apps/web/src/lib/`: BFF helpers `handleCsvUpload` and `handleCsvDownload` (`import-file-route.server.ts`), `uploadCsv` (`import-upload.ts`), `importStatusPollInterval` (`import-status-poll.ts`) | `ui.md` |

The platform gives a page body, `ImportWizard`, that takes slots (`uploadExtra`, `previewSummary`, `renderResult`). Each module supplies a config and its hooks. This job has three pages (settings, organization, rbac). Settings serves seven lists with one page and a per-list config.

### Steps

```mermaid
sequenceDiagram
    participant U as Administrator (browser)
    participant B as BFF (file route, server functions)
    participant A as Go API (owner module)
    participant R as import_runs (platform importrun)
    participant W as River worker
    U->>B: download template
    B->>A: GET template
    A-->>U: CSV (BOM, CRLF)
    U->>B: upload file (Unggah)
    B->>A: POST preview (multipart)
    A->>A: read file (limits), check rows, batched key and reference checks
    A->>R: Create run previewed (valid rows as payload, 30 min)
    A-->>U: review: counts, issues (200), sample rows
    Note over U: Pratinjau: the user reads the review, may upload again
    U->>U: confirm: valid and invalid counts
    U->>B: Jalankan Impor (import_id, mode)
    B->>A: POST execute
    A->>R: Enqueue previewed to queued, InsertTx job (unique), activity line
    A-->>U: 202 queued
    W->>R: read payload
    loop chunk of 500 rows
        W->>W: resolve references, write chunk and progress in one transaction
    end
    W->>R: Complete (result, payload null), activity line
    U->>B: poll status every 1 s
    B->>A: GET status
    A-->>U: state, progress, result
```

### Rules of the flow

1. The preview is the review. It writes no master data row (BR50). It runs in the request and is bounded by the row cap and the byte limit. Only `import_runs` holds the rows, and only the valid ones.
2. Execute is a separate action after the review (BR59). It needs a `previewed` run of the same owner. The check order is 404 (not found or foreign), 409 (not `previewed`), 400 `IMPORT_PREVIEW_EXPIRED`, 400 `ErrNoValidRows`. `Enqueue`, `InsertTx`, and the activity line commit in one transaction; a failure rolls back and leaves the run `previewed` (BR52, AC86).
3. A reference is resolved by code or name at the preview (to show errors) and again by the worker for each chunk with one `= ANY($1)` query per reference kind (BR51, D09). The payload holds codes and names, not ids, so a vanished record is caught and the row becomes `failed`.
4. The worker writes a chunk through the same service functions as the manual write, called with the chunk transaction (BR49). Create-only lists use `INSERT … ON CONFLICT DO NOTHING RETURNING`, so a key made by another writer counts as `skipped`. In mode `update`, a row whose key existed at the preview updates only the update columns of `api.md`, and an empty cell keeps the stored value (BR46). A row whose key was new at the preview (flag `new` in the payload) is only inserted, in both modes. If another writer creates that key after the preview, the insert hits the conflict and the row counts as `skipped`; the import never updates it. A run without the flag keeps the earlier decision at the execute.
5. Locks: the job takes the same advisory locks as the manual write of its list, inside the chunk transaction, with the namespaces of the registry in `.agents/skills/backend-database/references/queries.md` (none are new). A chunk holds a lock for one transaction only, so a manual write waits at most one chunk. Because of this, two runs of one list may overlap (BR52).
6. A second execute of one `import_id` finds a run that is no longer `previewed`: `Enqueue` returns `ErrNotPreviewed` and the handler answers 409. The unique job is the second guard (J03).
7. The job resumes after a crash or a retry at the next chunk (`chunks_done`), so a chunk never writes twice. A cancelled or invalid payload fails the run at once with a fixed code (`HandleWorkError`).
8. When the run is gone or expired at job start, the job fails with a fixed code and writes nothing.
9. The row cap keeps one job short: about 1,000 rows in at most 2 chunks. The queue gives one pattern for every import and the progress, not a long run. The measurement task T15 of the plan checks it with 1,000 location rows.
10. Settings parameter: `master_data.import.max_rows` is registered in the catalog (`apps/api/internal/platform/hrsettings/hrsettings.go`) with the global scope only and no approval flow, like the six parameters of `hr-core`. The module passes it to `csvimport.Limits`. The code holds no other value (BR43; archtest AC42).
