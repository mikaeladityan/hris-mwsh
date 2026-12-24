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

## Web Push data

```mermaid
erDiagram
    ACCOUNT ||--o{ PUSH_SUBSCRIPTION : "registers (max 3)"
    PUSH_SUBSCRIPTION {
        string endpoint_hash
        string endpoint
        string p256dh
        string auth
        string vapid_key_id
        datetime created_at
        datetime updated_at
    }
```

| Table | Purpose | Key constraints | Indexes | Migration file | Status |
|---|---|---|---|---|---|
| `push_subscriptions` | One Web Push subscription of one browser for one account (BR36, BR38) | PK `id`; `UNIQUE (endpoint_hash)`; FK `account_id` → `accounts` `ON DELETE CASCADE`; `CHECK (endpoint_hash = encode(sha256(convert_to(endpoint, 'UTF8')), 'hex'))`; `CHECK (endpoint ~ '^https://' AND char_length(endpoint) <= 2048)`; `CHECK (char_length(p256dh) = 87 AND char_length(auth) = 22)` | `(account_id)` for the fan-out and the device count | `apps/api/migrations/00005_push_subscriptions.sql` | implemented |

Columns in words: `id` and `slug` are not needed by any route, so only `id` (random text, like `notifications`) exists. `vapid_key_id` is the lower-case hex SHA-256 of the VAPID
public key bytes that the subscription was made with (BR42). The endpoint and both keys are secrets of the device: no API response and no log line carries them (BR48).

Decisions:

| Decision | Choice | Reason |
|---|---|---|
| Natural key | `endpoint_hash` is stored and unique; the CHECK ties it to `endpoint`, so a bad client or bug cannot store two hashes | The path of the routes uses the hash; a btree on 2,048 characters is avoided |
| Takeover (BR38) | `INSERT … ON CONFLICT (endpoint_hash) DO UPDATE SET account_id, p256dh, auth, vapid_key_id, updated_at` | One owner per endpoint; the repeat by the same account is the same statement (S11 by natural key) |
| Device cap (BR39) | Service check under `pg_advisory_xact_lock(hashtext(account_id))` inside `db.InTx`: count the account's rows except this endpoint, refuse at 3 (D14) | A cap is not a row constraint; a parallel test (T07) proves it. D13 gap: no trigger, by choice |
| Delete strategy (D11) | Hard delete: turn off, logout, 404 or 410, key mismatch, the send-time SSRF check, account cascade | Device state has no history value |
| Delivery result | Not stored (A6) | Volume; the log counter is enough |
| Notification row | No new column. The job stores ids only (J04) | BR33: the row is the record |
| `NotificationType` | Unchanged (`GENERAL`). A module that needs a push type adds its enum value in its own change | Q1 |

Before the migration is written, the plan greps `scripts/`, seeds, and test fixtures for `push_subscriptions` (none exist: the table is new) and checks that the account delete
helpers of tests list the new table (L137, L290).

## Queries (Web Push)

| Query (sqlc name) | Used by | Notes (lock, join, page) | Status |
|---|---|---|---|
| `UpsertPushSubscription` | `me` register service | Inside the advisory lock; returns `endpoint_hash`, `created_at`, and the previous owner | implemented |
| `LockPushDevices` | `me` register service | `pg_advisory_xact_lock` on the account, taken first in the transaction (D14) | implemented |
| `CountPushSubscriptionsExcept` | `me` register service | `account_id` and `endpoint_hash <>` | implemented |
| `GetPushSubscriptionByHash` | status check | `WHERE endpoint_hash AND account_id` (own row, S05) | implemented |
| `DeletePushSubscriptionByHash` | turn off, logout | Same predicate; 0 rows → 404 | implemented |
| `ListPushTargets` | fan-out job | One join of `notifications` and `push_subscriptions` for a list of notification ids, with a row limit (no N+1, D09) | implemented |
| `GetPushSendRow` | send job | One notification and one subscription by id, joined with `subscription.account_id = notification.account_id`; no row cancels the job (owner check, BR38, AC74) | implemented |
| `DeletePushSubscriptionByID` | send job | On 404, 410, blocked address | implemented |
| `DeleteStalePushSubscription` | send job | On a key mismatch (AC65): the key id is in the predicate, so a row registered again with the new key stays | implemented |
| `InsertNotification` (changed) | `platform/notify` | `:many`, `RETURNING id, account_id`; same statement and transaction | implemented |

## Settings parameters (read by this module)

Registered in the code catalog (BR2, BR35 of Settings). Global scope only. Details: `docs/modules/settings/README.md` → Catalog entries of other modules.

| Key | Value | Default (first value) | Sensitive |
|---|---|---|---|
| `notification.push_types` | object `{"types": [NotificationType…]}`, unique items | `{"types":["GENERAL"]}` | no |
| `notification.push_content_mode` | enum `generic`, `full` | none (a sensitive key takes no first value; the sender uses `generic` while it has no version) | yes (approval) |
| `notification.push_ttl_seconds` | integer 60 to 2,419,200 | 86,400 | no |
| `notification.quiet_hours` (planned) | object `{"enabled": boolean, "start": "HH:MM", "end": "HH:MM", "time_zone": IANA name}`, all four required, no extra property | `{"enabled":false,"start":"22:00","end":"06:00","time_zone":"Asia/Jakarta"}` | no |

### Quiet hours value (planned, BR49, BR50, BR54)

- Schema (JSON Schema): `start` and `end` match `^([01][0-9]|2[0-3]):[0-5][0-9]$`; `time_zone` is a string of 1 to 64 characters that matches `^[A-Za-z][A-Za-z0-9_+-]*(/[A-Za-z0-9_+-]+)*$` (the area part is optional and the first segment may hold digits, so `UTC` and `EST5EDT` pass; the location CHECK in `docs/modules/settings/data.md` keeps its own stricter pattern with a required area); `additionalProperties` is false.
- A schema cannot compare two fields or load a zone. A new optional hook `Parameter.Check` of the Settings catalog does both (see `docs/modules/settings/README.md` → Catalog entries of other modules). The hook for this key refuses `start` equal to `end`, a zone that `time.LoadLocation` does not load, and the zone `Local` (BR50). It answers the same 422 as the schema (`value`).
- The first value is the object above. `enabled` is false, so the sync changes nothing for a running deployment (BR54). The other fields only give the form a starting point. The first value is fixed text, so its zone is `Asia/Jakarta`, the default of `BUSINESS_TIME_ZONE`. A deployment in another zone sets its own zone on the page before it turns `enabled` on.
- Scope: global only. A version at another level is refused like the push keys (AC87).
- No table and no migration. The value lives in `settings_values` like the other keys.

## Environment (infrastructure, BR42)

| Variable | Rule |
|---|---|
| `VAPID_PUBLIC_KEY`, `VAPID_PRIVATE_KEY` | base64url P-256 key pair. Both set or both empty. A bad pair stops `config.Load` |
| `VAPID_SUBJECT` | `mailto:` or `https:` contact URI (RFC 8292 §2.1). Required when the keys are set |

All three empty means push is off (AC47). `config.Load` adds them to `apps/api/internal/platform/config/config.go`; `.env.example` lists them without values (S04).

## Lifecycle

- A writer inserts rows with `read_at` null.
- The mark read sets `read_at` once.
- Nothing deletes a row. An account delete removes its rows by the cascade (D11).
