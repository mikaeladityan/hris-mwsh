# Notification (bell)

Status: implemented
Owner modules: backend `apps/api/internal/modules/me/` (read and mark read) and `apps/api/internal/platform/notify/` (write helper); contract `packages/contract/openapi/paths/me.yaml`; frontend `apps/web/src/features/me/notification/`
Base path: `/api/app/me/notifications`

Web Push (implemented, Full tier, plan [2026-12-22-web-push](../../plans/2026-12-22-web-push.md)): subscription routes under `/api/app/me/push`, table `push_subscriptions`, two River jobs, parameters in the Settings catalog (owner module `notification`), `platform/push` (sender), and a service worker `apps/web/public/sw.js`.

Design: [UI](ui.md), [API](api.md), [data](data.md), [flow](flow.md).

Quiet hours for Web Push (implemented, Standard tier, plan [2026-12-24-notification-quiet-hours](../../plans/2026-12-24-notification-quiet-hours.md)): rules, examples, and the design delta are in [`quiet-hours.md`](quiet-hours.md). It builds on Clarifications Q3, which kept quiet hours out of the Web Push job.

## Purpose

A module tells an account about an event that needs its attention. The account sees an unread count in a
topbar bell and opens the related page from the notification. The first writer is the Settings change
workflow (ADR 0036 §5).

## Problem and impact

- Problem: a toast lasts 4 seconds (`apps/web/src/components/providers/notification.tsx`). An event for an
  account that is not on the page is lost.
- Outcome: every signed-in account has a list of its own notifications and an unread count.
- Non-goals: email, WhatsApp or any other channel, delete, "mark all read", settings per account.
- Affected data: the `notifications` table.

### Web Push delta (discovery 2026-12-22)

Input: issue #10 (closed draft; `/tmp/web-push/input-issue-10.md`) and the business analysis of the deployment IT
team (`/tmp/web-push/input-analisis.md`). The analysis holds no Web Push requirement. It names an organization; that
name is deployment data and appears nowhere in these docs.

- Problem: the bell shows an event only while the account has HRIS open. An approver who is on another tab,
  or whose phone is locked, learns about a pending approval late. The in-app notification stays the record, but
  nothing reaches the person.
- Who has it: every account that must act on an event in time, first the approvers of a Settings change.
- Outcome: an account that turned push on for a device gets an operating-system notification on that device
  when a module writes a notification for it. A click opens the linked page.
- Success signal: after the push is on, a notification written for the account shows on the device within the
  retry window while the browser is closed (Chrome, Edge, Firefox) or while the installed web app is closed
  (iOS). A failed push never changes the notification row or the business status.
- Non-goals (this job): email, WhatsApp, SMS; MFA; the attendance evidence checksum and the file access audit
  (other PRD rows, named in issue #10); offline caching or an offline mode (the service worker only handles
  push); Declarative Web Push; a native app; delivery to an account without a subscription; delivery receipts or
  read tracking on the device; per-notification-type opt-out by the account (Settings sets the types).
- Affected modules and data: `notification` (writer helper `platform/notify`, routes under `me`), `settings` (new
  catalog parameters), `auth` (logout removes the device subscription), River worker (`cmd/worker`), contract
  `me.yaml`, web app (service worker, bell popover). New data: a push subscription table (design decides the shape).

### Weak points of the request

1. [Pasti] A push leaves the deployment: the text passes the browser vendor's push service. RFC 8291 encrypts the
   payload end to end, so the vendor reads only the ciphertext and the size. The text still appears on a locked
   screen. HR text (an approval of a salary change) needs a content decision (Q2).
2. [Pasti] The server calls a URL that the client supplies (the subscription endpoint). That is an SSRF path
   (BR37). A host allowlist breaks when a vendor adds a host. A public-address check at connect time does not.
3. [Pasti] A browser keeps its subscription after logout. The next person on a shared computer would receive the
   previous account's notifications. The logout flow must remove the subscription (Q5).
4. [Pasti] An act-as session must not register a subscription. The target account's notifications would go to the
   actor's device. The existing guard `forbid-act-as` already serves this case for mark read (AC45).
5. [Kemungkinan Besar] Quiet hours need a deployment time zone. The code uses a fixed WIB offset and Settings has
   no time zone parameter (`docs/modules/settings/README.md` → Codebase findings, Not found). Q3 asks whether quiet
   hours belong to this job.
6. [Pasti] iOS delivers Web Push only to a web app on the Home Screen, from iOS 16.4. A plain Safari tab cannot
   subscribe. A user on iPhone must install first, so the screen needs guidance, not only a button.
7. [Pasti] A change of the VAPID key invalidates every stored subscription: a subscription is bound to the
   application server key. Key rotation needs a re-subscribe path (BR42).
8. No cheaper path found for the outcome: polling the bell more often does not reach a closed browser.

## Codebase findings

- Exists: the in-app notification: table `notifications`, the writer `notify.Insert(ctx, db, accountIDs, title,
  message, link)`, routes under `me` (`apps/api/internal/platform/notify/notify.go:17`,
  `apps/api/internal/platform/db/queries.sql:70-75`, `docs/modules/notification/api.md`).
- Exists: one writer only. The Settings change workflow writes three notifications: change pending, change decided,
  step escalated (`apps/api/internal/modules/settings/catalog.go:20-70`). All use `type = GENERAL`; the enum
  `NotificationType` has only `GENERAL` (`apps/api/migrations/00001_hris_init.sql:14`).
- Exists: Settings catalog `platformsettings.Registry` with `AddParameter` (key, value type, JSON Schema, scope
  levels, `Sensitive`) and `AddTemplate`, and the in-process `Reader.Resolve` that returns a value and its version
  id (`apps/api/internal/platform/settings/catalog.go:73-90`, `reader.go:90`).
- Exists: River worker with `RegisterJobs` per module (`apps/api/cmd/worker/jobs.go:19-37`) and `InsertTx` rule
  (ADR 0034).
- Exists: the BFF holds the session; the browser never calls the API (ADR 0033). CSP: `default-src 'self'`,
  production `script-src 'self'` plus nonce (`apps/web/src/lib/csp.ts:16-33`). A same-origin service worker file is
  allowed (`worker-src` falls back to `script-src`, then `default-src`). **[Menebak]** until the design reads
  `csp.ts` in full.
- Exists: PWA manifest with `display: standalone` and 192/512 icons (`apps/web/public/manifest.json`), linked from
  `apps/web/src/app/__root.tsx:51`. It is the iOS install prerequisite.
- Exists: guard `forbid-act-as` for routes that change the account (`apps/api/internal/modules/me/routes.go:5-6`).
- Not found: a service worker, a VAPID key, any push library in `apps/api/go.mod`, a subscription table, an
  `apps/api/internal/modules/notification` folder, and an `apps/web/src/features/notification` folder. The code lives
  in `modules/me` and `apps/web/src/features/me/notification/`.
- Not found: a deployment time zone setting; a notification type per template.
- Development data: not read (worker rule: `psql` is not allowed). The holders of `settings:approve` are the
  current recipients (L552); the count matters only for rollout, not for a rule.
- Affected (L104): the only caller of `notify.Insert` outside tests is `modules/settings/service_change.go`. A change
  to the helper signature touches it and `notify_test.go`.
- Practice: Web Push is three standards. Push protocol (RFC 8030): TTL header, Urgency, Topic; a push service may
  answer 404 or 410 for an expired subscription. VAPID (RFC 8292): the signed JWT identifies the application server;
  the token `exp` is at most 24 hours; a push service may refuse with 403. Encryption (RFC 8291, aes128gcm): the push
  service cannot read the payload; one record per message. Sources: RFC 8030 <https://www.rfc-editor.org/info/rfc8030>;
  RFC 8292 <https://www.rfc-editor.org/rfc/rfc8292>; RFC 8291 <https://www.rfc-editor.org/rfc/rfc8291>. [Pasti]
  (TTL, Urgency, and the 404 or 410 detail come from the RFC titles and a vendor guide; the design confirms the exact
  status list in the RFC text.)
- Practice: remove a subscription at once on 410 (and treat 404 the same way); do not retry. Listen to
  `pushsubscriptionchange` to refresh a rotated endpoint. Some browsers fill `expirationTime`, some do not.
  Source: Pushpad, "Web push error 410" <https://pushpad.xyz/blog/web-push-error-410-the-push-subscription-has-expired-or-the-user-has-unsubscribed>;
  MDN `pushsubscriptionchange` <https://developer.mozilla.org/docs/Web/Events/pushsubscriptionchange>. [Kemungkinan Besar]
- Practice: ask permission only after a user gesture, never on page load; a blocked prompt cannot be asked again.
  Chrome needs `userVisibleOnly: true`: every push must show a notification. Source: web.dev, Permission UX
  <https://web.dev/articles/push-notifications-permissions-ux>; web.dev, Subscribe a user
  <https://web.dev/push-notifications-subscribing-a-user/>. [Pasti]
- Practice: on iOS and iPadOS (16.4 and later) the web app must be on the Home Screen; the permission request must
  answer a direct tap; Safari revokes permission when a push does not show a notification at once (no silent push).
  Source: WebKit, "Web Push for Web Apps on iOS and iPadOS" <https://webkit.org/blog/13878/web-push-for-web-apps-on-ios-and-ipados/>;
  Apple, "Sending web push notifications in web apps and browsers"
  <https://developer.apple.com/documentation/usernotifications/sending-web-push-notifications-in-web-apps-and-browsers>. [Pasti]
  The claim "iOS 26 opens every Home Screen site as a web app" has no primary source: not used. [Menebak]
- Practice: a service worker must be same-origin and its scope is limited by its path; a service worker that trusts
  message data can become an XSS sink. Source: Chromium, Service Worker Security FAQ
  <https://chromium.org/Home/chromium-security/security-faq/service-worker-security-faq>. [Kemungkinan Besar]
- Practice (SSRF): the server must not fetch a client-supplied URL without a check of scheme and address. Source:
  OWASP SSRF Prevention Cheat Sheet <https://cheatsheetseries.owasp.org/cheatsheets/Server_Side_Request_Forgery_Prevention_Cheat_Sheet.html>. [Kemungkinan Besar] (not fetched in this session)
- Recommendation: Full tier (see Tier). Send from a River job enqueued with `InsertTx` in the writer's transaction.
  Read every business value through the Settings reader. Keep VAPID keys, the subject contact, and delivery tuning
  limits that protect the system in the process environment or in code, like the other infrastructure values.

### Tier

Proposed: **Full**. Fast triggers hit (AGENTS.md → Fast path): goose migration (subscription table); contract change
and new endpoints (`me.yaml`); new River job; auth-adjacent change (logout, act-as guard); cross-module behavior
(`me`, `settings`, `auth`, `platform/notify`, worker). Standard allows one track and one module; this job has a
contract track, a backend track, and a frontend track (service worker, bell popover).

## Actors and permissions

| Actor | Can | Permission key | Scope (S05) | Status |
|---|---|---|---|---|
| A module (writer) | Write one notification for each recipient account | none: the module decides the recipients | the transaction of the module change | implemented |
| Any signed-in account | Read and mark read its own notifications | none (self-service, S01 exception) | own rows | implemented |
| Any signed-in account (not act-as) | Turn Web Push on and off for the browser it uses; the push goes to that device | none (self-service, S01 exception) | own subscriptions (BR36, BR45) | implemented |
| Settings maker and checker | Change which types push, the push content mode, and the push TTL | `settings:manage`, `settings:approve` (existing) | global scope only (BR35) | implemented |
| Worker (system) | Send the push after the writer commits; delete a dead subscription | none: no request, no actor | all subscriptions of the recipients | implemented |

## Scope

In scope: the notification store, the write helper, the bell with an unread count, mark read on click.

Out of scope: mark all read, delete, settings per account, email or other channels. The bell stays polling-only;
Web Push (delta below) adds a device notification, not a live bell.

## Business rules

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| BR31 | A writer gives one unread notification to each distinct recipient account. It writes in the transaction of the caller, so a rollback removes the notification. | ADR 0036 §5 | `platform/notify` | implemented |
| BR32 | Every read and the mark read use only the rows of the token account. | S05, S09 | `me` service | implemented |
| BR33 | Web Push is a supplement. The in-app notification row exists whatever the push does. A missing, slow, or failed push never changes the row, the result of the writer, or a business status. | Issue #10 business rules; Q1 | `platform/notify`, worker | implemented |
| BR34 | When a writer adds a notification of a type that pushes, the push work is created in the writer's transaction (`InsertTx`) and runs after the commit in the worker. A rollback removes the row and the push work. | ADR 0034; BR31 | `platform/notify`, worker | implemented |
| BR35 | Settings holds the push values, global scope only: the list of notification types that push (default `GENERAL`; an empty list turns push off), the content mode `generic` or `full` (default `generic`), and the TTL in seconds. The job reads them through the Settings reader when it runs. | Issue #10 (no hardcode); Q1, Q2; A1, A9 | `settings` catalog, worker | implemented |
| BR36 | An account registers a push subscription for the browser it uses, only after a tap on the enable control (the browser permission prompt needs a user gesture). The route is self-service and uses only the token account. An act-as session cannot register. | web.dev Permission UX; WebKit; S01, S05; AC45 pattern; Q4 | `me` route, web | implemented |
| BR37 | A subscription endpoint must be an `https` URL of at most 2,048 characters. The server checks the address at connect time, refuses a non-public address, and follows no redirect. The key fields must be present and well formed. | OWASP SSRF cheat sheet; RFC 8291 | `me` service, push sender | implemented |
| BR38 | One endpoint has one owner. A registration of an endpoint that another account owns moves it to the caller. A repeat by the same account changes nothing but the keys. | Q5 | `me` service | implemented |
| BR39 | One account holds at most 3 subscriptions. A 4th new endpoint is refused. | A2 | `me` service | implemented |
| BR40 | Logout removes the push subscription of that browser for that account on the server, and the browser drops its subscription. A failure of this step never blocks the logout. A deleted account loses its subscriptions by the cascade. | Q5; D11 | `auth` logout flow, web | implemented |
| BR41 | The worker handles the push service answer in one way each: 201 done; 404 or 410 delete the subscription and do not retry; 429, 5xx, and network errors retry with a back-off until the TTL ends and honor `Retry-After`; any other 4xx does not retry, keeps the row, and logs an error without the endpoint. | RFC 8030; Pushpad 410 guide | worker | implemented |
| BR42 | The VAPID key pair and the contact subject come from the process environment. Without them push is off: no job is created, and the app hides the enable control. A subscription stores the public key that made it. A job skips and deletes a subscription made with another key. | RFC 8292; Settings non-goal (infrastructure values stay in the environment) | `platform/config`, worker | implemented |
| BR43 | Every push shows a visible notification (no silent push). In mode `generic` the text is a fixed title and no message. In mode `full` the text is the `title` and `message` of the row. The payload carries the in-app `link`. | WebKit; web.dev; Q2 | worker, service worker | implemented |
| BR44 | A click on a push notification opens the in-app path of `link` and focuses an open window when one exists. A link that is not a path under the app origin opens the home page. | Chromium SW security FAQ | service worker | implemented |
| BR45 | An account turns push off for a browser: the server deletes the own subscription of that endpoint, and the browser drops it. Another account's endpoint answers 404. | S05, S09 | `me` service, web | implemented |
| BR46 | The enable control shows only when the browser supports Push. On iOS outside the Home Screen it shows the install guidance. When the permission is denied it shows how to allow it again. | WebKit; web.dev Permission UX; Q4 | web | implemented |
| BR47 | The service worker handles `push`, `notificationclick`, and `pushsubscriptionchange` only. It has no `fetch` handler, uses no cache, and calls no API. | Chromium SW security FAQ; ADR 0033 | web | implemented |
| BR48 | Register, turn off, and the logout removal write one activity row each, with no endpoint or key in the text. No route and no log line returns an endpoint or a key. Send results are not activity rows. | S02; OWASP Logging | `me` service, worker | implemented |

## Acceptance criteria

| ID | Rule | Given / when / then | Screen | Covered by |
|---|---|---|---|---|
| AC37 | BR31 | Given a writer passes two equal account ids, when it commits, then that account has one new unread notification. | - | `platform/notify` test |
| AC38 | BR32 | Given an unread notification with an in-app link, when the account clicks it, then it is marked read and the app opens the link. | Bell popover | UI test |
| AC39 | BR32 | Given notifications of two accounts, when one account lists them, then it sees only its own rows, newest first. | Bell popover | route test |
| AC45 | BR32 | Given an act-as session, when it clicks a notification, then the app sends no mark read and the target's unread count does not change. | Bell popover | route test, UI test |
| AC46 | BR33 | Given an account with a subscription whose push service answers 500 until the TTL ends, when a Settings change writes a notification for it, then the Settings change is committed, the row exists, and the unread count is 1. | - | worker test with a fake push service |
| AC47 | BR33, BR42 | Given the VAPID keys are not set, when a writer adds a notification, then the row exists and no push work exists. | - | service test |
| AC48 | BR34 | Given a writer adds a notification and its transaction rolls back, then no row and no push work exist. | - | service test |
| AC49 | BR34 | Given an account with two subscriptions and a writer that passes its id twice, when the transaction commits and the worker runs, then each subscription gets one push. | - | worker test |
| AC50 | BR35 | Given the list of types that push is empty, when a `GENERAL` notification is written, then the row exists and no push work exists. | - | service test |
| AC51 | BR35, BR43 | Given mode `generic`, when a push is sent, then the payload has the fixed title and no message. Given mode `full`, the payload has the `title` and `message` of the row. | - | worker test |
| AC52 | BR35 | Given a maker proposes a value of a push parameter for the scope of one company, then Settings refuses it. | Settings | route test |
| AC53 | BR36 | Given a signed-in account with the permission granted, when it taps "Aktifkan Notifikasi Perangkat", then the server stores one subscription for the token account and writes one activity row. | Bell popover | route test, UI test |
| AC54 | BR36 | Given an act-as session, when it registers a subscription, then the answer is 403 `ACT_AS_BLOCKED` and no row exists. | - | route test |
| AC55 | BR36 | Given no token, when a request registers or removes a subscription, then the answer is 401. | - | route test |
| AC56 | BR37 | Given an endpoint `http://x.example/p`, or an `https` endpoint of a loopback or private IP literal, when it is registered, then the answer is 422 and no row exists. | - | route test |
| AC57 | BR37 | Given a stored endpoint whose host resolves to a private address, when the worker sends, then no request leaves the server, the row is deleted, and the notification row stays. | - | worker test |
| AC58 | BR38 | Given account P1 owns endpoint E, when account P2 registers E, then E belongs to P2 only and P1's later notifications send no push to E. | - | route test, worker test |
| AC59 | BR39 | Given an account with 3 subscriptions, when it registers a 4th new endpoint, then the answer is 422 and the count stays 3. A repeat of an own endpoint still succeeds. | - | route test |
| AC60 | BR40 | Given P with a subscription on a browser, when P logs out there, then the row is deleted, the browser drops its subscription, and a later notification for P sends no push to that browser. | Logout | route test, QA black box |
| AC61 | BR40 | Given the removal call fails, when P logs out, then the logout still ends the session. | Logout | service test |
| AC62 | BR41 | Given the push service answers 410, then the worker deletes the subscription and does not retry. 404 behaves the same. | - | worker test |
| AC63 | BR41 | Given the push service answers 429 with `Retry-After: 60`, then the worker retries not earlier than 60 seconds, keeps the row, and stops when the TTL ends. | - | worker test |
| AC64 | BR41 | Given the push service answers 400 or 403, then the worker does not retry, keeps the row, and logs an error without the endpoint. | - | worker test |
| AC65 | BR42 | Given the VAPID public key changed after a registration, when the worker runs for that subscription, then it sends nothing and deletes the row. | - | worker test |
| AC66 | BR43 | Given a `push` event with an empty or malformed payload, then the service worker still shows one notification with the generic title. | - | service worker test |
| AC67 | BR44 | Given a push with link `https://other.example/a` or `//other.example/a`, when the user clicks it, then the app opens the home page. Given link `/settings/changes`, the app opens that path and focuses an open window. | - | service worker test |
| AC68 | BR45 | Given a subscribed browser, when the account taps "Matikan Notifikasi Perangkat", then the server deletes the row and the browser drops it. Given another account's endpoint, then the answer is 404 and that row stays. | Bell popover | route test, UI test |
| AC69 | BR46 | Given iOS Safari outside the Home Screen, then the panel shows the install guidance and no enable button. Given permission denied, then it shows the guidance to allow it. Given no Push support, then the control is hidden. | Bell popover | UI test, QA black box |
| AC70 | BR47 | Given the service worker source, then it has no `fetch` listener, no cache call, and no network call to the API. | - | arch or UI test |
| AC71 | BR48 | Given any register, turn off, or logout removal, then one activity row exists with no endpoint or key text, and no response body or log line holds an endpoint or a key. | - | route test |
| AC72 | BR40 | Given an account with subscriptions, when the account is deleted, then its subscriptions are gone. | - | service test |
| AC73 | BR40 | Given a browser subscription made for P1 (marker names P1) and P1's session expired without logout, when P2 signs in on that browser and the app loads, then the browser drops its subscription and clears the marker. | Shell load | UI test, QA black box |
| AC74 | BR38 | Given a send job for a notification of P1 is queued for endpoint E, when P2 registers E before the job runs, then the job finds that the row no longer belongs to the recipient of the notification, sends no request, and P2's device shows nothing of P1's notification. | - | worker test |
| AC75 | BR42 | Given the VAPID key pair was replaced and the marker of this browser names the signed-in account, when the app loads, then the browser unsubscribes, subscribes with the new public key, and registers the new subscription. When the browser refuses a subscribe without a tap, the control shows the state `off`. | Shell load | UI test, QA black box |
| AC76 | BR40 | Given the push removal call fails, times out after 2 seconds, or the browser sends no `push_endpoint_hash`, when the account logs out, then the BFF aborts the push call at 2 seconds and still revokes the session, deletes the Redis session, and clears the session cookie. | Logout | BFF logic test (fake API that never answers) |
| AC77 | BR43 | Given `notification.push_content_mode` has no version, when a push is sent, then the payload uses the generic title and no message. Given an approved version `full`, then it uses the title and message of the row. | - | worker test |

## Abuse cases

| ID | Case | Attack | Expected result | Rule | Test | Status |
|---|---|---|---|---|---|---|
| AB4 | Unknown slug | An account marks read a slug that does not exist | 404 | S09, BR32 | route test | implemented |
| AB6 | Notification of another account | P2 marks P3's notification read by its slug | 404; P3's `read_at` stays null | S09, BR32 | route test | implemented |
| AB7 | SSRF through the endpoint | An account registers an endpoint that points to an internal host or a host that resolves to a private address | 422 at registration for a literal; at send time no request leaves and the row is deleted | BR37 | AC56, AC57 | implemented |
| AB8 | Device of the target in act-as | An actor in act-as registers its device for the target account | 403 `ACT_AS_BLOCKED`; no row | BR36 | AC54 | implemented |
| AB9 | Shared computer | P1 logs out; P2 logs in on the same browser | P2 gets no push of P1 after P1's logout | BR40 | AC60 | implemented |
| AB10 | Endpoint takeover | An account registers an endpoint it learned from another account | The endpoint moves. The server cannot prove who made the subscription. An endpoint is an unguessable secret, so the risk is accepted | BR38 | AC58 | implemented |
| AB11 | Link in the payload | A writer or a bug puts an external URL in `link` | The service worker opens the home page | BR44 | AC67 | implemented |
| AB12 | Leak of an endpoint or a key | A response, a log line, or an activity row shows an endpoint or a key | None does | BR48 | AC71 | implemented |

## SOP decisions

| Rule | Decision | Reason |
|---|---|---|
| S01 | Self-service routes under `me/` without `RequirePerm` | Each account reads only its own rows; no key gates an inbox |
| S05, S09 | Every read and the mark read filter by `account_id` = token account | BR32 |
| S11 | No idempotency key on mark read | Mark read is idempotent: a repeat keeps the first `read_at` |
| D11 | Never deleted; an account delete cascades | An inbox has no meaning without its account |
| A08 | The write helper lives in `platform/notify` and takes the recipient ids from the caller | `platform/` never imports `modules/` |
| S01 | Register and remove a subscription are `me` self-service routes without `RequirePerm`; both refuse act-as | Each account manages only its own devices (BR36, BR45) |
| S02 | Register, turn off, and the logout removal write an activity row; the send does not | A send per notification and device would flood the log (BR48) |
| S11 | Register is an upsert by endpoint, so a repeat is safe without an idempotency key | The endpoint is the natural key (BR38) |
| D11 | A subscription row is hard-deleted on turn off, logout, 404 or 410, a key change, the send-time SSRF check (BR37, AC57), and an account delete | A subscription is device state with no history value (BR40, BR41, BR42) |
| D13, D14 | Unique `endpoint_hash` and CHECKs back the endpoint rules. The cap of 3 is a count under `pg_advisory_xact_lock` and has no constraint | A row constraint cannot count rows (`data.md`) |
| J02, J03, J04, J05, J07 | Fan-out job in the writer's transaction (`InsertTx`); send job unique by args; ids only in args; River owns retry, the worker cancels at the deadline; kinds in `platform/jobs/jobs.go` | BR34, BR41 (`flow.md`) |
| A06, A07, A08 | The `http.Client` and the sender are built in `cmd/worker` and `platform/push`; `push.Sender` is an interface because it wraps external IO | `platform/` imports no module |
| S03, S04 | VAPID keys come from `config.Load()`; no log line holds an endpoint, key, or payload | BR42, BR48 |
| S06, S15 | Register has a body limit and a per-account rate limit | Abuse: a loop of registrations (`api.md`) |
| S08 | A new Go dependency: `go.sum` committed, `govulncheck` run | Library decision (user, 2026-12-22) |

## Coverage

| # | Category | Status | Source |
|---|---|---|---|
| C1 | Problem and outcome | Clear | `## Problem and impact` → Web Push delta |
| C2 | Actors, permissions, scope | Clear | Actors table; BR35, BR36, BR45; `forbid-act-as` (`me/routes.go:5-6`); no organization boundary assumed |
| C3 | Scope and non-goals | Clear | Problem and impact; Q3 (quiet hours become a PRD row) |
| C4 | Rules and examples | Clear | BR33–BR48, AC46–AC72 |
| C5 | Data, lifecycle, delete strategy | Clear | BR38–BR40, BR42; D11 row; table shape is a design item |
| C6 | States and transitions | Clear | A subscription has no status: it exists or not (BR41, BR42) |
| C7 | UX flow and list mode | Clear | Q4: control in the bell popover; BR46; no list screen, so no list mode |
| C8 | Edge, failure, and abuse cases | Clear | BR41, AC62–AC64, AB7–AB12 |
| C9 | Integrations and background work | Clear | RFC 8030, 8291, 8292; River job after commit (BR34); retry rule BR41 |
| C10 | Non-functional, privacy, compliance | Clear | Q2 content mode; BR37, BR48; volume is bounded by writers (A5) |
| C11 | Impact on modules and the contract | Clear | Codebase findings → Affected; contract in `me.yaml`, parameters in the Settings catalog |
| C12 | Terminology | Clear | "Subscription" and "Web Push" are new terms. They are added to `docs/product-context.md` in design (ASSUMPTION A9) |
| C13 | Completion signal | Clear | Every AC row names its test kind |

## Clarifications

### Session 2026-12-22

Source of every answer: orchestrator on user delegation, 2026-12-22 (the user said "ikuti dokumen dan discovery dan standard best practice").

- Q1 Which events push, and at which granularity? → A: Settings holds the list of notification types that push; the default list is `GENERAL`, so the three Settings events push now. A module that needs its own type adds it later. (BR35)
- Q2 What does the push show on a locked screen? → A: A Settings parameter, mode `generic` or `full`, default `generic`. (BR35, BR43)
- Q3 Do quiet hours belong to this job? → A: No. The row "Quiet hours for Web Push" is added to the PRD as `idea`. Push is sent at any hour. (non-goal)
- Q4 Where and how does an account turn push on? → A: Per device, off by default. A button in the bell popover, install guidance on iOS Safari, no automatic prompt. (BR36, BR46)
- Q5 What happens to the subscription at logout? → A: Logout deletes it for that browser and account; the next login enables it again. An endpoint that another account uses moves to the new account. (BR38, BR40)
- ASSUMPTION A1: TTL default 86,400 s, Settings bounds 60 to 2,419,200 s [Menebak]. The design confirms the longest TTL that the push services accept. The retry window equals the TTL.
- DECISION A2 (user, 2026-12-22): the limit is 3 subscriptions per account. It stays a code constant and is not a Settings parameter. It protects the system and is not a business value.
- ASSUMPTION A3: the job and the notification row store no Settings version id. A notification is not a business record.
- ASSUMPTION A4: the back-off between retries uses the River retry policy; the design sets the attempts so that the last one falls inside the TTL.
- ASSUMPTION A5: no per-notification rate limit. Only server code writes a notification, and no user action creates one.
- ASSUMPTION A6: the send result is logged as a counter with `log/slog` and is not stored in a table.
- ASSUMPTION A7: no mute setting per account. An account turns off a device to stop push.
- ASSUMPTION A8: a click on the device notification does not mark the row read. The bell does that (AC38).
- ASSUMPTION A9: the content mode parameter is `Sensitive` (it needs an approval). The type list and the TTL are not. Closed: "Subscription (Web Push)" and "Web Push" are in the vocabulary of `docs/product-context.md`.
- ASSUMPTION A10: after the browser rotates an endpoint, the app registers the new endpoint at its next open, only when this account had push on for this browser. The design chooses the local marker `hris:push:account` (`ui.md` → Behavior at app start). The service worker calls no API (BR47).

### Session 2026-12-22 (design)

- Q Which Go library sends the push? → A: `github.com/SherClockHolmes/webpush-go` with our own `http.Client` and the anti-SSRF dialer (BR37). The plan records the pinned version, the licence check, and `govulncheck` as inputs (user, 2026-12-22).
- Design check: the RFC text confirms the TTL, Urgency, 404, 413, 429, aes128gcm, and VAPID facts. RFC 8030 §7.3 names 404 for an expired subscription, not 410. BR41 keeps both codes. No BR or AC changed. Details: `flow.md` → Verified protocol facts.
- Design check: the CSP gets an explicit `worker-src 'self'`. The nonce effect on `'self'` for a service worker has no text source; the plan adds a browser check.
- Wording: the button labels in AC53 and AC68 now use the title case of DS-W ("Aktifkan Notifikasi Perangkat", "Matikan Notifikasi Perangkat"). The rule and the result of both rows are unchanged.
- ASSUMPTION A11: `GET /me/push/config` answers `enabled: false` when the VAPID keys are missing or the Settings list of types is empty, so the control hides when push is off (consistent with BR35, BR42). The residual risk stays: after a session expiry without logout, a browser keeps its subscription until another account signs in there (shell load step 4) or the next send returns 404 or 410. The default content mode `generic` limits the exposure (AB9).
- Employee shell (source: user, 2026-12-22): HRIS keeps one web app (`apps/web`, one BFF) with two shells: the existing backoffice shell and a future mobile employee self-service shell with bottom navigation, built with the first module that needs employee screens (attendance). The push enable control and the install guidance also go into the employee shell when it exists. This job builds them only in the backoffice bell popover. This job does not design the employee shell; the `hr-core` branch writes its ADR.
- DECISION A12 (ARC, solo mode, 2026-12-22; closes review finding w4-F2): the two non-sensitive Settings parameters need a first value. Settings has no first-value field for a parameter; without a version the reader returns `ErrNoValue` (Settings BR7). Decided: a new optional field `FirstValue` in the parameter catalog entry. The catalog sync writes it once, as a global version that applies from the sync day, when the key has no version. It follows the pattern of `Process.FirstSteps` and `Template.FirstTitle`. The sync validates `FirstValue` against the `ValueSchema`. `FirstValue` is allowed only on a non-sensitive key (`notification.push_types`, `notification.push_ttl_seconds`); the sync refuses it on a sensitive key, so Settings BR14 (approval) stays unchanged and has no bypass (review finding r2-F2). The sensitive key `notification.push_content_mode` has no first value. While it has no version, the sender uses `generic`, the privacy-safe mode. This fallback is a security invariant in code, not a business value; an approved Settings version of `full` replaces it. A key with a version is never touched again. If a non-sensitive key has no version (for example a sync that failed), the enqueue step fails closed: push stays off (`flow.md`). Details and status: `docs/modules/settings/README.md` → Catalog entries of other modules.
- Key rotation (review finding w3-F1): old subscriptions stop at their next send and the server deletes them. The app registers a new subscription at its next open (AC75). Until a user opens the app, that device gets no push. A transition with two keys is not designed: it needs a second key pair in the environment and a per-row key choice, for a rare event. BR42 keeps its text.
- ASSUMPTION A13: the value `notification.push_types` is an object `{"types": [...]}` and not a bare array, so the generic Settings editor for type `object` can show it. `ARC` checks the editor in the plan.
- ASSUMPTION A14: a user whose 3 subscriptions are all dead cannot register a 4th until a send removes a dead one (404 or 410) or the user signs in on an old device. There is no device list screen. This follows BR39 and AC59; a prune job is not designed. The user accepted this lock-out risk on 2026-12-22, because the system is still in development.
- Implementation note (O7, 2026-12-22): the push device cap is 3 per account (user decision, see A2). It is a code constant.
- Follow-up (not built): the escalation and expiry notifications of the Settings jobs (`apps/api/internal/modules/settings/jobs.go`) write rows with `InsertNotificationBatch`, not through `platform/notify`. They stay in-app only and send no push.

## Ready

Ready: 2026-12-22, user (answer "ya" at the Ready stop, through the orchestrator) — the Definition of Ready holds (`feature-discovery` step 7). Tier: Full. Next: `SA` writes the `ui.md` requirements (the bell popover control, install guidance), then the SA hand-off to `ARC`.

Design self-check (solo mode, `feature-design` step 6, 2026-12-22): part A and part B pass. SA hand-off note, open items for `ARC` in the plan:
- The editor for `{"types": [...]}` (A13).
- The version, licence, and API options of `webpush-go`, and the migration number (parallel jobs).
- A browser check of the service worker registration under the production CSP.
- A Settings platform change: the optional `FirstValue` field of a catalog parameter, with its test (decided in A12).
- SA executor: claude:sonnet (this session).

## Open questions

- None open for the user. The ASSUMPTION rows above go to the start bundle.
