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

The in-app write runs in the writer's transaction and needs no job. Web Push adds two River jobs (below).

## Web Push flows

### Verified protocol facts (from the RFC text, 2026-12-22)

Discovery marked these as unverified. The text of each RFC confirms them.

| Fact | Source |
|---|---|
| The application server MUST send a `TTL` header (seconds, non-negative). A push service answers 400 when it is missing. | RFC 8030 §5.2 |
| `Urgency` is `very-low`, `low`, `normal`, or `high`; the default is `normal`. `Topic` is at most 32 characters and replaces a pending message with the same topic. | RFC 8030 §5.3, §5.4 |
| 201 means the push service accepted the message, not that the device got it. | RFC 8030 §5 |
| An expired subscription MUST give 404. RFC 8030 never gives 410 for it (410 is for receipts, §6). Real push services also answer 410, so the worker treats 404 and 410 alike. | RFC 8030 §7.3; Pushpad guide (vendor practice) |
| A push service MAY answer 413 for a body over 4,096 bytes and MUST NOT for 4,096 bytes or less. | RFC 8030 §7.2 |
| A push service MAY answer 429 and SHOULD add `Retry-After`. | RFC 8030 §8.4 |
| The body is one `aes128gcm` record. A push service must support at most 4,096 bytes, so the plaintext is at most 3,993 bytes. The push service cannot read the payload; it sees the endpoint, the timing, and the size. | RFC 8291 §1, §4, §7 |
| The header is `Authorization: vapid t=<JWT>, k=<public key>`. The JWT has `aud` (origin of the endpoint), `exp` (at most 24 hours ahead), and optional `sub` (`mailto:` or `https:`). An invalid token may give 403; a missing one 401. | RFC 8292 §2, §2.1, §3, §4.2 |
| A subscription made with an application server key accepts only a JWT signed by that key. A new key needs a new subscription. | RFC 8292 §4.1, §4.2 |
| A `worker-src` directive governs service worker scripts. Without it the browser falls back to `child-src`, `script-src`, then `default-src`. | MDN `worker-src` |

Not verified from a text: whether a nonce in `script-src` keeps `'self'` valid for a service worker URL. The design does not rely on it:
the CSP gets an explicit `worker-src 'self'` (`apps/web/src/lib/csp.ts`, with its test). The plan adds a browser check under the production CSP.
The RFC text does not name 410 for a dead subscription; BR41 keeps 404 and 410 together for that reason.

### Approach

Send from a River job that the writer inserts in its own transaction (BR34, J02). Use the library `github.com/SherClockHolmes/webpush-go`
(user decision, 2026-12-22) for the `aes128gcm` encryption and the VAPID JWT, with our own `http.Client` that blocks non-public addresses (BR37).
A hand-written cipher was the other option. The user chose the library; the plan records the version, the licence, and `govulncheck` (S08) as inputs.
The option names of the library (`HTTPClient`, `Subscriber`, `TTL`, `Urgency`, key fields) are from memory [Menebak]; the plan confirms them from the pinned version.

| Layer | Where | Why |
|---|---|---|
| Sender, address check, payload build | `apps/api/internal/platform/push/` (module-free, A08) | `platform/notify` and the `me` workers need it; no module knowledge |
| Interface `push.Sender` | same package | External IO: tests pass a fake (A07) |
| Job args, `Pusher` enqueue helper | `apps/api/internal/platform/notify/` | The writer lives there |
| Subscription routes, both workers | `apps/api/internal/modules/me/` | `me` owns the subscription table and the routes; `RegisterJobs` like the Settings module |
| Job kind constants | `apps/api/internal/platform/jobs/jobs.go` (J07) | Rule |

### Write and send

```mermaid
sequenceDiagram
  participant M as Writer (settings service)
  participant N as platform/notify
  participant DB as PostgreSQL
  participant F as Fan-out worker
  participant S as Send worker
  participant P as Push service
  M->>DB: begin transaction, write the change
  M->>N: InsertAndPush(tx, accountIDs, title, message, link)
  N->>DB: INSERT notifications RETURNING id
  N->>N: read notification.push_types; VAPID set?
  N->>DB: InsertTx fan-out job (notification ids)
  M->>DB: commit (rollback removes rows and job)
  F->>DB: one join: subscriptions of the recipients
  F->>DB: InsertMany send jobs (notification id, subscription id)
  S->>DB: read row and subscription
  S->>S: read content mode and TTL; check key id
  S->>P: POST endpoint (TTL, Urgency normal, VAPID, aes128gcm)
  P-->>S: 201 / 404 / 410 / 429 / 5xx
```

`InsertAndPush` is a new function next to `Insert`. `Insert` stays for the in-app write only. The Settings change workflow switches to `InsertAndPush`
(its only caller outside tests, `modules/settings/service_change.go`); `notify_test.go` keeps testing `Insert`. A writer without a River client inserts no job, as `insertEscalationJob` does.
No job is inserted when the list `notification.push_types` is empty or lacks the type, when the VAPID keys are missing, or when the read of `notification.push_types` returns `ErrNoValue` (fail closed: push stays off until a value exists). The send worker uses the same rule for `notification.push_ttl_seconds`: no value cancels the job. For `notification.push_content_mode` the worker uses `generic` while the key has no version: a security invariant in code (privacy-safe), not a business value, and no first value exists for this sensitive key (AC77). The read uses `Reader.Resolve` with the caller's transaction (BR35).

### Jobs

| Name | Job kind constant (`platform/jobs/jobs.go`) | Args (J04: ids only) | Trigger | Unique rule / idempotency | Retry | Status |
|---|---|---|---|---|---|---|
| Push fan-out | `notification_push_fanout` | `notification_ids` | `InsertAndPush`, same transaction | none needed: it only inserts send jobs, and the send jobs are unique | River default | implemented |
| Push send | `notification_push_send` | `notification_id`, `subscription_id` | the fan-out worker | River unique by args (J03): one push per notification and subscription | River default back-off, `MaxAttempts` set in the plan; the worker cancels at the deadline | implemented |

Deadline: `notification.created_at + notification.push_ttl_seconds`. A job that wakes after the deadline ends with `river.JobCancel` and one `slog` line (J05).
The `TTL` header is the seconds left to the deadline, at least 1. `Urgency` is `normal` (A5). No `Topic`: each notification shows on its own.

### Quiet hours decision (implemented, BR51 to BR56)

The send worker decides in `PushSendWorker.Work` (`apps/api/internal/modules/me/jobs.go`), after the owner check, the TTL check, and the VAPID key check, and before the content mode and the send. The fan-out and the enqueue step stay unchanged. The value is read with `Reader.Resolve` and the business date of `BUSINESS_TIME_ZONE`, like the TTL.

```mermaid
flowchart TD
  start["Job runs"] --> checks["Owner, TTL, VAPID key checks (BR55)"]
  checks --> read["Read notification.quiet_hours"]
  read -->|"no version, enabled false, or a bad shape (BR54)"| send["Send (BR41 table)"]
  read --> inside{"now inside the window? (BR50)"}
  inside -->|no| send
  inside -->|yes| end_["end = next window end after now"]
  end_ --> late{"end at or after the deadline? (BR52)"}
  late -->|yes| cancel["JobCancel, one log line, row stays"]
  late -->|no| snooze["JobSnooze(end - now)"]
```

- Window: local time of `time_zone`. `m` is the minute of the local day of `now`. When `start < end`: inside when `start <= m < end`; the end is today at `end`. When `start > end` (across midnight): inside when `m >= start` or `m < end`; the end is tomorrow at `end` when `m >= start`, otherwise today at `end`. The end follows BR59: it is the earliest instant `t` after `now` at which the local clock of the zone reads `end`. `time.Date` alone is not enough: its documentation does not guarantee the result when the local time is skipped or repeated. The function therefore checks the instants of the day (for each candidate, `t.In(zone)` must read `end`, and `t` must be after `now`). A skipped `end` gives the instant of the transition (the first instant whose local clock is after `end`). A repeated `end` gives the first occurrence after `now`. The result is always after `now`, so the snooze is positive. Examples with UTC wake times: AC97 (`America/New_York`, 2026-03-08 and 2026-11-01).
- Deadline: one absolute instant, `created_at + ttl`. The row query returns the age (whole microseconds) and the instant of that age (a timestamp), both on the clock of the database and both exact (no float epoch). The deadline is that instant plus `ttl - age`, which is `created_at + ttl`: absolute and fixed. "Now" for the window (`InWindow`, `WindowEnd`) is that instant plus the time that passed since the read, measured by the monotonic clock of the worker. The decision reads "now" after the settings read, so a window that starts during the read applies. The wait is cut again just before `JobSnooze`, so the job wakes at the window end. Just before the push service call the worker checks the deadline once more and cancels when it has passed (a snooze that resumed late, a slow read); the TTL header is the time that is left at that moment. This check uses the later of "now" on the timeline of the row and the wall clock of the worker, because `db_now` is the start of the transaction and can run behind real time. This is the one case that the tolerance below does not cover.

  Tolerance (user decision 2026-12-25): the decision at the window edge may be off by the job latency, which is seconds: the database round trip, a log write, the scheduler delay. This is an accepted low risk. The code adds no further clock correction for it. Examples: a row read that crosses the start of the window by a second or two, or a log write that delays the snooze by a second near the window end. The deadline itself stays exact, and no push leaves after it. The worker and the database clocks are assumed NTP-synced; a clock skew between them is out of scope, and the TTL header bounds the delivery. Later reads do not move it. Suppress when `end >= deadline`.
- Wake: a deferred job is `scheduled`, keeps its unique key (J03), and runs the whole `Work` again at the wake time, so every check repeats (BR55, AC83). A wake a few milliseconds early inside the window defers again by the short rest; this loop stops once `now >= end`.
- `river.JobSnooze` does not use up an attempt in River [Kemungkinan Besar]; the 429 path already relies on it. The plan has a task step that reads the River source to confirm it. If a snooze did use an attempt, `sendMaxAttempts` (25) still covers the longest window (24 h = at most one defer per wake).
- Read errors: a database error returns the error, and River retries with back-off up to its attempt limit (`sendMaxAttempts`, 25). Repeated read failures can use up the attempts before the deadline. This differs from `JobSnooze`, which does not use up an attempt (ledger T10). A late push is possible; an early push is not. A value that fails to parse counts as no quiet hours (BR54).
- Logging: one `slog` line per defer and per suppress, with the job id, the seconds to the end, and no endpoint (BR56, S03). No activity row (S02).
- Code place: the value type, its parser, its `Check`, and the pure functions `InWindow` and `WindowEnd` live in `apps/api/internal/platform/notify/quiethours.go` (`platform/` has no module import, A08). The catalog entry stays in `apps/api/internal/modules/me/catalog.go`, with the push keys. The worker in `modules/me` calls the pure functions. The key literal `notification.quiet_hours` lives with the other keys in `platform/notify/push.go` (the BR35 archtest needs each literal to reach a catalog `Parameter`).

### Send result table (BR41)

| Answer | Worker action |
|---|---|
| 201 | Done |
| 404 or 410 | Delete the subscription, cancel the job, no retry (AC62) |
| 429 | `river.JobSnooze` for `Retry-After` seconds (60 s when missing), until the deadline (AC63) |
| 5xx, network error, timeout | Return the error; River retries with back-off until the deadline |
| 413 | Cancel, keep the row, log an error. The payload builder keeps the plaintext under 3,993 bytes (see below), so 413 means a bug |
| 400, 401, 403, other 4xx | Cancel, keep the row, log an error with status and host, never the endpoint (AC64) |
| address blocked by the dialer | Cancel and delete the subscription: the host resolves to a non-public address (AC57) |
| `vapid_key_id` differs from the configured key | Send nothing, delete the subscription (AC65) |

No row of the result is stored (A6). The log carries counters: sent, deleted, retried, cancelled.

### Owner check at send time (BR38; review finding w1-F1)

An endpoint can move to another account (BR38) while a send job for the old owner waits in the queue. The send job therefore never trusts the subscription id of its args.
The query `GetPushSendRow` reads the notification and the subscription in one statement and joins them with `subscription.account_id = notification.account_id`.
No row means the subscription moved or was deleted: the worker cancels the job (`river.JobCancel`), sends no request, and logs one line (AC74).
The registration upsert and the send read need no shared lock. A send that already left the server before the move is not recalled, and RFC 8030 gives no recall for an accepted message. The check closes the window from the queue to the request. The remaining window is the span of one HTTP call.

### Payload

JSON, UTF-8: `{"v":1,"title":…,"body":…,"link":…}`. In mode `generic` the title is "Ada notifikasi baru di HRIS" and `body` is absent (AC51).
In mode `full` the title and body are `title` and `message` of the row; the builder cuts `message` at a rune boundary so the plaintext stays at most 3,000 bytes. `link` is the stored in-app path or absent.
The service worker treats a payload with another `v` as malformed (AC66).

### Address check (BR37)

`platform/push` builds one `http.Client` for the process (A06; created in `cmd/worker`). Its dialer runs a `net.Dialer.Control` function after name resolution and refuses
loopback, private (RFC 1918), link-local, unique-local, unspecified, multicast, and `100.64.0.0/10` addresses. This also stops DNS rebinding, because the check sees the address that the socket uses.
`CheckRedirect` refuses every redirect. The timeout is 10 seconds. The registration route refuses a literal non-public IP and any non-`https` URL (AC56). A test passes a plain `http.Client` to reach an `httptest` server on loopback; only the dialer test uses the real client.

### Turn on (BR36)

```mermaid
sequenceDiagram
  actor U as User
  participant B as Browser + sw.js
  participant W as BFF
  participant A as me routes
  U->>B: tap Aktifkan Notifikasi Perangkat
  B->>B: Notification.requestPermission() (inside the click)
  B->>B: register /sw.js, pushManager.subscribe(public_key)
  B->>W: server function: PUT subscription
  W->>A: PUT /me/push/subscriptions (effective token)
  A->>A: forbid-act-as, validate, InTx: lock, cap, upsert, activity row
  A-->>W: 200 endpoint_hash
  B->>B: store marker hris:push:account
```

`public_key` comes from `GET /me/push/config` (a 5-minute client cache at most). If the key rotated, the PUT answers 422 `PUSH_KEY_MISMATCH`: the app unsubscribes, reloads the config, and the user taps again.

### Logout (BR40)

```mermaid
sequenceDiagram
  participant B as Browser
  participant W as BFF logoutFn
  participant A as me routes
  B->>B: subscription.unsubscribe(); hash the endpoint; clear marker
  B->>W: logoutFn(push_endpoint_hash)
  W->>A: DELETE /me/push/subscriptions/{hash} (own token, best effort)
  W->>W: signOut: revoke family, delete Redis session, clear cookie
```

Logout always ends the session: the BFF revokes the refresh family, deletes the Redis session, and clears the cookie, also when the push `DELETE` fails, the API is not reachable, or the browser sends no hash. The push removal is best effort and runs first, before the session revoke. The BFF passes an `AbortSignal.timeout(2000)` to the call: after 2 seconds it aborts, the error is swallowed, and the revoke starts. The worst case adds 2 seconds to a logout. The aborted call may still reach the API; the browser already dropped its subscription, so the row dies at the next send (AC61, AC76).
The browser drops its subscription first, so a failure on the server leaves a row whose endpoint returns 404 or 410 at the next send, and the worker deletes it.
Session expiry without a logout leaves the row. Shell load step 4 removes the browser subscription when another account signs in on that browser. Until then the generic content mode keeps the lock screen free of HR text. This residual risk is accepted (A11).

### Refresh after the browser rotates an endpoint (A10)

The service worker posts `resync` on `pushsubscriptionchange`; the page runs the shell-load steps of `ui.md`. The worker calls no API (BR47).

### Rollback and key rotation

Rotation of the VAPID key: set the new pair, restart API and worker. The design supports one key pair at a time. A transition with two pairs is not designed (the cost is a second pair in the environment and a key choice per row, for a rare event).

| Moment | Result |
|---|---|
| After the restart, the next send for an old subscription | The key check fails. The worker sends nothing and deletes the row (AC65) |
| The user opens the app (marker names the account) | The shell load compares `subscription.options.applicationServerKey` with the `public_key` of the config. They differ, so the app unsubscribes, subscribes with the new key, and registers it (AC75). A browser that refuses a subscribe without a tap leaves the control in the state `off`; the user taps once |
| The user does not open the app | No push reaches that device until the user opens the app. This is the accepted cost of rotation |

An operator rotates the key outside working hours and tells the users to open the app. The old pair does not stay in use.
Turning push off in Settings (empty list) stops new jobs at once; jobs already queued still send until their deadline.

### Logging (S03, BR48)

The Go API has no request-body logger today (a search for `omitBody` in `apps/api/internal` finds none). The plan keeps it so, and the BFF logs no server function body.
The send worker logs the status, the host, and counters; never the endpoint, a key, or the payload.

### Cross-module calls

| Caller | Callee | Notes |
|---|---|---|
| `modules/settings` (change workflow) | `platform/notify.InsertAndPush` | Replaces `Insert`; the recipients stay the writer's choice (BR31) |
| `modules/me` workers | `platform/settings.Reader`, `platform/push.Sender` | Module → platform only (A02, A04) |
| web `logoutFn` | `DELETE /me/push/subscriptions/{hash}` | Best effort, own token |
