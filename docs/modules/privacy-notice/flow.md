# Privacy notice — Flows

Every flow is `planned`. Rules: [README](README.md). Endpoints: [api.md](api.md). Tables: [data.md](data.md).

## F1. Version lifecycle

```mermaid
stateDiagram-v2
  [*] --> DRAFT: create
  DRAFT --> IN_REVIEW: submit
  IN_REVIEW --> DRAFT: reject at any step
  IN_REVIEW --> PUBLISHED: final approval
  DRAFT --> [*]: delete (never submitted)
  PUBLISHED --> [*]
```

A published version is never edited or unpublished. A new version replaces it for the readers.

## F2. Submit

```mermaid
flowchart TD
  A["POST submit with key"] --> B{"Key seen?"}
  B -->|"same hash"| R1["Return the first answer"]
  B -->|"other hash"| X1["409 IDEMPOTENCY_KEY_REUSED"]
  B -->|"new"| C{"Draft valid? category, company, limits"}
  C -->|"no"| X2["422"]
  C -->|"yes"| D{"Every step has an active holder in scope?"}
  D -->|"no"| X3["422 WORKFLOW_STEP_NO_APPROVER"]
  D -->|"yes"| E["Lock counter, assign version_no at the first submit"]
  E --> F["Compute material and content_hash"]
  F --> G["Set IN_REVIEW, new round, copy steps, activity log, InsertTx notify"]
```

Material rule: a version is material when a selected category is in `privacy_notice.material_categories`, or when no earlier version is published for any company of its audience (BR6).

## F3. Review step

```mermaid
sequenceDiagram
  actor Reviewer
  participant API
  participant DB
  participant River
  Reviewer->>API: POST steps/approve
  API->>DB: conditional UPDATE of the current step (author is not the actor, key held)
  alt 0 rows
    API-->>Reviewer: 409 STEP_NOT_CURRENT or 403
  else 1 row
    API->>DB: insert decision row
    alt last step
      API->>DB: set PUBLISHED and published_at
      API->>River: InsertTx privacy_notice_publish_notify
    else next step
      API->>DB: open the next step with due_at
      API->>River: InsertTx notify and schedule escalation
    end
    API-->>Reviewer: 200
  end
```

A reject sets the step `REJECTED`, stores the reason in the decision row, returns the version to `DRAFT`, and notifies the author.

## F4. Time limit

A River job `privacy_notice_step_escalation` runs at `due_at`. If the step is still `WAITING`, it sets `escalated_at` and notifies the holders of the escalation key once. The escalation key may decide the step after that time.

## F5. Publish notification

```mermaid
flowchart LR
  P["Final approval commits"] --> J["River job privacy_notice_publish_notify"]
  J --> K["Select the accounts of the audience in chunks"]
  K --> L["Insert privacy_notice_notices ON CONFLICT DO NOTHING"]
  L --> M["platform/notify for the new rows only"]
```

A failure retries the chunk. A rerun sends no second message. The publish itself is never rolled back (BR16).

## F6. Employee acknowledgement

```mermaid
flowchart TD
  A["GET /me/privacy-notice"] --> B{"Account has an employee?"}
  B -->|"no"| C["applicable false"]
  B -->|"yes"| D["Status(employee, business date)"]
  D --> E{"Required and not compliant?"}
  E -->|"no"| F["Show: nothing to read"]
  E -->|"yes"| G["Show text and the button"]
  G --> H["POST acknowledgements (version_id, content_hash)"]
  H --> I{"act-as?"}
  I -->|"yes"| X1["403 ACT_AS_BLOCKED"]
  I -->|"no"| R{"Row exists for employee, version, and hash?"}
  R -->|"yes"| L2["200 existing row"]
  R -->|"no"| J{"Version and hash are the current ones?"}
  J -->|"no"| X2["409 VERSION_NOT_CURRENT"]
  J -->|"yes"| K["INSERT ON CONFLICT DO NOTHING, activity log"]
  K --> L["201 first, 200 repeat"]
```

## F7. Status reader (for attendance)

```mermaid
flowchart TD
  S["Status(employee, date)"] --> E{"Employee exists?"}
  E -->|"no"| N["required = no"]
  E -->|"yes"| P["Placement on the date: company, employee type"]
  P --> V["Latest published material version for the audience"]
  V --> Q{"Found?"}
  Q -->|"no"| N
  Q -->|"yes"| A{"Acknowledged a version published at or after it?"}
  A -->|"yes"| C["compliant = yes"]
  A -->|"no"| G{"Has an earlier acknowledgement and published date <= date < published date + D?"}
  G -->|"yes"| C
  G -->|"no"| U["compliant = no, required_version_id"]
```

The grace applies only inside the half-open interval [published date, published date + D) (BR11). With D = 7 and the published date 2027-03-01, 2027-03-07 is compliant and 2027-03-08 is not. With D = 0 the interval is empty. After it, an older acknowledgement never makes the employee compliant. The "acknowledged a version published at or after it" test counts a later minor version (BR10).

The acknowledgement path (F6) checks a stored row first: an acknowledgement of this employee for the sent version and hash returns 200 with that row, before the check for the current version (BR13, BR14).

The reader reads only stored rows (BR15). It never trusts a client flag. Attendance refuses normal attendance on `compliant = no` and keeps its own emergency path.
