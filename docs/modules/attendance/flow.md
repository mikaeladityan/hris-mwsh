# Attendance — Flows

Rules: [README](README.md). Tables: [data.md](data.md). Endpoints: [api.md](api.md). Every item is `planned ([plan](../../plans/2026-12-23-attendance.md))`.

## Status lifecycle of a record

One record is one occurrence of planned work (data.md, A11). `daily_status` is a projection that the live write and the 15-minute job both compute (BR19).

```mermaid
stateDiagram-v2
    [*] --> PLANNED: record made by the job or the first punch
    PLANNED --> IN_PROGRESS: Clock In
    PLANNED --> NOT_CLOCKED_IN: job after the late limit
    NOT_CLOCKED_IN --> IN_PROGRESS: Clock In while the window is open
    IN_PROGRESS --> COMPLETE: Clock Out before the cut-off
    IN_PROGRESS --> MISSING_CLOCK_OUT: cut-off passes
    IN_PROGRESS --> MISSING_CLOCK_OUT: Clock In of the next occurrence (A9)
    MISSING_CLOCK_OUT --> COMPLETE: correction of the out time
    NOT_CLOCKED_IN --> COMPLETE: correction with in and out times
    PLANNED --> ABSENT: HR sets an absence
    NOT_CLOCKED_IN --> ABSENT: HR sets an absence
    ABSENT --> COMPLETE: correction replaces the absence
    COMPLETE --> [*]
```

| Transition | Who | Guard | Side effects | Status |
|---|---|---|---|---|
| PLANNED → IN_PROGRESS | Employee (own rows) | BR1, BR3, BR6 to BR8, BR12, BR26, BR36 to BR40, BR48 | punch, evidence, device, activity log, request opener for OUT_OF_ZONE (BR10) | planned |
| IN_PROGRESS → COMPLETE | Employee | before the cut-off (BR15), record not closed | punch, evidence, activity log | planned |
| IN_PROGRESS → MISSING_CLOCK_OUT (cut-off) | System (status job) | server time is at or after the cut-off | anomaly row, no out time | planned |
| IN_PROGRESS → MISSING_CLOCK_OUT (next Clock In) | Employee, in the transaction of the next Clock In | the next occurrence's window is open and the record has no out time | same anomaly row, `close_reason` set | planned |
| MISSING_CLOCK_OUT → COMPLETE | HR (`attendance:correct`) or the applier of an approved request | reason 10 to 1,000, row version, out after in, not in the future (BR22) | correction row, anomaly resolved, activity log | planned |
| any → ABSENT | HR | BR20, BR22 | correction row of target ABSENCE, anomaly ABSENT | planned |

A Clock Out for a record with a `close_reason` answers 422 `RECORD_CLOSED` (AC81, AC83).

## The cut-off of a Clock Out (BR15)

```
cutoff(record) = max(planned_end,
                     min(next_window_open, planned_end + cutoff_hours))
next_window_open = next planned start of the same employee (within 14 days) - window_before_minutes
```

A date can hold two or more periods (split shifts). The cut-off is computed for each period against the next period of the same employee, on the same date or later. With no next planned work, `next_window_open` is infinite, so the cut-off is the planned end plus `cutoff_hours`. The planned end of a night shift is the instant on the next calendar date (BR16). The reader gives the next planned start (change request S4). The status job and the Clock Out service use one function for the cut-off, so a test with a fake reader and a fake clock proves AC19, AC65, AC66, AC79, and AC80 once.

## Punch flow

```mermaid
sequenceDiagram
    actor E as Employee phone
    participant W as apps/web (BFF)
    participant A as apps/api attendance
    participant R as Redis
    participant P as platform (plannedwork, settings, storage)
    participant D as Postgres
    E->>W: Absen Masuk
    W->>A: POST /me/challenges
    A->>R: SET challenge with 120 s life
    A-->>W: challenge
    E->>E: read GPS, take selfie
    W->>A: POST /me/clock-in (multipart, idempotency_key)
    A->>A: size, magic bytes, key replay, privacy, window
    A->>D: BEGIN, take shared employee lock
    A->>P: read planned work, Settings
    A->>A: accuracy, zone, flags, note rule
    A->>D: insert record if absent, close earlier open record, insert punch and evidence row
    A->>R: delete challenge (compare and delete)
    A->>P: put selfie object
    A->>D: activity log, request opener (OUT_OF_ZONE), COMMIT
    A-->>W: 201 with the stored punch
```

Order that matters (D03, S11):

1. The selfie object goes to storage **before** the transaction commits and is deleted if the transaction fails (the `file-upload` pattern). An orphan object cannot be reached: its key is random and no row names it. If the delete after a rollback fails, the service logs it. TBD <!-- verify: the plan task reads file-upload references for the orphan rule -->.
2. The challenge delete runs inside the transaction. A delete that removes nothing rolls back (T7).
3. The note rule runs before any write: a refused or noted-but-missing punch writes no punch row. A REFUSE or an always-refused case writes an attempt row in its own short transaction (BR41).

## Locks and order (state the lock of each check, L233)

The shared per-employee lock belongs to `platform/plannedwork` (namespace `7_311_001`, registry in `.agents/skills/backend-database/references/queries.md`; second key `hashtext(employee_id)` because employee ids are text). Attendance declares no namespace of its own.

| Step | Writer | Lock or guard | Reason |
|---|---|---|---|
| 1 | Clock In (first punch of a record) | `pg_advisory_xact_lock_shared` of the employee | A roster save takes the exclusive lock. One winner per pair (BR24, AC33) |
| 2 | Clock In | `INSERT ... ON CONFLICT DO NOTHING` on the record, then `SELECT ... FOR UPDATE` of the record | Parallel Clock In of one occurrence gives one record and one punch (AC5) |
| 3 | Clock In of the next occurrence | `SELECT ... FOR UPDATE` of every open record of the employee (work dates of yesterday, today, tomorrow), ordered by work date and occurrence number, then the atomic `UPDATE` of the earlier open record (`CloseOpenRecordsBefore`) | Two Clock In requests for different occurrences and a Clock Out of the earlier record serialize on the same ordered row locks. The loser of the Clock Out sees zero rows (AC83, AC86) |
| 4 | Clock Out, breaks | Atomic `UPDATE` with the open-state condition. No employee lock | The roster cannot change after attendance exists (BR24) |
| 5 | Correction | `SELECT ... FOR UPDATE` of the record, then the row version check | Two corrections give one winner (BR42, AC54) |
| 6 | Retention job | `FOR UPDATE SKIP LOCKED` on the evidence rows, and a skip of a punch with an open request | A correction never fails for lost evidence (AC55) |
| 7 | Status job | `FOR UPDATE SKIP LOCKED` on the record, then the rebuild | A rebuild equals the live write (AC22) |
| 8 | Geofence version create | `SELECT ... FOR UPDATE` of the location row, the `EXCLUDE` constraint, and a zone count check | One open version per location, at most 100 zones |

Lock order for one transaction: schedule locks (company, chain, employee exclusive, ascending id) → attendance employee lock (shared) → record row → punch rows → Redis delete at the end. Attendance never takes a schedule lock except through the shared employee lock. The change requests S2 and S3 put this order into the schedule docs.

Plan rule 11: each of steps 1, 2, 3, and 5 gets a held-lock test (hold the lock in one transaction, run the other path, assert the wait or the refusal).

## Daily status and the job

| Name | Job kind (`apps/api/internal/platform/jobs/jobs.go`) | Trigger | Unique rule | Retry | Status |
|---|---|---|---|---|---|
| Status rebuild | `attendance_status_rebuild` (kind constant, TBD at the plan task) | River periodic, every 15 minutes (code invariant) | unique by kind, a period of 15 minutes | 3 times, backoff | planned |
| Evidence retention | `attendance_evidence_retention` | River periodic, daily | unique by kind and run date | 5 times; after the last failure a notification to the holders of `attendance:correct` (BR25) | planned |
| Attempts cleanup | `attendance_attempts_cleanup` | River periodic, daily | unique by kind and run date | 3 times | planned |

Live writes (BR19, QA Q4): a Clock In, a Clock Out, a Start Break, and an End Break call the same rebuild for their record inside the same transaction as the punch or break (`rebuildRecordIn`). A failure of the rebuild rolls back the whole write. The status and the anomalies of the day, for example OUT_OF_ZONE or BREAK_OVER, show at once. A correction already resolves anomalies in its own transaction. The 15-minute job stays the safety net and gives the same result.

- The status rebuild reads the schedule reader for the `occurrences` (each with `occurrence_no`) of the last 3 days and the next hour. It creates a record row for a planned occurrence with no punch (status PLANNED or NOT_CLOCKED_IN) and sets the anomalies NOT_CLOCKED_IN (after the planned start plus the Settings key `attendance.anomaly.not_clocked_in_after_minutes`, first value 60: at start plus 60 minutes nothing, at start plus 61 minutes the anomaly, AC23), OPEN_PAST_END (2 hours after the planned end, A10), MISSING_CLOCK_OUT (at the cut-off), LATE, EARLY_LEAVE, BREAK_OVER, BREAK_OPEN, OUT_OF_ZONE. It also runs for one record on each live write (`RebuildDay`).
- BR32 says "a job flags the pair of punches". The design checks the speed **inline** at the punch (it needs the last stored point and must be able to REFUSE, AC52). No River job exists for it. Deviation recorded in the plan notes.
- BR44 (more than 20 corrections by one actor in one local day) is checked inline in the correction transaction. The 21st correction sends one notification through `platform/notify` to the holders of `attendance:audit:read`. A later one sends none (AC57).

## Cross-module calls

All are interfaces in `apps/api/internal/platform/` (package names are proposals for the plan), wired in `internal/app` (A03, A08).

| Caller | Callee | Purpose | Direction | Status |
|---|---|---|---|---|
| attendance | `platform/plannedwork` reader | Planned work answer, next planned start, calendar effect (through the reader), work mode, Area WFA id (BR1, BR2, BR13, BR15, BR17) | attendance reads | planned (depends on `feature/schedule`) |
| `schedule` (roster save, revision, correction) | attendance, port in `platform/plannedwork` | Which pairs have attendance (BR24) | schedule calls attendance | planned |
| attendance | `platform/settings` reader | The ten keys (the nine of BR30 and `attendance.anomaly.not_clocked_in_after_minutes`) | reads | planned |
| attendance | `platform/storage` | Put, delete, presign the selfie | writes, reads | planned |
| attendance | `platform/activity` | One line for each mutation (BR34) | writes | planned |
| attendance | `platform/notify` | BR44 alert, retention failure alert, OUT_OF_ZONE notice to the Atasan | writes | planned |
| attendance | `platform/privacynotice` `Reader.Status` (real reader, on `staging`) | Is the notice acknowledged: `Compliant` false gives 422 `PRIVACY_NOT_ACKNOWLEDGED` (BR26). No fallback implementation | reads | planned (ARC decision 2026-12-23, replaces the proposed `PrivacyAckReader`) |
| attendance | `OvertimeOrderReader` (declared by attendance, implemented by overtime) | An approved order for a day off (BR18). Until `overtime` ships, the wired implementation answers "none", so a day off stays closed | reads | planned (new port, added by design) |
| Permohonan | `AttendanceRequestApplier` (attendance) | Apply an approved request inside the approval transaction (BR23) | Permohonan calls attendance | planned (a proposal for the Permohonan pipeline) |
| attendance | `OpenRequestReader` (Permohonan) | Open requests per punch, for retention (BR25) | attendance reads | planned (proposal) |
| attendance | `RequestOpener` (Permohonan) | Open `OUT_OF_ZONE_REVIEW` (BR10). The wired implementation is a no-op until Permohonan ships | attendance calls Permohonan | planned (new port, added by design) |

A port that has no real implementation yet has a wired default that fails closed where a wrong answer would let a punch through (`OvertimeOrderReader`), and fails open only where the README says so (A2: privacy). The default implementations live in `internal/app` and their tests prove the answer.

## The approval of a request

```mermaid
sequenceDiagram
    participant H as Permohonan (approve step)
    participant A as attendance applier
    participant D as Postgres
    H->>D: BEGIN
    H->>A: Apply(employee, work date, kind, times, reason, request id)
    A->>A: deadline, kind rules, one open request per employee, date, kind
    A->>D: lock record, check row version, insert correction (source REQUEST), update record, resolve anomaly
    A-->>H: correction id
    H->>D: mark request approved, COMMIT
```

Approval and correction commit together. No state exists where a request is approved and the correction is missing (AC30). A rejection changes nothing (AC30). The deadline error `DEADLINE_PASSED` comes from the applier (AC77).

## Evidence opening

An opening by a person other than the owner takes four steps in one request: scope check (404 outside), key check (403), a presigned URL of 60 seconds per object, and one activity line with the actor and the record id (BR27, AC37). A record whose evidence is gone returns an empty list and the text "Bukti sudah dihapus sesuai masa simpan."
