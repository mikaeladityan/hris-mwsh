# Announcement — API

After the contract lock, the source of truth is the OpenAPI path files `packages/contract/openapi/paths/announcement.yaml` (HR routes) and
`packages/contract/openapi/paths/me.yaml` (the three self-service routes, additive, H06 holds), and the route files
`apps/api/internal/modules/announcement/routes.go` and `apps/api/internal/modules/me/routes.go`. This file lists endpoints, permissions, and error
cases. It does not copy schema fields. Error envelope and codes: `apps/api/docs/ERROR_HANDLING.md`.
The browser never calls these endpoints. The web server calls them with the BFF credential (ADR 0033). Every item is `planned`.

Route chain (S01): `Authenticate` → `RequireActive` → `RequirePerm` → guards → `Validate`. The routes of the self-service group have no `RequirePerm`: they
are in `modules/me`, the only place S01 allows it. The three self-service routes call the package `platform/announcementread`; the `me` handler only
calls it (A02, A08; the pattern of `privacy-notice`, ADR 0038 on branch `feature/calendar-privacy`, design Q4). Every mutating route writes the activity log (S02, BR25).

Company scope (ADR 0035): an announcement whose audience has a company outside the access list of the actor answers 404, and a list leaves it out
(BR24). A company or an employee id in a body that is outside the list answers 404 `NOT_FOUND`, the same as an unknown id (BR27, AB8).

Act-as (design decision DD5, see Clarifications): the routes of `announcement:manage` and `announcement:publish` that change data carry the guard
`forbid-act-as`, as the Settings approval routes do (Settings BR37), so an act-as session never writes an announcement in the name of the target. The reads
follow the keys of the target. The acknowledge route has the same guard (BR17).

Empty values: an optional text or date field that HR clears is `null`; a missing key leaves it unchanged. `due_date` and `display_ends_at` clear with `null`.
The `body` of #2, #5, and the publish routes is Markdown text in the closed subset of BR28 (`data.md` → Text format). The server checks it at every draft save and again at the publish; a link that is not `https://`, a link over 2,048 characters, or an image answers 422 `VALIDATION_ERROR` on the field `body` [changed 2026-12-23]. The responses return the raw Markdown; the web app renders it. A request key that the validator does not know answers 422 (the validator rejects unknown keys); so a body with an employee id on the acknowledge route answers 422 (AC30).

## Endpoints (HR, base `/api/app/announcement`)

| # | Method | Path | Purpose (consumer) | Permission | Success | Errors |
|---|---|---|---|---|---|---|
| 1 | GET | `/announcements` | List, `status`, `company_id`, `page`, `take`, `sortBy`, `sortOrder` (HR list) | `announcement:read` | 200 | 401, 403, 422 |
| 2 | POST | `/announcements` | Create an announcement with its audience and its first version as a DRAFT (create form) | `announcement:manage`; `forbid-act-as` | 201 | 401, 403, 404, 422 |
| 3 | GET | `/announcements/{id}` | Detail: the announcement, its audience, the current version (the latest PUBLISHED one, or the first version while it is a DRAFT or SCHEDULED), an open DRAFT or SCHEDULED correction, and the version history (detail page) | `announcement:read` | 200 | 401, 403, 404 |
| 4 | GET | `/announcements/{id}/versions/{number}` | One version with its counts (`recipient_count`, `ack_count`, `pending_count`) (detail page, version select) | `announcement:read` | 200 | 401, 403, 404 |
| 5 | PATCH | `/announcements/{id}/versions/{number}` | Edit a DRAFT version; the audience changes only before the first publish (edit form) | `announcement:manage`; `forbid-act-as` | 200 | 401, 403, 404, 409 `NOT_DRAFT`, 409 `AUDIENCE_LOCKED`, 422 |
| 6 | DELETE | `/announcements/{id}/versions/{number}` | Delete a DRAFT version; the first version removes the announcement too (detail action) | `announcement:manage`; `forbid-act-as` | 204 | 401, 403, 404, 409 `NOT_DRAFT` |
| 7 | POST | `/announcements/{id}/versions` | Create a correction as a new DRAFT of a published announcement (detail action Buat Koreksi) | `announcement:manage`; `forbid-act-as` | 201 | 401, 403, 404, 409 `NO_PUBLISHED_VERSION`, 409 `DRAFT_EXISTS` |
| 8 | POST | `/announcements/{id}/versions/{number}/publish` | Publish now; body `idempotency_key` (publish dialog) | `announcement:publish`; `forbid-act-as` | 200 | 401, 403, 404, 409 `INVALID_TRANSITION`, 409 `IDEMPOTENCY_CONFLICT`, 422 `NO_RECIPIENTS`, 422 `AUDIENCE_TOO_LARGE` |
| 9 | POST | `/announcements/{id}/versions/{number}/schedule` | Schedule the publish; body `idempotency_key`, `publish_at` (publish dialog) | `announcement:publish`; `forbid-act-as` | 200 | 401, 403, 404, 409 `INVALID_TRANSITION`, 409 `IDEMPOTENCY_CONFLICT`, 422 |
| 10 | POST | `/announcements/{id}/versions/{number}/cancel-schedule` | Move a SCHEDULED version back to DRAFT (detail action) | `announcement:publish`; `forbid-act-as` | 200 | 401, 403, 404, 409 `INVALID_TRANSITION` |
| 11 | POST | `/announcements/{id}/versions/{number}/expire` | End a PUBLISHED version now; body `idempotency_key` (expire dialog) | `announcement:publish`; `forbid-act-as` | 200 | 401, 403, 404, 409 `INVALID_TRANSITION`, 409 `IDEMPOTENCY_CONFLICT` |
| 12 | POST | `/announcements/{id}/versions/{number}/archive` | Archive an EXPIRED version; body `idempotency_key` (archive dialog) | `announcement:publish`; `forbid-act-as` | 200 | 401, 403, 404, 409 `INVALID_TRANSITION`, 409 `IDEMPOTENCY_CONFLICT` |
| 13 | GET | `/announcements/{id}/versions/{number}/recipients` | Recipients of the announcement with their status for this version: `status` (`pending`, `acknowledged`), `page`, `take` (recipient table) | `announcement:read` | 200 | 401, 403, 404, 422 |
| 14 | GET | `/audience-count` | Number of ACTIVE employees that match an audience today, or the recipient count of an announcement (create form, publish dialog) | `announcement:manage` | 200 | 401, 403, 404, 422 `AUDIENCE_TOO_LARGE` |
| 15 | GET | `/employee-lookup` | Search employees in the company scope for the picker: `search`, `take` (create form, mode "Karyawan tertentu") | `announcement:manage` | 200 | 401, 403, 422 |
| 16 | GET | `/form-config` | The Settings defaults for the form: `ack_required_default` and `default_display_days`; the form shows them, and the request sends explicit values (create form) | `announcement:manage` | 200 | 401, 403, 422 `SETTING_NOT_SET` [changed 2026-12-23: a key with no Settings version fails closed] |

Success codes: reads and transitions answer 200; create answers 201; a delete answers 204 (the handlers use `httpx.WriteSuccess`, H05). No endpoint answers 202: the
publish writes the recipients in its own transaction, and only the notification fan-out and the reminders run as jobs (flow.md). The spec operation of each route
names the same codes (L106).

A `number` that does not exist for the announcement answers 404. A transition that the state table does not allow answers 409 `INVALID_TRANSITION` and never changes
a row (BR2).

## Endpoints (self-service, base `/api/app/me/announcements`, module `me`)

| # | Method | Path | Purpose (consumer) | Permission | Success | Errors |
|---|---|---|---|---|---|---|
| 17 | GET | `/` | Own announcements: versions PUBLISHED or EXPIRED of the own recipient rows, pending acknowledgement first, then `published_at` descending, then id descending; `cursor`, `take`, and the optional `filter=pending` (own list, infinite scroll, and the landing-page card; see "Own list query") [changed 2026-12-23: filter added] | none: self-service (S01); own rows (BR20) | 200 | 401, 422 |
| 18 | GET | `/{id}` | One own announcement with its current version and the own acknowledgement (own page) | same | 200 | 401, 404 |
| 19 | POST | `/{id}/acknowledgements` | Acknowledge the exact version; body `version_id`, `content_hash` (button Saya Sudah Membaca) | same; `forbid-act-as`; `RateLimit` per account (S15) | 201 first, 200 repeat of the same recipient, version, and hash (also when a newer version exists) | 401, 403 `ACT_AS_BLOCKED`, 404, 409 `VERSION_NOT_CURRENT` (only when this recipient has no row for that version), 422 |

The account is the token account. In act-as the two GET routes return the rows of the target, as the other `me` reads do. The POST route is refused. No route
takes an employee id or an account id (BR17). An account without an employee, an employee who is not a recipient, a draft or archived announcement, and an unknown id
all answer 404 (AC32).

## List query (#1)

| Param | Values | Default |
|---|---|---|
| `status` | `DRAFT`, `SCHEDULED`, `PUBLISHED`, `EXPIRED`, `ARCHIVED` (status of the shown version; SUPERSEDED is never the shown one) | all |
| `company_id` | one company inside the scope | all |
| `page`, `take` | page ≥ 1; take 1–500 (ADR 0026), window `page × take` ≤ 10,000 (ADR 0013) | 1, 25 |
| `sortBy` | `updated_at`, `title`, `published_at` (D05) | `updated_at` |
| `sortOrder` | `asc`, `desc` | `desc` |

The tie-break is the announcement id. The response row holds the title, the shown version number and status, the audience summary, the counts, and the
publish time. `ack_count` is `null` for a version that does not require acknowledgement (A5).

## Own list query (#17)

| Param | Values | Default |
|---|---|---|
| `cursor` | An opaque string from the previous answer (`next_cursor`). It encodes the order key of the last row: the pending flag, `published_at`, and the id. A client never builds it. A missing value starts at the first row | none |
| `take` | 1–20 | 10 |
| `filter` | `pending` (optional, additive, H06): only versions that are PUBLISHED, require acknowledgement, and have no acknowledgement of the own recipient row; an unknown value answers 422 [changed 2026-12-23, BR29] | none |

The landing-page card of the employee shell calls this route with `filter=pending` and `take=5`, and shows "Lihat semua" always. It needs no new endpoint. With `filter=pending` every row has the pending flag, so the order is `published_at` descending, then id descending, and the same cursor shape applies.

The answer holds `items[]` and `next_cursor` (`null` at the end). The order key is `(pending DESC, published_at DESC, id DESC)`, and the next fetch is a keyset predicate on that key
inside the own recipient rows (S05). The route has no `page` and no window check: a keyset has no offset (design review a2-F1; this list is the one exception to the paged list shape of D10,
recorded in README → SOP decisions). A malformed or foreign cursor answers 422 `VALIDATION_ERROR`; a cursor of another account only changes the start position inside the token account's own rows and
reveals nothing. The cursor holds no personal data. Because an acknowledgement changes the `pending` part of a row, the client refetches from the first fetch after each acknowledgement and never reuses an
older cursor (`ui.md` → List loading mode; AC50).

## Recipient list query (#13)

| Param | Values | Default |
|---|---|---|
| `status` | `pending`, `acknowledged` | both |
| `page`, `take` | page ≥ 1; take 1–500, default 25 | 1, 25 |

Row: employee number, full name, employee state, `acknowledged_at` (`null` when pending), and `overdue` (the due date has passed and the row is pending). Sorted
by employee number (a stable tie-break). The route never returns the body of the announcement or a hash.

`take` up to 500 follows ADR 0026. The plan must run `EXPLAIN (ANALYZE, BUFFERS)` for this query and for the count query at `take = 500` on a version with the ceiling of `announcement.max_recipients` (20,000 rows) [changed 2026-12-23],
and attach the output, before the route is called done (data.md → Required plan checks). The indexes that serve it are named there.

## Error cases

| Status | `code` | When | Status |
|---|---|---|---|
| 401 | `UNAUTHORIZED` | no token (every route) | planned |
| 403 | `FORBIDDEN` | the key is missing (HR routes) | planned |
| 403 | `ACT_AS_BLOCKED` | an act-as session calls a guarded route (BR17, DD5) | planned |
| 404 | `NOT_FOUND` | unknown id, out-of-scope company or employee, own-row miss, a version number that does not exist (BR7, BR17, BR24, BR27) | planned |
| 409 | `NOT_DRAFT` | an edit or delete of a version that is not DRAFT (BR3) | planned |
| 409 | `AUDIENCE_LOCKED` | an audience change after the recipients are fixed (BR10) | planned |
| 409 | `DRAFT_EXISTS` | a correction while a DRAFT or SCHEDULED version exists (BR4) | planned |
| 409 | `NO_PUBLISHED_VERSION` | a correction for an announcement that has no published version | planned |
| 409 | `INVALID_TRANSITION` | a transition outside the table of BR2, or a lost race for the same transition (BR14) | planned |
| 409 | `IDEMPOTENCY_CONFLICT` | the same key with a different request body (S11, L393) | planned |
| 409 | `VERSION_NOT_CURRENT` | an acknowledgement of an old version, an expired version, or a wrong hash, when this recipient has no row for that exact version; the body names the current version (BR15). A recipient that already acknowledged that version gets 200 and the existing row (BR16) | planned |
| 422 | `VALIDATION_ERROR` | a limit of BR1 or BR26, a body that breaks the Markdown rules of BR28 (a link that is not `https://`, a link over 2,048 characters, an image; field `body`) [changed 2026-12-23], an unknown or mixed audience field (BR6), an unknown `filter` of #17, `publish_at` not in the future, an unknown key | planned |
| 422 | `NO_RECIPIENTS` | the audience matches no ACTIVE employee at the publish (BR8) | planned |
| 422 | `AUDIENCE_TOO_LARGE` | the audience matches more than `announcement.max_recipients`, or a list of employees is over `announcement.max_listed_employees` (BR8, BR27, S22; Settings values with a ceiling in the schema) [changed 2026-12-23] | planned |
| 429 | `RATE_LIMITED` | the acknowledge route passes the account limit (S15; a QA black box case, the middleware is off under `NODE_ENV=test`, L190) | planned |

The acknowledge route answers `VERSION_NOT_CURRENT` and not 404 for an old version of an announcement that the employee received, so the screen can show the stale notice (AC25).
A version of a company that the employee never received answers 404 (AC32).

## Handler notes for the service (from T12 and T13)

- The edit route (#5) tells "field not sent" from "field sent as null" for `due_date` and `display_ends_at`. The T17 handler decodes
  both fields into `NullableTime` (`Set` false = not sent; `Set` true with a nil `Value` = clear).
- A change of `audience.mode` replaces the whole audience. The service reads the new mode as a fresh audience: it keeps no list of the old mode.
- A publish, a schedule, and a repeat of one with the same `idempotency_key` return the same version. The key is compared in lower case.
- The list (#1) with a `company_id` outside the access list answers an empty page, not 404: the scope filter already drops every announcement that holds that company.
- `announcement:manage` depends on `announcement:read` in the catalog, so a real account holds both. `RequirePerm` reads the token keys as they are; a read route does not accept `announcement:manage` alone.
- A SCHEDULED version cannot be published by hand: #8 answers 409 `INVALID_TRANSITION`. Cancel the schedule first.

## Contract changes

| Date | Change | Breaking (H06) | Plan |
|---|---|---|---|
| 2026-12-23 (legacy review) | `GET /me/announcements` gains the optional query `filter` (`pending`); the body description names the Markdown subset and the 422 rule; two Settings parameters and one reminder hour (no contract field) | no | not yet written |
| 2026-12-23 | New path file `announcement.yaml`; three additive paths in `me.yaml`; new enums `AnnouncementVersionStatus`, `AnnouncementAudienceMode`; new permission keys `announcement:read`, `announcement:manage`, `announcement:publish` | no | not yet written |
