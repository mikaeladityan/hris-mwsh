# Announcement

Status: planned (docs/plans/2026-12-22-announcement.md; discovery Ready 2026-12-23; design APPROVED; plan approved 2026-12-23)
Owner modules: backend `apps/api/internal/modules/announcement/` (HR routes) and `apps/api/internal/platform/announcementread/` (employee side, called by `apps/api/internal/modules/me/`), contract `packages/contract/openapi/paths/announcement.yaml` and `paths/me.yaml`, form schemas `packages/shared/src/announcement/`, frontend `apps/web/src/features/announcement/`
Base path: `/api/app/announcement` (HR) and `/api/app/me/announcements` (employee)
Plans: none yet
Design: [UI](ui.md), [API](api.md), [data](data.md), [flow](flow.md). Settings delta: [`settings`](../settings/README.md) → Delta: announcement parameters and templates.
Design scope: `product` (`docs/prd/README.md` → Design session scope), one module.

## Purpose

HR publishes an announcement to a chosen audience of employees. An employee reads it in HRIS and, when the
announcement requires it, acknowledges the exact version. HR sees who has and who has not acknowledged.
A correction of a published announcement is a new version, never an edit.

## Problem and impact

- Problem: HR tells employees about a rule, a schedule change, or a policy by chat or by word of mouth.
  HRIS keeps no record of what text an employee was told, and no proof that the employee read it
  (issue #52; `/tmp/next/input-issue-52.md`, closed draft).
- Who has it: HR (publishes and follows up), employees (must read and acknowledge), and managers who
  need to know that their team knows.
- Outcome: a holder of the publish key writes an announcement, picks the audience, and publishes it. The server
  fixes the list of recipients at that moment. Each recipient gets a notification and reads the text on
  `/me/announcements`. When acknowledgement is required, the recipient acknowledges the exact version.
  A correction creates a new version that the same recipients acknowledge again.
- Success signal: a published version cannot be edited; an acknowledgement names the version and the content hash;
  HR cannot acknowledge for an employee; HR sees the recipients that have not acknowledged; an audience never
  reaches a company outside the access list of the publisher (issue #52 acceptance criteria; Q1–Q5).
- Non-goals (neighbors only):
  - A multi-step approval flow, maker–checker, and the Settings workflow (Q1: RBAC only).
  - Attachments, images, an HTML or visual rich-text editor, translation, comments, reactions, and polls. The text is limited Markdown (BR28) [changed 2026-12-23: was plain text]. HTML is never stored as markup or rendered.
  - Email, WhatsApp, SMS. Delivery is the in-app notification and Web Push of `notification`.
  - Escalation of an overdue acknowledgement to a manager, and any block of another feature (Q3).
  - Read tracking for an announcement that does not require acknowledgement (A5).
  - The privacy notice (PRD `privacy-notice`): a separate module with its own review chain and a compliance reader.
  - The employee shell itself (route group, layout, bottom navigation, landing rule, web app manifest): owned by the `schedule` pipeline (ADR 0039, `docs/architecture/0039-employee-shell-minimal.md` on `feature/schedule`; route group `(employee)`). This module only puts its two employee pages and one landing-page card in that shell.
  - A service worker and an offline cache: they come with attendance (#54). This module needs none.
  - Recipients that join after the publish (Q2), a change of audience in a new version (A3), and a recipient who is not an employee (A4).
- Affected modules and data: new module `announcement`; `notification` (writer `platform/notify`, link to the read page); `employee`
  and `organization` through `platform/placement` (read: state, company, location, division, position, employee type on a date);
  `settings` (catalog parameters of owner module `announcement`; data only); `rbac` (new permission keys); `activity-log` (new lines);
  River worker (scheduled publish, expiry, reminders, notification fan-out); `apps/web` (HR screens, the employee page, sidebar entry).

### Weak points of the request

1. [Pasti] Issue #52 lists the states draft → review → approved → scheduled → published → expired → archived. The user decided
   that no approval step exists (Q1). So `review` and `approved` are gone, and one person can draft and publish. The risk is a wrong or
   malicious publish to all employees with no second pair of eyes. The mitigation is the activity log, the immutable version, and
   the publish key held by few accounts. NIST AC-5 (separation of duties) is not applied by user decision.
2. [Pasti] A snapshot of the recipients (Q2) means an employee who joins after the publish never sees the announcement. HR must publish a new
   announcement for a new hire. The rule is explicit (BR9), not hidden.
3. [Pasti] A correction needs a new acknowledgement (Q4). A typo fix also asks 300 people again. The user chose this; the
   author can avoid it by checking the text before the publish. A "minor" flag was offered and not chosen.
4. [Pasti] An audience of "everyone" or of several companies crosses the company boundary. ADR 0035 allows a company
   scope per account, so a publish to a company outside the list must answer 404 (BR6, BR7).
5. [Pasti] The employee shell does not exist on staging yet (ADR 0037). The user decided on 2026-12-23 that every employee page lives in that shell, mobile-only, and that the `schedule` pipeline builds it. The frontend part B of this module depends on ADR 0039 and the shell being on staging (`ui.md` → Dependency).
6. [Pasti] The acknowledgement is proof of "who saw which text", not a legal consent. The module does not claim a legal basis (see the privacy-notice finding).
7. [Pasti] The self-service routes need no `RequirePerm`. S01 allows this only in `apps/api/internal/modules/me/`. The routes live there (design DD1), with their logic in `platform/announcementread`.
8. No cheaper path found: a chat broadcast leaves no record of the version and no acknowledgement.

## Codebase findings

Exists:
- In-app notification and Web Push writer `notify.Insert` / `Pusher.InsertAndPush` with chunked fan-out and the `InsertTx` rule
  (`apps/api/internal/platform/notify/notify.go:17`, `push.go:99`). Type enum has `GENERAL` only (`docs/modules/notification/README.md` BR31–BR35).
  Title is at most 200 characters and link at most 500 (`docs/modules/notification/data.md`).
- Company scope helper `rbac.CompanyScope` returns "all" or a list read from Postgres on each call; `company:access:all` gives all
  (`apps/api/internal/platform/rbac/companyscope.go:30`; ADR 0035 decisions 3–5).
- Effective placement of an employee on a business date: company, location, division, position, employee type
  (`apps/api/internal/platform/placement/effective.go:25`; `docs/modules/organization/README.md`).
- Employee has one account and states DRAFT, PRE_ONBOARDING, ACTIVE, SUSPENDED, OFFBOARDING, INACTIVE, CANCELLED (`docs/modules/employee/README.md` BR1, BR5).
  An account without an employee (a system administrator) exists (BR1 non-goals).
- Settings catalog and reader: a module registers parameters, and `Reader.Resolve` returns the value and its version id on a business date
  (`apps/api/internal/platform/settings/catalog.go:148`, `reader.go`; `docs/modules/settings/README.md` BR1, BR5, BR7). Catalog keys that a module reads must exist in the seed (BR35).
- River with per-module job registration (`apps/api/cmd/worker/jobs.go`; ADR 0034). Business time zone `BUSINESS_TIME_ZONE` (`apps/api/internal/platform/config/config.go:39`).
- Permission levels in `packages/contract/permissions.yaml` (`view`, `manage`, `full`); `docs/modules/rbac/README.md` BR1.
- Self-service routes without `RequirePerm` exist only in `apps/api/internal/modules/me/` (`AGENTS.md` → Backend rules S01; `docs/modules/rbac/README.md`).
- Act-as sessions are refused for writes that act as a person (notification AC45, Settings BR37).
- Same pattern as `privacy-notice` on branch `feature/calendar-privacy`: versions with a content hash, an acknowledgement unique per
  employee and version, append-only rows, Markdown-subset text of at most 20,000 characters (BR28), self-service acknowledgement with no employee id in the request
  (`docs/modules/privacy-notice/README.md` BR1, BR12–BR14, BR20 on that branch; not yet on staging).

Reuse: `platform/notify`, `platform/jobs`, `platform/placement`, `platform/settings`, `platform/rbac` company scope, `platform/activity`, `db.InTx`.

Affected: no implemented module changes behavior. `notify.Insert` callers stay (L104: only `modules/settings/service_change.go` calls it today). The notification
`link` of this module points to a new page.

Not found:
- No announcement, acknowledgement, or audience table, endpoint, or screen (`rg -i announce` in `apps/` and `docs/modules/`: none; `docs/prd/README.md` row only).
- No permission key for an announcement. No announcement parameter in the catalog.
- No shared audience resolver by dimensions. `platform/placement` answers one employee on one date; a list of employees by filters does not exist.
- No employee shell and no route group for it on staging (ADR 0037 §4; the `schedule` pipeline adds them).
- Development data: not read (worker rule: `psql` is not allowed). The deployment has about 346 employees by the analysis of the IT team
  (`/tmp/next/input-analisis.md`: 92 office, 24 production, 230 store); the number sizes the fan-out only, no rule depends on it.

Practice (accessed 2026-12-23):
- Practice: Workday targets an announcement to an audience with a rule (for example new hires, a location, a job profile), not by one
  fixed list. Source: Workday admin guide, announcements, <https://doc.workday.com/admin-guide/en-us/manage-workday/tenant-configuration/navigation/tar1438106772604.html> [Kemungkinan Besar] (search snippet; page not read in full)
- Practice: A mandatory announcement needs a confirmation that the user has read it, and mandatory items are listed apart from the others.
  Source: Oracle Retail Brand Compliance Cloud, Announcements, <https://docs.oracle.com/en/industries/retail/retail-brand-compliance-cloud/latest/rbcwu/announcements.htm> [Kemungkinan Besar] (search snippet)
- Practice: I found no official Workday or SAP document on read acknowledgement or versioning of announcements. The version and
  re-acknowledgement rules come from issue #52 and the `privacy-notice` precedent. [Menebak] for any claim that the market does the same.
- Practice: Untrusted text is escaped on output; a closed Markdown subset that the renderer builds as React elements, with no HTML pass-through, keeps the stored-XSS risk of plain text [changed 2026-12-23]. Source: OWASP Cross Site Scripting Prevention Cheat Sheet,
  <https://cheatsheetseries.owasp.org/cheatsheets/Cross_Site_Scripting_Prevention_Cheat_Sheet.html> [Pasti]
- Practice: An audit record is never changed. Source: NIST SP 800-53 r5 AU-9, <https://csf.tools/reference/nist-sp-800-53/r5/au/au-9/> [Kemungkinan Besar] (URL pattern as in the `privacy-notice` docs; not fetched)
- Practice: The server decides from stored rows, not from a client flag. Source: OWASP ASVS 5.0 V2 (validate on the server), <https://github.com/OWASP/ASVS/tree/v5.0.0/5.0/en> [Pasti]
- Practice: An action that changes state runs as an atomic conditional update, so two parallel requests give one effect. Source: CWE-841, <https://cwe.mitre.org/data/definitions/841.html> [Kemungkinan Besar]

Overlap decisions:

| Concept | Owner | Decision |
|---|---|---|
| In-app notification, Web Push | `notification` (`platform/notify`) | Reused. The module adds no channel and no notification type. |
| Company scope of the actor | `platform/rbac` | Reused (ADR 0035). |
| Employee state, company, account link | `employee` | Read only. |
| Location, division, position, employee type on a date | `organization` through `platform/placement` | Read only. |
| Parameters (display days, default acknowledgement, reminder days) | `settings` catalog | New entries, owner module `announcement`. |
| Approval steps | none | Not used (Q1). The Settings workflow and the shared approval-step package of `calendar` and `privacy-notice` are not used. |
| Versions, audience, recipients, acknowledgements | `announcement` | New. |
| Privacy notice | `privacy-notice` | Separate module. No shared table. Shares only the pattern (self-service routes in `modules/me`, logic in `platform/`). |

### Tier

Proposed: **Full**. Fast triggers hit: goose migration; contract change and new endpoints; new permission keys; new River jobs; cross-module behavior (`notification`,
`placement`, `settings`, worker); a self-service route outside `RequirePerm`. Standard allows one track and one module; this job has a
contract, a backend, and a frontend track.

## Actors and permissions

Keys follow `docs/modules/rbac/README.md` levels (L243). The names are a user decision (A7, 2026-12-23). `permissions.yaml` gets them in the contract task of the plan.

| Actor | Can | Permission key | Scope (S05) | Status |
|---|---|---|---|---|
| Announcement viewer (HR) | List and read announcements, versions, recipients, and acknowledgement status | `announcement:read` (view) | Announcements whose audience companies are all in the access list; others 404 | planned |
| Announcement author (HR) | Create and edit a draft, create a correction draft of a published announcement, delete a draft | `announcement:manage` (manage; depends on `announcement:read`) | Same | planned |
| Announcement publisher (HR) | Publish, schedule, cancel a schedule, expire now, and archive | `announcement:publish` (full; depends on `announcement:manage`) | Same; an audience of every company needs `company:access:all` (BR7) | planned |
| Employee (any active account of an employee in the snapshot) | Read the announcements it received and acknowledge | none (self-service; own recipient row only) | Own employee | planned |
| Settings maker, checker | Change the announcement parameters | `settings:manage`, `settings:approve` (existing) | Global scope only (BR23) | planned |
| Worker (system) | Publish a scheduled version, expire, remind, fan out notifications | none: no request, no actor | All announcements | planned |

A system position passes every permission check. Do not use it to show a 403 or a hidden control. No key lets anyone acknowledge for an employee (BR13).

## Scope

In scope:
- Announcement with versions, limited Markdown text (BR28), and a status (BR1–BR5).
- Audience by filters or by a list of employees, fixed as a recipient snapshot at publish (BR6–BR10).
- Scheduled publish, expiry, expire now, and archive (BR11–BR14).
- Acknowledgement of the exact version, the HR follow-up list, and the home card of unread required announcements (BR15–BR20, BR29).
- Reminders and notifications (BR21, BR22).
- Settings parameters, activity log, and abuse cases (BR23–BR26).

Out of scope: see Problem and impact → Non-goals.

## Business rules

Terms: an "announcement" has one or more "versions". A "version" is one title and one body with a number. The "current version" is the
latest PUBLISHED one; a DRAFT or SCHEDULED version is never current until it publishes. A "recipient" is one employee in the snapshot of an announcement. An "acknowledgement" is the recorded
confirmation of one recipient for one version.

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| BR1 | A version holds a number that starts at 1 and grows by 1 per announcement, a title of at most 200 characters, a body of at most 20,000 characters in the Markdown subset of BR28 [changed 2026-12-23: was plain text], a status, the flag "acknowledgement required", an optional due date, an optional display end date, and, after the publish, the SHA-256 hash of its title and body. | Issue #52; privacy-notice BR1, BR20; A1 | DB + service | planned |
| BR2 | The version statuses are DRAFT, SCHEDULED, PUBLISHED, SUPERSEDED, EXPIRED, and ARCHIVED. The allowed transitions are: DRAFT → PUBLISHED (publish now), DRAFT → SCHEDULED (publish later), SCHEDULED → PUBLISHED (the worker at the publish time), SCHEDULED → DRAFT (cancel the schedule), PUBLISHED → SUPERSEDED (a newer version publishes), PUBLISHED → EXPIRED (the display end passes, or "expire now"), and EXPIRED → ARCHIVED. The server refuses every other transition with 409. A DRAFT can also be deleted. | Issue #52 states (review and approved dropped by Q1); A2 | service (atomic conditional update) | planned |
| BR3 | Title, body, flags, and dates change only in DRAFT. A version that is SCHEDULED, PUBLISHED, SUPERSEDED, EXPIRED, or ARCHIVED is never edited. | Issue #52 ("Published content is not edited") | service + DB guard | planned |
| BR4 | A correction of a published announcement creates a new DRAFT version of it. An announcement holds at most one DRAFT or SCHEDULED version beyond its current published version. When the new version publishes, the previous PUBLISHED version becomes SUPERSEDED in the same transaction. A SCHEDULED correction does not replace the PUBLISHED version: until it publishes, the PUBLISHED version stays current, employees read it, and recipients acknowledge it. | Issue #52; Q4 | service (`db.InTx`) | planned |
| BR5 | No approval step exists. A holder of `announcement:publish` publishes directly, also its own draft. Every state change writes an activity log line. | Q1 (user, 2026-12-23) | service | planned |
| BR6 | The audience of an announcement is chosen at the first draft and holds: a set of companies (at least one) and, optionally, filters by employee type, division, position, and location, or a list of specific employees. Between dimensions the filters combine with AND. Inside one dimension they combine with OR. A division filter includes the child divisions. A list of specific employees is an alternative to the filters; the two are not mixed. | Issue #52 (combinations, specific employees); Q2; A3 | service | planned |
| BR7 | Every company of the audience, and the company of every specific employee, must be in the access list of the actor. Otherwise the answer is 404. An audience of every company (no company filter) needs `company:access:all`. | ADR 0035 decisions 3–5; S05, S09 | service | planned |
| BR8 | At the first publish of an announcement (the one that finds `recipients_fixed_at` empty), the server fixes the recipients once: each employee in ACTIVE state on the publish date whose company and effective placement on that date match the audience (company, employee type, division, position, location). It stores one recipient row per employee in the same transaction as the status change, and it sets `recipients_fixed_at` in that transaction with a conditional update (`WHERE recipients_fixed_at IS NULL`), so only one request makes the snapshot. A later publish (a correction) finds it set and never resolves or inserts recipients. A first publish with zero recipients answers 422 and leaves nothing set. A first publish with more recipients than the Settings parameter `announcement.max_recipients` answers 422 `AUDIENCE_TOO_LARGE` and leaves nothing set [changed 2026-12-23: the limit was a code constant]. | Q2 (user, 2026-12-23); issue #52; legacy review Q3 (user, 2026-12-23) | service (one set-based statement, no loop) | planned |
| BR9 | The recipient list never changes after the publish. An employee who joins, moves, or changes type later is not added or removed. HR reaches a new employee with a new announcement. | Q2 | service | planned |
| BR10 | The new version of BR4 keeps the audience and the recipient snapshot of the first publish. The server never computes the recipients again for a later version: an employee who matched only after the first publish is not a recipient of any version. A change of audience is not allowed in a new version. | A3 | service | planned |
| BR11 | A scheduled publish stores the publish time. A River job publishes the version at that time, runs BR8 with the publish date, and writes the activity line with no actor in the text of the request. A job that runs for a version that is no longer SCHEDULED does nothing. | Issue #52 (scheduled); ADR 0034 | River job | planned |
| BR12 | The display end of a version defaults to the publish time plus the Settings parameter "default display days". A job moves a PUBLISHED version to EXPIRED when the display end has passed. A holder of `announcement:publish` can expire a PUBLISHED version at once. | Issue #52 (default display period, expired); A2 | River job + service | planned |
| BR13 | A holder of `announcement:publish` archives an EXPIRED version. An archived version leaves the lists of the employee. HR still reads it, with its acknowledgement history. Nothing is deleted. | Issue #52 (archived); D11 | service | planned |
| BR14 | A publish, a schedule, an expire, and an archive take an idempotency key. The same key and body make one transition. A parallel request for the same transition gives one effect and 409 for the other. | S11; D12–D14 | DB unique + atomic update | planned |
| BR15 | A recipient acknowledges only a version that is PUBLISHED, has the flag "acknowledgement required", and is the current version of the announcement (the latest PUBLISHED one, never a SCHEDULED or DRAFT version). The request names the version id and the content hash. Two cases are split. (a) This recipient already has an acknowledgement row for the exact version id and hash of the request: the route returns that row with 200 (a repeat, BR16), even when a newer version has been published since or the version has expired. (b) Otherwise an older version, an expired one, or a hash that does not match answers 409 `VERSION_NOT_CURRENT`, and the body names the current version. | Issue #52 ("exact version"); Q4; privacy-notice BR13 | service | planned |
| BR16 | An acknowledgement row holds the recipient, the version, the content hash, the account, and the server time. It is unique per recipient and version. A repeat of the same recipient, version, and hash returns the existing row and creates no second one, also after a newer version has been published (BR15 case a). No endpoint changes or deletes a row. | Issue #52 AC; NIST AU-9; privacy-notice BR14 | DB unique + trigger | planned |
| BR17 | Only the employee of the signed-in account acknowledges, for itself. The request has no employee id. An act-as session is refused with 403. No permission key allows an acknowledgement for another employee; HR cannot do it. An account without an employee, or an employee who is not a recipient, gets 404. | Issue #52 ("HR cannot acknowledge on behalf"); Settings BR37; A4 | service | planned |
| BR18 | A new version with the flag "acknowledgement required" asks the same recipients again. The acknowledgement of an earlier version never counts for the new one. The old acknowledgements stay as records. | Q4 (user, 2026-12-23) | service | planned |
| BR19 | A holder of `announcement:read` sees for each version: the number of recipients, the number acknowledged, and the list of recipients with their status (acknowledged with time, or pending), their employee state, and whether the due date has passed. HR sees no body of acknowledgement text beyond this. The list pages and never loads every recipient at once. | Q3 (user, 2026-12-23) | service | planned |
| BR20 | A recipient reads the announcements it received on `/me/announcements`, in the employee shell, mobile-only, one column, with the home card "Pengumuman Wajib Dibaca" on `/me/home` as the entry (user decision 2026-12-25: no bottom navigation item; the pages mark "Beranda"): the versions PUBLISHED or EXPIRED of its snapshot rows, newest first, with the pending acknowledgements first. The list continues with an opaque cursor from the API (the order key is pending first, then `published_at` descending, then id descending), never with page numbers, because an acknowledgement moves a row to another group. The routes use only the token account; the request has no employee id. The own list takes an additive optional filter `pending` that keeps only the unread required rows (BR29) [changed 2026-12-23]. The notification link opens the announcement. | Q5 (user, 2026-12-23); ADR 0037 §4; ADR 0039 | `me`-style service + web | planned |
| BR21 | A publish notifies the accounts of the recipients once through `platform/notify`, with the link of BR20. A new published version notifies them again. The notification work is created in the transaction of the publish (`InsertTx`) and runs in chunks. A notification failure never changes the publish or the acknowledgement. | Notification BR33, BR34; ADR 0034 | `platform/notify` + River job | planned |
| BR22 | When a version requires acknowledgement and has a due date, an hourly River job reminds each recipient that has not acknowledged, on each day offset that the Settings parameter `announcement.reminder_offsets` lists (days before the due date). The job sends only at or after the hour `announcement.reminder_hour` (business time zone `Asia/Jakarta`) on the offset day, so a run that missed the hour sends later the same day [changed 2026-12-23: the hour was a code schedule]. It sends at most one reminder per recipient, version, and offset. It sends none after the version is EXPIRED or for an employee who is not ACTIVE. There is no escalation and no block of another feature. | Q3 (user, 2026-12-23); issue #52 | River job | planned |
| BR23 | The business values are Settings parameters of the owner module `announcement`, global scope only: the default of the flag "acknowledgement required", the default display days, the reminder day offsets, and, since 2026-12-23, the recipient limit `announcement.max_recipients`, the limit of listed employees `announcement.max_listed_employees`, and the reminder hour `announcement.reminder_hour` [changed 2026-12-23: six parameters, user decision Q3]. Each parameter has a hard ceiling in its schema, so Settings can never lift a protection limit above it (S22). The code holds no such number or default. A publish stores the id of the parameter version it used. | Issue #52 ("no hardcode", versions stored); `docs/modules/settings/README.md` BR7 | catalog seed + archtest | planned |
| BR24 | A read of an announcement needs `announcement:read`, a draft or edit needs `announcement:manage`, and a publish, schedule, expire, or archive needs `announcement:publish`. An announcement whose audience has a company outside the access list answers 404, and a list leaves it out. | ADR 0035; S01, S05 | service | planned |
| BR25 | Every mutation writes one activity log line in the same transaction, with the announcement id, the version number, and the action. It holds no body text. An acknowledgement line holds the employee number and the version number only. | S02; employee BR17; privacy-notice BR19 | service | planned |
| BR26 | The title is shown as plain text, escaped. The body is shown only through the renderer of BR28; raw HTML in a title or a body is never rendered or passed through, it shows as literal text [changed 2026-12-23: was "no HTML is stored or rendered", now Markdown subset]. A body over 20,000 characters, or a title over 200, answers 422. | OWASP XSS cheat sheet; [Menebak] for the limits | service + web | planned |
| BR27 | A list of specific employees holds at most the number of the Settings parameter `announcement.max_listed_employees` [changed 2026-12-23: was a code proposal of 500]; a larger audience uses the filters. Every id is checked against the company scope in one statement. An unknown id and an out-of-scope id answer the same 404. | S09; S22; legacy review Q3 (user, 2026-12-23) | service | planned |
| BR28 | [new 2026-12-23] The body is Markdown text in a closed subset. Blocks: a paragraph (a blank line separates paragraphs; a single newline is kept as a line break) and a bullet list (consecutive lines that start with "- "; one level). Inline: bold `**text**` and a link `[text](https://target)`. Everything else is literal text: HTML, headings, italic, code, tables, images, and bare URLs. The server refuses with 422 `VALIDATION_ERROR` (field `body`) every link whose target is not `https://` followed by a host, is longer than 2,048 characters, or holds a space or a control character; this includes `javascript:`, `data:`, `http:`, `mailto:`, and relative targets. It refuses image syntax `![text](target)`. The server checks the text at every draft save and again at the publish. The renderer of the web app makes an anchor only for a target that passes the same rule, with `rel="noopener noreferrer nofollow"` and `target="_blank"`, and otherwise shows the text. The hash covers the raw Markdown text. The title is plain text. No HTML is stored as markup or rendered. Test vectors: `data.md` → Text format. | User decision 2026-12-23 ("Gunakan rich text yang format md jangan html"); legacy PRD §14 (limited format, no HTML); OWASP XSS cheat sheet | service + web (own renderer, no new dependency) | planned |
| BR29 | [new 2026-12-23] The landing page of the employee shell (`/me/home`, schedule BR64) [changed 2026-12-25: was `/me/schedule`] shows a card "Pengumuman Wajib Dibaca" with the unread required announcements of the employee: versions that are PUBLISHED, require acknowledgement, and have no acknowledgement of the own recipient row. The card shows at most 5 rows (title, due date, a badge when the due date has passed) and the link "Lihat semua" to `/me/announcements`. Without a pending row the card shows a placeholder [changed 2026-12-25: was hidden]. The data comes from the own-list route with the additive filter `pending` (`api.md` #17); no new endpoint. The `schedule` pipeline provides the slot on its landing page; this module provides the card component. | User decision Q1, 2026-12-23 (legacy PRD §14: required items on the home page); ADR 0039 (`feature/schedule`) | service + web | planned |

## Acceptance criteria

| ID | Rule | Given / when / then | Screen | Covered by |
|---|---|---|---|---|
| AC1 | BR1, BR3 | Given a DRAFT, when HR edits its body, then it is saved; given SCHEDULED or PUBLISHED, when HR edits it, then 409 and the text is unchanged. | `/announcement/[id]` | service test |
| AC2 | BR1, BR26 | Given a body of 20,001 characters or a title of 201, when HR saves, then 422. | `/announcement/[id]` | route test |
| AC3 | BR2 | Given a DRAFT, when the publisher publishes it, then it is PUBLISHED with the publish time and the stored hash. Given a PUBLISHED version, when HR asks to publish again, then 409. | `/announcement/[id]` | service test |
| AC4 | BR2 | Given an EXPIRED version, when someone moves it to PUBLISHED or SCHEDULED, then 409 (no such transition). | - | service test |
| AC5 | BR4, BR10 | Given announcement N with version 1 PUBLISHED, when HR creates a correction, then version 2 is a DRAFT with the same audience; when it publishes, then version 1 is SUPERSEDED and version 2 is PUBLISHED in one transaction. | `/announcement/[id]` | service test |
| AC6 | BR4 | Given version 2 is already a DRAFT, when HR creates another correction, then 409. | - | service test |
| AC7 | BR5 | Given an account that holds `announcement:publish` and wrote the draft, when it publishes, then it succeeds with no second account, and one activity line holds the action. | - | route test |
| AC8 | BR24 | Given an account with `announcement:manage` only, when it publishes, then 403; with no token, then 401. | - | route test |
| AC9 | BR6, BR8 | Given the audience is company A, employee type "Tetap", and division D, and the employees: e1 (A, Tetap, a child of D), e2 (A, Kontrak, D), e3 (B, Tetap, D), when the publish runs, then only e1 is a recipient. | - | service test |
| AC10 | BR6 | Given two employee types and two locations in the audience, when the publish runs, then an employee matches when its type is one of the two AND its location is one of the two. | - | service test |
| AC11 | BR6 | Given an audience with a list of specific employees and a type filter at the same time, when HR saves, then 422. | `/announcement/[id]` | route test |
| AC12 | BR7 | Given an actor whose access list lacks company B, when it creates an audience that holds B, or reads an announcement of B, then 404, and its list leaves it out. | - | route test |
| AC13 | BR7 | Given an actor without `company:access:all`, when it publishes an audience with no company filter, then 404; with `company:access:all`, then it succeeds. | - | route test |
| AC14 | BR8 | Given an employee in SUSPENDED state matches the filters, when the publish runs, then it is not a recipient. | - | service test |
| AC15 | BR8 | Given the filters match no ACTIVE employee, when the publisher publishes, then 422 and the version stays DRAFT. | - | service test |
| AC16 | BR8 | Given a version with 340 matching employees, when it publishes, then 340 recipient rows exist, written by one set-based statement, and the status change is in the same transaction. | - | service test |
| AC17 | BR9 | Given a published announcement, when a matching employee joins later, then it has no recipient row and sees nothing; a recipient who moves to another company keeps its row. | - | service test |
| AC18 | BR11 | Given a version SCHEDULED for a later time, when the time passes and the job runs, then it is PUBLISHED and the recipients are fixed on that date; a rerun of the job changes nothing. | - | job test |
| AC19 | BR11 | Given a SCHEDULED version that HR moved back to DRAFT, when the job runs, then it does nothing. | - | job test |
| AC20 | BR12 | Given a version with display end D, when the job runs after D, then it is EXPIRED; given "expire now", then it is EXPIRED at once. | - | job test, service test |
| AC21 | BR12 | Given the Settings default display days is 14 and no display end is set, when the version publishes on 2027-03-01, then its display end is 2027-03-15 [computed: 1 March + 14 days], and the used parameter version id is stored. | - | service test |
| AC22 | BR13 | Given an EXPIRED version, when the publisher archives it, then it leaves the employee list and HR still reads its acknowledgement history; given a PUBLISHED version, when HR archives it, then 409. | - | service test |
| AC23 | BR14 | Given two publish requests with the same idempotency key, when both run, then one transition happens. Given two different keys in parallel, then one wins and the other gets 409. | - | concurrency test |
| AC24 | BR15, BR16 | Given a recipient and a PUBLISHED version that requires acknowledgement, when it sends the version id and the right hash, then one row exists with the hash, the account, and the server time. | `/me/announcements` | route test |
| AC25 | BR15 | Given version 2 is current, when the recipient acknowledges version 1, then 409 `VERSION_NOT_CURRENT` and the body names version 2. | `/me/announcements` | route test |
| AC26 | BR15 | Given the right version id and a wrong hash, when the recipient acknowledges, then 409. | - | route test |
| AC27 | BR15 | Given an EXPIRED version, when a recipient acknowledges it, then 409. Given a version that does not require acknowledgement, then 409 and no row. | - | route test |
| AC28 | BR16 | Given an acknowledgement exists, when the recipient sends it again, or two requests run in parallel, then the same row returns and the count stays 1. | - | route test, concurrency test |
| AC29 | BR16 | Given an acknowledgement row, when any update or delete is tried, then it is refused. | - | DB test |
| AC30 | BR17 | Given HR holds all announcement keys, when it sends an acknowledgement with the id of another employee, then no such input exists (422 for an unknown field) and no row is created. | - | route test |
| AC31 | BR17 | Given an act-as session of an account with an employee, when it acknowledges, then 403 and no row. | - | route test |
| AC32 | BR17 | Given an account of a system administrator with no employee, or an employee who is not a recipient, when it acknowledges or reads the announcement, then 404. | - | route test |
| AC33 | BR17 | Given no token, when a request reads or acknowledges, then 401. A self-service route has no 403 test; it tests the own-row scope (AC32, AC37). | - | route test |
| AC34 | BR18 | Given version 1 acknowledged by 300 recipients, when version 2 publishes with the flag set, then the 340 recipients of the snapshot of version 1 are pending for version 2, no recipient is added or removed, and the 300 old rows stay. | - | service test |
| AC35 | BR18 | Given version 2 publishes with the flag not set, then no acknowledgement is asked and the list of HR shows no pending rows for version 2. | - | service test |
| AC36 | BR19 | Given a version with 340 recipients and 300 acknowledgements, when HR reads it, then the counts are 340 and 300 and the pending list has 40 rows with employee state and due status; the list pages. | `/announcement/[id]` | route test |
| AC37 | BR20 | Given announcements for two employees, when one lists its own, then it sees only its own recipient rows, pending first, newest first; ARCHIVED, DRAFT, and SCHEDULED versions are not shown. | `/me/announcements` | route test |
| AC38 | BR21 | Given a publish with 340 recipients, when the transaction commits and the worker runs, then each recipient account has one notification with the link of BR20; a rerun adds none. | - | job test |
| AC39 | BR21 | Given the publish transaction rolls back, then no recipient row, no notification, and no job exist. Given the push service fails, then the publish and the rows stay. | - | service test |
| AC40 | BR22 | Given a due date of 2027-03-15 and offsets [3, 1], when the job runs on 2027-03-12 and on 2027-03-14, then each pending recipient gets one reminder each day; a rerun on the same day adds none; an acknowledged recipient gets none. | - | job test |
| AC41 | BR22 | Given the version is EXPIRED, or the employee is SUSPENDED, when the job runs, then no reminder is sent. | - | job test |
| AC42 | BR23 | Given an empty database after the catalog sync, when the code is searched for the default display days, the reminder offsets, the default flag, the recipient limit, the limit of listed employees, and the reminder hour [changed 2026-12-23: three more values], then none are found; they come from seed data. A proposed value for a company scope is refused by Settings. | - | archtest, service test |
| AC43 | BR23 | Given Settings changed the default display days after a publish, when HR reads the old version, then it shows the parameter version id it used and its display end is unchanged. | - | service test |
| AC44 | BR25 | Given any mutation, when it commits, then one activity line holds the action, the announcement id, and the version number, and no body text; an acknowledgement line holds the employee number and version number only. | - | service test |
| AC45 | BR26 | Given a body with `<script>alert(1)</script>`, when the screen shows it, then the text is escaped. | `/me/announcements`, `/announcement/[id]` | UI test |
| AC46 | BR27 | Given a list of specific employees that holds an id of company B outside the scope, and one unknown id, when HR saves, then 404 for both with the same body; a list over the cap answers 422. | - | route test |
| AC47 | BR4, BR15 | Given version 1 is PUBLISHED and requires acknowledgement and version 2 is SCHEDULED for a later time, when a recipient acknowledges version 1, then one row exists for version 1; the own list and page show version 1. When version 2 publishes, then a recipient that acknowledged version 1 and sends version 1 again gets 200 and the existing row, and a recipient that never acknowledged version 1 and sends it gets 409 `VERSION_NOT_CURRENT` that names version 2. | `/me/announcements` | route test |
| AC48 | BR8, BR10 | Given announcement N was first published with 340 recipients, and a matching employee joined after that, when version 2 publishes, then the recipient list still has 340 rows, the new employee has no row, and the publish resolves no audience. | - | service test |
| AC49 | BR8 | Given two first publishes of the same announcement run in parallel with different keys, when both finish, then one made the 340 recipient rows, the other answers 409 `INVALID_TRANSITION`, and no row is repeated or hidden by a conflict clause. | - | concurrency test |
| AC50 | BR20 | Given a feed with 25 rows, 3 of them pending, and the client has the first fetch of 10, when the employee acknowledges a pending row and the screen refetches from the first cursor, then the row moves to the acknowledged group, no row appears twice, and no row is skipped. | `/me/announcements` | route test, UI test |
| AC51 | BR3, BR16 | Given a version that moves from DRAFT to PUBLISHED, when the same update also changes the body, or sets a content hash that is not the hash of the stored title and body, or an acknowledgement is inserted with an account that is not the account of the recipient employee, then the database refuses it. | - | DB test |
| AC52 | BR28, BR26 | [new 2026-12-23] Given a body with `[a](http://x.id)`, `[a](javascript:alert(1))`, `[a](data:text/html,x)`, `[a](mailto:a@x.id)`, `[a](/relatif)`, `![i](https://x.id/i.png)`, `[a](https://x.id/a b)` (a target with a space), or a link target of 2,049 characters, when HR saves, then 422 on the field `body` for each; given `[a](https://x.id/p?q=1)` and `**tebal**` and "- satu", then it is saved; given `<b>x</b>` and `# judul`, then it is saved as literal text. | `/announcement/new` | route test, service test |
| AC53 | BR28, BR26 | [new 2026-12-23] Given the body "Halo **tim**", a blank line, "- satu", "- dua", a blank line, and `[situs](https://x.id)`, when a screen renders it, then it shows one paragraph with bold text, one list with two items, and one anchor with `rel="noopener noreferrer nofollow"` and `target="_blank"`; given a stored body `<img src=x onerror=alert(1)>` or `[a](javascript:alert(1))`, then the screen shows the text and creates no element and no anchor. | `/me/announcements/[id]`, `/announcement/[id]` | UI test, logic test |
| AC54 | BR29 | [new 2026-12-23] Given an employee with 7 pending required announcements, when it opens `/me/home`, then the card lists 5 rows (title, due date, a badge for an overdue one), the title badge "5+" (the response holds a non-null `next_cursor`, so at least 6 are pending; the badge never shows the total), and the link "Lihat semua"; given 3 pending (`next_cursor` is `null`), then the title badge shows "3", the number of returned rows; given none pending, then the placeholder of AC58 [changed 2026-12-25: was no card]; given it acknowledges one, then the card refetches and shows the rest; an EXPIRED, not required, or acknowledged version is never in the card; the route with `filter=pending` returns only own rows. | `/me/home` (card slot) | route test, UI test |
| AC55 | BR8, BR27, BR23 | [new 2026-12-23] Given `announcement.max_recipients` is 300 and an audience matches 340 employees, when the first publish runs, then 422 `AUDIENCE_TOO_LARGE` and nothing is set; given `announcement.max_listed_employees` is 2 and a list holds 3 ids, then 422; given Settings proposes a value above the ceiling of the schema, then Settings refuses it; given a catalog with no version of the key, then 422 that names the key. | - | service test |
| AC56 | BR22, BR23 | [new 2026-12-23] Given `announcement.reminder_hour` is 8, a due date of 2027-03-15, and the offset 1, when the hourly job runs on 2027-03-14 at 07:30 `Asia/Jakarta`, then no reminder is sent; at 08:10, then each pending recipient gets one; a run at 14:00 the same day after a missed 08:00 run sends once; a rerun sends none. | - | job test |
| AC57 | BR20 | [new 2026-12-25] Given a feed with 2 pending rows and 1 other row, when the employee opens the list, then "Perlu Konfirmasi" holds the 2 rows with the count 2, and "Lainnya" holds the other row. While each loaded row is pending and more rows can follow, the count has a plus. A group without a row does not show. | `/me/announcements` | UI test + browser |
| AC58 | BR29 | [new 2026-12-25] Given no pending required announcement, when the employee opens `/me/home`, then the card "Pengumuman" shows "Tidak ada pengumuman yang perlu dikonfirmasi." and the link "Lihat semua", with no badge. Given the read fails, then the card shows "Pengumuman gagal dimuat." and never the text of an empty card. | `/me/home` | UI test + browser |

QA scope: report needed: black box AC1–AC58, white box BR1–BR29 [changed 2026-12-23: was AC1–AC51 and BR1–BR27]. `feature-plan` copies this line into `Execution Context`.

## Abuse cases

Required: the module touches permissions, scoped data, and an audit proof.

| ID | Case | Attack | Expected result | Rule | Test | Status |
|---|---|---|---|---|---|---|
| AB1 | Acknowledge on behalf | HR, or any actor, sends an acknowledgement for another employee (id in body or path) | No such input; 422 or 404; no row | S01, BR17 | AC30 | planned |
| AB2 | Act-as acknowledge | A holder of an act-as grant acknowledges as the target | 403; no row | BR17 | AC31 | planned |
| AB3 | Stale or forged version | The client sends an old version id or a changed hash | 409 `VERSION_NOT_CURRENT` | BR15 | AC25, AC26 | planned |
| AB4 | Cross-scope audience or read | An actor targets or reads an announcement of a company outside its access list | 404; not in the list | S09, BR7, BR24 | AC12, AC13 | planned |
| AB5 | Edit after publish | A client edits the text of a published version | 409; hash unchanged | BR3 | AC1 | planned |
| AB6 | Double publish | Two publishers publish the same version in parallel, or a request repeats | One effect, the other 409 | BR14, D12–D14 | AC23 | planned |
| AB7 | Stored XSS | A body with HTML or a script | Shown as literal text; no element is created | BR26 | AC45, AC53 | planned |
| AB12 | Hostile link or beacon | [new 2026-12-23] A body with a `javascript:` or `data:` link, an `http:` link, or an image that loads from a remote host | 422 at save; the renderer makes an anchor only for a valid `https://` target and never renders an image | BR28 | AC52, AC53 | planned |
| AB8 | Employee probe | An actor lists unknown and out-of-scope employee ids to learn who exists | The same 404 for both | S09, BR27 | AC46 | planned |
| AB9 | Replay of acknowledgement | The same acknowledgement sent twice or in parallel | One row | BR16, D14 | AC28 | planned |
| AB10 | Recipient tampering | A client edits the recipient list or the status of a row | No endpoint; rows are written only at publish | BR9 | AC17 | planned |
| AB11 | Wrong or hostile publish | A publisher sends a false announcement to every company | Needs `company:access:all` and `announcement:publish`; the version is immutable and the activity line names the actor; a correction is a new version | BR5, BR7 | AC13, AC44 | planned |

## SOP decisions

| Rule | Decision | Reason |
|---|---|---|
| D11 | No delete after a version leaves DRAFT; only DRAFT is deleted | Versions and acknowledgements are records (BR13, BR16) |
| S11 | An idempotency key on publish, schedule, expire, and archive | BR14 |
| D12–D14 | Atomic conditional update for each transition; unique key on (recipient, version) | BR2, BR16 |

## SOP decisions

Only the rules where the design makes a choice.

| Rule | Decision | Reason |
|---|---|---|
| D10 | HR list and recipient list are paged (25, take up to 500, window of ADR 0013); the own list is infinite scroll with a server `take` of 10 per fetch and an opaque keyset cursor instead of `page` (an acknowledgement changes the order key of a row, so offset paging would repeat or skip rows; ADR 0013's window does not apply to a cursor) | User decision Q1–Q3 (2026-12-23); design review a2-F1 |
| D11 | Hard delete only for a DRAFT; every later status is kept; recipients, acknowledgements, and reminders are never deleted | BR13, BR16; final retention is the PRD row `data-protection` (A8) |
| D12 | Each transition is one conditional `UPDATE … WHERE status = <from>`; a database trigger allows only the pairs of BR2 | BR2, BR14 |
| D13 | Constraints: two partial unique indexes (one PUBLISHED, one open version), composite FKs on the acknowledgement, append-only triggers, a guard trigger on a published text, a deferred company rule | data.md → Data rules |
| D14 | Lock order: advisory lock of the request key (`7_310_001`), the `announcements` row `FOR UPDATE`, then the version; the acknowledge takes the version `FOR SHARE` | flow.md → Lock order |
| S01, S05 | The three employee routes are in `modules/me`, with no `RequirePerm`; own recipient row only | `privacy-notice` pattern (ADR 0038 on branch `feature/calendar-privacy`); `ARC` decision DD1 |
| S11 | An idempotency key on publish, schedule, expire, and archive; the table `announcement_requests` | BR14 |
| S13 | A published text never changes; a correction is a new version | BR3, BR4 |
| J02 | The notification work is inserted in the publish transaction (`InsertTx`) | BR21; ADR 0034 |
| J09 | Periodic jobs with a fixed `ID`; the business time zone is `Asia/Jakarta` | flow.md → Jobs |
| H06 | Additive contract only: one new path file and three new paths in `me.yaml` | api.md → Contract changes |

## Coverage

| # | Category | Status | Source |
|---|---|---|---|
| C1 | Problem and outcome | Clear | `Problem and impact`; issue #52 |
| C2 | Actors, permissions, scope | Clear | `Actors and permissions`; ADR 0035; keys decided in A7 (user, 2026-12-23) |
| C3 | Scope and non-goals | Clear | `Scope`; Q1–Q5 |
| C4 | Rules and examples | Clear | BR1–BR29, AC1–AC56 |
| C5 | Data, lifecycle, delete strategy | Clear | BR2, BR13, BR16; retention is A8 |
| C6 | States and transitions | Clear | BR2; A2 (user, 2026-12-23); `flow.md` → Status lifecycle |
| C7 | UX flow and list mode | Clear | `ui.md`; list modes decided on 2026-12-23 (Q1–Q3 of design batch 1) |
| C8 | Edge, failure, abuse cases | Clear | AB1–AB11 |
| C9 | Integrations and background work | Clear | BR11, BR12, BR21, BR22 (River, `platform/notify`); no external system |
| C10 | Non-functional, privacy, compliance | Partial | The acknowledgement is proof of reading, not legal consent. The text is internal. The text limits (BR26) are [Menebak]; the recipient limit and the listed-employee limit are Settings parameters (BR8, BR27). Retention is A8 |
| C11 | Impact on modules and contract | Clear | `Codebase findings` → Affected |
| C12 | Terminology | Partial | New terms (announcement, version, recipient, acknowledgement) go to `docs/product-context.md` in a plan task |
| C13 | Completion signal | Clear | AC1–AC56 |

## Clarifications

### Session 2026-12-23

Round 1 was answered by the user on 2026-12-23 (relayed by the coordinator).

- Q1 (approval) → A: follow RBAC only. There is no staged approval step and no Settings workflow. The holder of the publish key publishes directly. The trail is the activity log, as in the import decision. (user, 2026-12-23) → BR5, Non-goals, Weak point 1.
- Q2 (audience) → A: option 1. A snapshot at publish: company (required) and optional filters by employee type, division, position, and location, or specific employees; ACTIVE employees on the publish date. Employees that join later are not added. (user, 2026-12-23) → BR6–BR9.
- Q3 (acknowledgement) → A: option 1. Required or not per announcement, optional due date, reminders, the list of recipients that have not acknowledged, no block of another feature, no escalation. (user, 2026-12-23) → BR19, BR22.
- Q4 (versions) → A: a correction of a published announcement is a new version, with no approval, published by a holder of the publish key. The old version is SUPERSEDED. The recipients acknowledge again when acknowledgement is required. The acknowledgement stores the version and the content hash. (user, 2026-12-23) → BR4, BR15, BR18.
- Q5 (reading place) → A: option 1. Page `/me/announcements`; its shell was the backoffice shell on 2026-12-23 and changed to the employee shell by the mobile-scope decision below (the URL stays); self-service API with the row of the token account only. The place of the code (`modules/me` or an archtest exception) is for `ARC`, together with `privacy-notice`. (user, 2026-12-23) → BR17, BR20.

ASSUMPTION rows (for the Ready stop; the user confirms or changes each one):

- A1 → the text is plain, Indonesian only, at most 20,000 characters, title at most 200 [Menebak, same limits as `privacy-notice` Decision A2]. No attachment. → BR1, BR26.
- A2 → the states are DRAFT, SCHEDULED, PUBLISHED, SUPERSEDED, EXPIRED, ARCHIVED. SCHEDULED stays because issue #52 lists "scheduled" and BR12 needs a job anyway. "Expire now" exists for a wrong publish. Archive is manual and only from EXPIRED. [Menebak] → BR2, BR12, BR13.
- A3 → a correction keeps the audience and recipients; HR cannot change the audience in a new version. A list of specific employees and the filters are not mixed. [Menebak] → BR6, BR10.
- A4 → an account without an employee (a system administrator) is never a recipient and cannot read or acknowledge. An employee that becomes SUSPENDED or INACTIVE keeps its recipient row; it gets no reminder; HR sees its state. [Menebak] → BR17, BR19, BR22.
- A5 → an announcement that does not require acknowledgement has no read tracking and no acknowledgement row. HR sees only recipient counts. [Menebak] → Non-goals, BR15.
- A6 → Settings parameters are global scope only (as the push parameters). The audience dimensions are a code structure (company, employee type, division, position, location); their values come from the master data. The issue item "master data for audience types" needs no new list. [Menebak] → BR23.
- A7 → permission keys `announcement:read` (view), `announcement:manage` (manage), `announcement:publish` (full). The same account may draft and publish. [Menebak; L243] → `Actors and permissions`, BR24.
- A8 → versions, recipients, and acknowledgements are kept with no deletion job. Final retention is the data-protection row. [Menebak, same as `privacy-notice` Decision A4] → no cleanup job.
- A9 → the notification type stays `GENERAL`; the Web Push content mode and types stay in the Settings parameters of `notification`. [Pasti: no enum value is added by this module] → BR21.

### Design session 2026-12-23 (design batch 1, answered by the user through the coordinator)

- Design Q1 (list mode of `/announcement`) → A: paged, 25 per page, status filter in the URL. (user) → `ui.md`.
- Design Q2 (list mode of the recipient list) → A: paged, 25 per page, the pending filter in the URL. (user) → `ui.md`, `api.md` #13.
- Design Q3 (list mode of `/me/announcements`) → A: infinite scroll, not paged, pending acknowledgements first; natural on a phone; the server keeps a page size limit per fetch (10) and the list window. (user) → `ui.md`.
- Design Q4 (shape of create and edit) → A: full pages `/announcement/new` and `/announcement/$id/edit`. (user) → `ui.md`.
- Mobile scope (user decision 2026-12-23, relayed in design review round 2): every employee-facing page lives in the employee shell and is mobile-only: one column, no desktop layout, designed for phones. The pages of the shell are Jadwal Saya, Pengumuman Saya, Pemberitahuan Privasi, and Profil Saya (the existing `/me` pages). PWA: a web app manifest now (installable), no service worker and no offline cache now; the service worker and its per-session cache rules come with attendance (#54). The `schedule` pipeline owns the shell (ADR 0037 amendment, layout, landing rule, manifest). The employee entry of this module is the item "Pengumuman" of the bottom navigation, and notification links open `/me/announcements/{id}` in the shell. The HR screens stay in the backoffice shell. → `ui.md`, BR20.
- Accepted without a question (user, 2026-12-23; the first clause on the account menu is replaced by the mobile-scope decision above): entry through the account menu item "Pengumuman" and the notification link; sidebar group "Karyawan" item "Pengumuman" for `announcement:read`; "Terbitkan" as a header action with a confirm dialog; no ADR; the advisory lock named without a number, in the reserved range `7_310_xxx` (the plan registers it).

### Legacy review session 2026-12-23 (answered by the user and the orchestrator)

The legacy HRIS documents were read-only input. The approved design is kept: the statuses SCHEDULED and EXPIRED, the audiences by division, Jabatan, location, and employee, the recipient snapshot, and optional required acknowledgement with reminders (user decision 1). Changes, each marked `[changed 2026-12-23]` or `[new 2026-12-23]` in the rule text:

- Limited text format (user, "Gunakan rich text yang format md jangan html"): Markdown subset, never HTML → new BR28; changed BR1, BR26; new AC52, AC53; new AB12; changed Non-goals. Renderer (orchestrator, technical, Q2): an own small renderer in `apps/web/src/lib` with no new dependency and no `dangerouslySetInnerHTML` (FS03). The legacy PRD §14 decision "no HTML, no new dependency" is kept in spirit; only the closed Markdown subset is new.
- Home card (user, Q1 A): new BR29; changed BR20 (the `pending` filter); new AC54; the dependency on the `schedule` pipeline and ADR 0039 (a card slot on `/me/schedule`).
- Limits and reminder hour (user, Q3): three more parameters of the announcement category of Settings, with hard ceilings in the schema → changed BR8, BR22, BR23, BR27, AC42, DD2; new AC55, AC56. The user plans a later revision of the Settings module per built module; this module adds no generic parameter and changes no other Settings row.
- Migration order (orchestrator, Q4 A) and a spare migration number (Q5 A): plan items, see the plan.

Design decisions of `ARC` (solo mode, no rule or example changed; each one adds a detail that the rules left open; the user can reopen any of them):

- DD1: the three employee routes are in `modules/me` with their logic in `platform/announcementread`, as `privacy-notice` does (ADR 0038 on branch `feature/calendar-privacy`). This answers the open item "place of the self-service routes" for this module. No archtest exception and no new ADR.
- DD2: the audience is stored in one table per dimension with real foreign keys, and a stored `all_companies` flag; the recipients and acknowledgements have composite foreign keys that prove "the same announcement" and "the exact hash" (`data.md`). The safety limit of recipients and the cap of listed employees (BR27) are Settings parameters with hard ceilings in their schema (S22) [changed 2026-12-23: were code constants; first values 5,000 and 500 [Menebak], changeable in Settings].
- DD3: the three notification texts are Settings templates, not code (`flow.md` → Notification text; `settings` delta).
- DD4: a scheduled publish that finds no recipient moves back to DRAFT and tells the person who scheduled it (a job has no request to answer with 422). BR8 and AC15 still hold for the publish request.
- DD5: the routes that change data, and the acknowledge route, carry the guard `forbid-act-as`, as the Settings approval routes do (Settings BR37), so an act-as session never writes an announcement in the name of the target. BR17 already refuses the acknowledgement in act-as.
- DD6: two read endpoints serve the forms and add no rule: `GET /audience-count` (a number of matching employees, no names) and `GET /form-config` (the Settings defaults). A new version-level column `ended_at` records when a version stopped to accept acknowledgements (BR12).
- DD7: `settings_versions` stores the Settings versions that the publish read (the display days only when the default was used). The reminder job reads `announcement.reminder_offsets` on each run, because the reader has no read by version id; a later Settings change applies to the reminders that follow (BR22, BR23).

Dependencies on the parallel pipelines (not designed here):
- `feature/calendar-privacy` (`privacy-notice`): the same pattern for the self-service routes (S01 names `modules/me`). This module does not use their shared approval-step package. No shared table.
- `feature/company-access-scope` (user, rbac, activity-log): company filtering of the activity log lines of this module lands there. This module uses `rbac.CompanyScope` as it is.
- `feature/image-webp` (`me`): a conflict risk only if the self-service routes are put in `modules/me`; `ARC` checks the files of that branch when it decides.
- `feature/employee-import` (`employee`): an imported ACTIVE employee is a recipient only of announcements published after its import (BR9). No other dependency.
- `feature/schedule`: builds the minimal mobile-only employee shell as the route group `(employee)` (layout, bottom navigation, landing rule, manifest), under ADR 0039 (`docs/architecture/0039-employee-shell-minimal.md` on `feature/schedule`; ADR 0037 on staging still says that attendance builds the shell). The user decided on 2026-12-23 that the schedule pipeline builds it now. ADR 0039 and the shell are not yet on staging. The frontend part B of `announcement` (the two employee pages, the bottom navigation item, and the landing-page card) starts only after ADR 0039 and the shell are on staging; until then, stop. [changed 2026-12-23] The card needs one more thing from `schedule`: a card slot on its landing page `/me/schedule`, above the schedule content. `schedule` documents the slot in ADR 0039 or in its own `ui.md`; this module provides the card component and mounts it in that slot. Without the slot, the card task stops. The plan states these gates. Backend and contract tracks do not depend on them.
- A later `attendance` job: adds the service worker and its per-session cache rules (#54). This module must not cache announcement answers in a service worker before that design exists.

## Ready

Ready: 2026-12-23, user — the Definition of Ready holds (`feature-discovery` step 7). 27 rules, 46 examples, 0 ASSUMPTION (A1–A9 are user decisions on 2026-12-23), 11 abuse cases.

SA hand-off (2026-12-23, solo mode):
- The module has screens: `SA` still writes the `ui.md` requirements (`feature-design` step 6 part A). PRD row: `ready`, Next `SA`.
- Self-review SA: every BR has an AC; each rejecting rule has a negative AC; the numbers are computed (AC21: 2027-03-01 plus 14 days is 2027-03-15; AC40: due 2027-03-15 with offsets 3 and 1 gives 2027-03-12 and 2027-03-14); coverage C2, C6, C7, C10, and C12 stay Partial by design (key names, states, screens, limits, and terms are fixed in design or by the plan).
- Decided in design: the place of the self-service routes (DD1) and the permission keys (A7). The design also fixes the triggers and constraints (data.md).
- SA executor: claude:sonnet (this session).

## Open questions

- None open for the design. The place of the self-service routes is decided (DD1). The plan fixes the migration numbers, the lock registry row for `7_310_001`, and the exact River call of the notify chunk (`flow.md` → Jobs). The first values of the three new parameters (5,000, 500, hour 8) are [Menebak]; Settings changes them with no code change.
- For `schedule` (not this module): the card slot on `/me/schedule` (BR29). Until `schedule` names it, the card task of the plan stops.
