# Announcement — Flows

Rules: [README](README.md). Tables: [data.md](data.md). Endpoints: [api.md](api.md). Every item is `planned`.
The user decided that no approval step exists (Q1), so the lifecycle has no review state and no Settings workflow.

## Status lifecycle

The status belongs to a version (BR2). An announcement shows the status of its current version.

```mermaid
stateDiagram-v2
    [*] --> DRAFT: create (announcement:manage)
    DRAFT --> PUBLISHED: publish now (announcement:publish)
    DRAFT --> SCHEDULED: schedule (announcement:publish)
    SCHEDULED --> PUBLISHED: worker at publish_at
    SCHEDULED --> DRAFT: cancel schedule (announcement:publish)
    PUBLISHED --> SUPERSEDED: a newer version publishes
    PUBLISHED --> EXPIRED: display end passes, or expire now (announcement:publish)
    EXPIRED --> ARCHIVED: archive (announcement:publish)
    DRAFT --> [*]: delete (announcement:manage)
```

| Transition | Who | Guard | Side effects | Status |
|---|---|---|---|---|
| (new) → DRAFT | author | scope of the audience (BR7); audience mode and limits (BR6, BR26, BR27) | activity log | planned |
| DRAFT → PUBLISHED | publisher | at least one recipient (BR8); idempotency key (BR14); not in act-as (DD5) | recipients fixed on the first publish; the previous PUBLISHED version becomes SUPERSEDED (BR4); hash and Settings versions stored (BR1, BR23); activity log; job `announcement_notify` in the same transaction (BR21) | planned |
| DRAFT → SCHEDULED | publisher | `publish_at` is in the future; idempotency key | activity log | planned |
| SCHEDULED → DRAFT | publisher | the version is still SCHEDULED | `publish_at` cleared; activity log | planned |
| SCHEDULED → PUBLISHED | worker | `publish_at <= now`; the version is still SCHEDULED | as DRAFT → PUBLISHED, with the publish date as the business date (BR11) | planned |
| PUBLISHED → SUPERSEDED | the publish of a newer version | same transaction as that publish | none | planned |
| PUBLISHED → EXPIRED | worker, or publisher ("expire now") | `display_ends_at <= now` for the worker | `ended_at` set; activity log | planned |
| EXPIRED → ARCHIVED | publisher | – | activity log | planned |

Every transition is one conditional `UPDATE … WHERE status = <from>`; 0 rows answers 409 `INVALID_TRANSITION` (D12). The database trigger
`announcement_versions_guard` refuses every other pair and every change of a published text (D13, data.md).

## Publish (the main flow)

```mermaid
sequenceDiagram
    actor H as Publisher
    participant W as apps/web (BFF)
    participant A as apps/api
    participant Q as worker (River)
    H->>W: Terbitkan (idempotency_key)
    W->>A: POST /announcements/{id}/versions/{n}/publish
    A->>A: db.InTx: lock request key, lock announcement row
    A->>A: replay check, state check, claim the recipient snapshot (first publish only)
    A->>A: resolve and insert recipients (only after a claim), supersede the old version, set PUBLISHED, store hash and Settings versions
    A->>A: write the activity log, insert job announcement_notify (InsertTx)
    A-->>W: 200
    Q->>Q: after commit: write notifications in chunks, push jobs follow
```

### Lock order (D14)

1. Advisory lock on the request key (namespace `7_310_001`, "Announcement idempotency request"; registered in the lock registry by the plan; second key: the request key). It makes two requests with one key wait for each other, so the replay check below sees the first result.
2. `SELECT … FOR UPDATE` of the `announcements` row. Every transition of one announcement queues here.
3. The version row, through the conditional `UPDATE`.

Check before side effect (L233): inside the lock the service reads `announcement_requests` for `(actor, key)`. Same key and same hash returns the stored result and does nothing else. Another hash answers 409 `IDEMPOTENCY_CONFLICT`. A different key for the same transition loses on the conditional update and answers 409 `INVALID_TRANSITION` (AC23). The request row is inserted in the same transaction as the effect, so a failed publish leaves no row.

The acknowledge route takes `FOR SHARE` on the version row inside its transaction, so the status cannot change from PUBLISHED to SUPERSEDED or EXPIRED between the check and the insert (BR15; the L356 pattern). The publish `UPDATE` waits for the running acknowledgements, and a later acknowledgement sees the new status and answers 409.

### Audience resolution

Order in the publish transaction, after the replay check and the state check (design review a4-F2): (1) `ClaimRecipientSnapshot`, a conditional `UPDATE … WHERE recipients_fixed_at IS NULL`, under the announcement row lock. (2) Only when it changed one row: `ResolveAudienceEmployeeIDs` (platform/placement, data.md) and then `InsertRecipients` with no conflict clause. When the claim changes no row, the snapshot exists and the service skips both steps (a correction, BR10). A failure in step 2 (zero recipients, too many, or a database error) rolls back the transaction, so the claim is undone and nothing is half set. The resolver takes the business date of the request (the publish date, `BUSINESS_TIME_ZONE`). Rules:

- Mode `filters`: ACTIVE employees whose company is in the audience companies (or any company when `all_companies`), whose effective assignment on the date matches every filled dimension (AND between dimensions, OR inside one; a division filter includes the child divisions).
- Mode `employees`: the listed employees that are ACTIVE on the date.
- An employee with no effective assignment on the date matches a filter on a dimension only if the dimension is empty (the assignment columns are empty strings in `GetEffectivePlacement`).
- More rows than `announcement.max_recipients` answers 422 `AUDIENCE_TOO_LARGE`; zero rows answers 422 `NO_RECIPIENTS` [changed 2026-12-23]. The limit is a protection of the system (S22). It is a Settings parameter of the announcement category, read through `Reader.Resolve` in the same transaction; its schema ceiling (20,000) is the hard limit in code. The first value is 5,000 [Menebak]. A reader with no value fails closed (422 that names the key, AC55). The recipients are inserted with one `INSERT … SELECT unnest` statement (D09).

A correction does not resolve again and never changes the recipient list: it keeps the snapshot of the first publish, even when employees matched the audience later (BR10, AC48).

### Current version and a scheduled correction (design review a1-F1)

The current version of an announcement is its latest PUBLISHED version. A SCHEDULED or DRAFT correction is never current. Until the correction publishes, the own list and page show the PUBLISHED version,
and the acknowledge route accepts that version (AC47). At the publish, `SupersedeCurrent` and the transition DRAFT or SCHEDULED → PUBLISHED run in one transaction, so there is no moment without a current
version and no moment with two. A late acknowledgement of the old version by a recipient with no row for it then answers 409 `VERSION_NOT_CURRENT`, and the body names the new version. A recipient that already acknowledged the old version gets 200 and the existing row.

### Text check in the publish (BR28) [new 2026-12-23]

Inside the publish transaction, after the state check and before the claim, the service runs the Markdown check of `data.md` → Text format on the draft body. A body that fails answers 422 `VALIDATION_ERROR` on the field `body` and changes nothing. The same check runs at every draft save. A body cannot change after the publish (BR3), so the check at the publish is a second barrier for rows written by an older code path.

### Settings reads in the publish

The publish reads `announcement.default_display_days` only when `display_ends_at` is null, computes the display end as the publish time plus that many days (AC21), and stores the version id in `settings_versions`. The reader fails closed: no version of the key answers 422 and names the key (Settings BR7). The defaults of the form (`ack_required_default`, `default_display_days`) are read by `GET /form-config`; the request sends explicit values, so the server never fills `ack_required` from a default.

## Acknowledge

```mermaid
sequenceDiagram
    actor E as Employee
    participant W as apps/web (BFF)
    participant A as apps/api
    E->>W: Saya Sudah Membaca
    W->>A: POST /me/announcements/{id}/acknowledgements (version_id, content_hash)
    A->>A: db.InTx: employee of the token account, own recipient row, lock the latest PUBLISHED version FOR SHARE
    A->>A: existing row for this recipient and version_id with the same hash? then 200 with that row
    A->>A: else: version is the current PUBLISHED one, requires acknowledgement, hash equals the stored hash; if not, 409 VERSION_NOT_CURRENT
    A->>A: insert the acknowledgement (ON CONFLICT returns the existing row), activity log
    A-->>W: 201 first, 200 repeat
```

The employee is read from the token account (`employees.account_id`). A missing employee, a missing recipient row, or a draft answers 404 (BR17, AC32). The service first looks for an existing row of this recipient for the requested `version_id`. If the row exists and its hash equals the request hash, the answer is 200 with that row, even when the version is no longer current (BR16). If no row exists, an old version, an expired one, or another hash answers 409 `VERSION_NOT_CURRENT` (BR15). Two parallel requests give one row by `UNIQUE (recipient_id, version_id)`; the loser re-reads and returns the existing row (AC28, L393).

## Jobs and cross-module calls

| Name | Job kind (`apps/api/internal/platform/jobs/jobs.go`) | Trigger | Unique rule / idempotency key | Retry | Status |
|---|---|---|---|---|---|
| Publish due | `KindAnnouncementPublishDue` (`announcement_publish_due`) | Periodic, every minute, fixed `ID` (J09). Takes the SCHEDULED versions with `publish_at <= now` through the partial index and runs the publish of each in its own transaction | The conditional `UPDATE … WHERE status = 'SCHEDULED'`; a version that is no longer SCHEDULED is skipped (AC18, AC19) | River default; one version failing does not stop the others | planned |
| Expire due | `KindAnnouncementExpireDue` (`announcement_expire_due`) | Periodic, every 5 minutes, fixed `ID` (J09). PUBLISHED versions with `display_ends_at <= now` become EXPIRED | The conditional `UPDATE … WHERE status = 'PUBLISHED'` | River default | planned |
| Notify | `KindAnnouncementNotify` (`announcement_notify`) | `InsertTx` in the publish transaction. Args: announcement id, version id, `after` (the last recipient id of the previous chunk). Ids only (J04) | River unique args `(version_id, after)`. A chunk writes its notifications, inserts the next chunk job, and completes itself in one transaction, so a retry never repeats a committed chunk (J03; the exact River call, `JobCompleteTx`, is confirmed in the plan [Kemungkinan Besar]) | 3 attempts, default back-off; a failure leaves the publish and the acknowledgements as they are (BR21) | planned |
| Remind | `KindAnnouncementRemind` (`announcement_remind`) | Periodic, every hour at minute 0, fixed `ID` (J09) [changed 2026-12-23: was daily at a fixed hour]. A run does nothing before the hour `announcement.reminder_hour` (`Asia/Jakarta`) of the offset day; at or after it, the run sends for each PUBLISHED version with a due date, to the recipients that have not acknowledged, whose employee is ACTIVE, on each offset of `announcement.reminder_offsets` before the due date. A run that missed the hour sends later the same day (AC56) | `InsertReminder … ON CONFLICT DO NOTHING RETURNING`: a returned row means "send" (AC40); a row limit per run, the rest next run | River default | planned |

Cross-module calls (the calling module documents them; this module has no import of another module, A02):

| Call | From → to | Rule |
|---|---|---|
| Company scope of the actor | `modules/announcement` → `platform/rbac` `CompanyScope` | read on each request (ADR 0035 §4) |
| Audience resolution and effective placement | `modules/announcement` → `platform/placement` | one set-based statement (D09) |
| Defaults, display days, reminder offsets, templates | `modules/announcement` and the worker → `platform/settings` `Reader` | fail closed on `ErrNoValue` |
| Notifications and Web Push | the `announcement_notify` and `announcement_remind` workers → `platform/notify` `InsertAndPush` | in-app rows first; push follows by the Settings types (notification BR33–BR35) |
| Own list, own page, acknowledge | `modules/me` handler → `platform/announcementread` | the package holds the SQL and the rules of the employee side, so `me` only calls it (`privacy-notice` pattern) |
| Activity log | every service → `platform/activity` `Writer.LogTx` | BR25 |

### Notification text (design decision DD3)

The text of the publish notice, the reminder, and the schedule-cancelled notice (next section) comes from three Settings templates of kind "notification text":
`announcement.published_notice`, `announcement.reminder_notice`, and `announcement.schedule_cancelled_notice` (placeholders: the announcement title, the due date). The code holds no sentence.
The link of the first two is `/me/announcements/{id}`; the third links to `/announcement/{id}`. The notification type stays `GENERAL` (A9).

### A scheduled publish that finds no recipient (design decision DD4)

`NO_RECIPIENTS` is a 422 answer for a request. A job has no request, so the worker moves such a SCHEDULED version back to DRAFT in its own transaction, clears `publish_at`,
writes the activity line "Penjadwalan dibatalkan: tidak ada penerima", and notifies the account that scheduled it with the template `announcement.schedule_cancelled_notice`. The same happens for
`AUDIENCE_TOO_LARGE`. The version is never PUBLISHED with no recipient.

## Failure and repeat behavior

| Case | Result |
|---|---|
| The publish transaction rolls back | No status change, no recipient row, no request row, no job (AC39) |
| The notify job fails or the push service fails | The publish and the rows stay; River retries the chunk; a push failure follows `notification` BR33 |
| The expiry job runs twice, or the expire action and the job run together | One effect; the conditional `UPDATE` makes the second a no-op or a 409 |
| An employee is SUSPENDED after the publish | The recipient row stays; the reminder job skips it; HR sees the state (A4) |
| A correction publishes while an acknowledgement runs | The acknowledgement holds `FOR SHARE`; the publish waits, then the old version is SUPERSEDED and a late acknowledgement of it answers 409, or 200 with the existing row when this recipient already acknowledged that version |
