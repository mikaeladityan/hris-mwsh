# Notification (bell) — Data

Source of truth: `apps/api/migrations/00001_hris_init.sql` and the queries in
`apps/api/internal/modules/me/queries.sql` and `apps/api/internal/platform/db/queries.sql`.

## Model

```mermaid
erDiagram
    ACCOUNT ||--o{ NOTIFICATION : "receives"
    NOTIFICATION {
        string slug
        string type
        string title
        string message
        string link
        datetime read_at
        datetime created_at
    }
```

## Tables

| Table | Purpose | Key constraints | Indexes | Status |
|---|---|---|---|---|
| `notifications` | One notification for one account (BR31) | `slug` unique; FK `account_id` → `accounts` `ON DELETE CASCADE`; `type` enum `NotificationType` (`GENERAL`); `title` up to 200 characters; `link` up to 500 characters | `(account_id, created_at DESC, id DESC)` for the list and the count | implemented |

## Lifecycle

- A writer inserts rows with `read_at` null.
- The mark read sets `read_at` once.
- Nothing deletes a row. An account delete removes its rows by the cascade (D11).
