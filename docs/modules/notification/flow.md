# Notification (bell) — Flows

## Write (BR31)

```mermaid
sequenceDiagram
  participant M as Module service (for example settings)
  participant N as platform/notify
  participant DB as PostgreSQL
  M->>DB: begin transaction, write the change
  M->>N: Insert(tx, accountIDs, title, message, link)
  N->>DB: one row per distinct account id
  M->>DB: commit (or rollback: no notification)
```

The writer decides the recipients. The helper knows no module rule (A08). The first writer is the Settings change
workflow (`apps/api/internal/modules/settings/service_change.go`).

## Read and mark read (BR32)

```mermaid
sequenceDiagram
  participant B as Browser (bell)
  participant BFF as Web server function
  participant API as me routes
  B->>BFF: unread count every 60 s and on window focus
  BFF->>API: GET /me/notifications/unread-count
  B->>BFF: open the popover
  BFF->>API: GET /me/notifications?page&take=50
  B->>BFF: click a row (not in act-as, unread only)
  BFF->>API: POST /me/notifications/{slug}/read
  B->>B: open the link when it is an in-app path
```

The navigation does not wait for the mark read. A failed mark read shows no toast; the next refresh shows the server
state.

## Background work

None. The write runs in the writer's transaction.
