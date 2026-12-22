# Schedule — Flow

Rules: [README](README.md). Tables: [data.md](data.md). Endpoints: [api.md](api.md). Every item is `planned`.

## Roster state machine (BR13)

```mermaid
stateDiagram-v2
  [*] --> DRAFT: create or revision
  DRAFT --> SUBMITTED: submit (no BLOCK, WARN reasons given)
  SUBMITTED --> DRAFT: return (reason)
  SUBMITTED --> APPROVED: approve
  APPROVED --> LOCKED: lock
  LOCKED --> [*]: never edited
  [*] --> LOCKED: correction revision
```

Each transition is one atomic `UPDATE ... WHERE status = <from> AND row_version = <n>`. Zero rows answers 409 (D12). A LOCKED roster starts a new DRAFT revision (BR16) or a LOCKED CORRECTION revision (BR18, A5).

## Save, submit, approve, lock

```mermaid
sequenceDiagram
  participant W as Web server
  participant S as Schedule service
  participant DB as Postgres
  participant N as platform notify
  W->>S: PUT entries (row_version)
  S->>DB: idempotency lock then company entries lock
  S->>DB: replace entries where status DRAFT and row_version matches
  S-->>W: findings (BLOCK and WARN)
  W->>S: POST submit (warn reasons)
  S->>DB: conflict rules read, BLOCK refuses, WARN needs reasons
  S->>DB: UPDATE status SUBMITTED, store reasons and settings used
  W->>S: POST approve then POST lock
  S->>DB: UPDATE status, in one transaction
  S->>N: Insert notices once per employee (unique notice row)
  S->>DB: activity log in the same transaction
```

Lock order: idempotency request, then roster entries by company, then roster by location and period (data.md → Locks). Conflict rules read the Settings version for each rule at submit and keep the ids in `settings_used` (BR14, BR20).

## Revision and correction (BR16, BR18)

1. `Buat Revisi`: the service takes the location lock, checks the head is LOCKED and no open DRAFT or SUBMITTED revision exists, and copies the entries into a new DRAFT with `revision_no + 1` and `supersedes_id`.
2. `Koreksi Entri`: the service checks the date has begun and lies within the correction window (Settings key), copies the head, changes one entry, and writes the revision as LOCKED at once with the reason.
3. After a revision locks, an employee whose shift changed gets one notice per revision (BR23).

## Reader resolution (BR4 to BR10, BR19)

```mermaid
flowchart TD
  A["employee and date"] --> B["effective placement on the date"]
  B --> C["assignments by level: employee, employee type, position, division, location, company"]
  C -->|none| N1["NO_SCHEDULE_MATCH, reason NO_ASSIGNMENT"]
  C -->|several at one level| N2["SCHEDULE_AMBIGUOUS"]
  C --> D["pattern version on the date"]
  D -->|none| N3["NO_SCHEDULE_MATCH, reason NO_PATTERN_VERSION"]
  D -->|SHIFT| E["roster entry APPROVED or LOCKED"]
  E -->|none| N4["NO_SCHEDULE_MATCH, reason NO_ROSTER_ENTRY"]
  D -->|FIXED or FLEXIBLE| F["weekday row"]
  E --> G["shift or day off"]
  F --> G
  G --> H["calendar entry OFF, WORK, HALF"]
  H --> I["PLANNED, DAY_OFF, or SUBSTITUTE_UNDEFINED, with ids"]
```

A roster entry (APPROVED or LOCKED) beats the pattern (BR5). The work date is the local start date of the shift (BR7). The reader never writes.

## Copy previous (BR11)

The service reads the entries of the previous period of the same location and maps each shift by its code to the shift of the new roster. A code with no match becomes an empty cell and a finding. The copy runs in the same transaction as the create or the replace.

## Login landing and forced password change (BR26, BR30)

```mermaid
flowchart TD
  L["login or any page"] --> M{"must_change_password"}
  M -->|"yes, employee_id set"| P1["/me/change-password"]
  M -->|"yes, no employee_id"| P2["/account/change-password"]
  M -->|no| D{"backoffice destination"}
  D -->|yes| BO["/"]
  D -->|no| E{"employee_id"}
  E -->|yes| ME["/me/schedule"]
  E -->|no| BO
```

The guard is UX only. The API `RequirePerm` stays the authority.

## Jobs

No new River job in v1. A lock notifies in the same transaction (`notify.Insert`). Reminders are out of scope.

## Cross-module calls

| Caller | Callee | How | Rule |
|---|---|---|---|
| `me` | `platform/plannedwork` | in process, one read | A02, A08 |
| `attendance` (later) | `platform/plannedwork` | in process | A08 |
| `schedule` | `platform/placement` | effective placement read | A08 |
| `schedule`, reader | `platform/settings` | reader with the employee subject | BR20 |
| `schedule`, reader | `calendar` reader | calendar day entries (contract of the other branch, A4) | A4 |
| `schedule` | `platform/notify` | `Insert` in the transaction | BR23 |
