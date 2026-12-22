# Privacy notice

Status: planned (docs/plans/2026-12-22-calendar-privacy.md)
Owner modules: backend `apps/api/internal/modules/privacynotice/`, contract `packages/contract/openapi/paths/privacy-notice.yaml`, form schemas `packages/shared/src/privacy-notice/`, frontend `apps/web/src/features/privacy-notice/`
Base path: `/api/app/privacy-notice`
Plans: [`2026-12-22-calendar-privacy`](../../plans/2026-12-22-calendar-privacy.md)

## Purpose

Privacy notice keeps the versions of the notice that tells employees how HRIS uses their personal
data. A version goes through a review chain before it is published. An employee acknowledges the exact
published version. Attendance reads one answer from this module: may this employee use normal
attendance now. The emergency attendance path is not part of this module.

## Problem and impact

- Problem: HRIS has no privacy notice and no proof that an employee saw it. Attendance collects a
  selfie and GPS, which is personal data. The law asks the controller to show proof of the consent or
  the legal basis (UU 27/2022; see Practice). Today nothing records which text an employee saw.
- Who has it: HR (owns the notice), IT/Security, Legal/Compliance, the board (review and approve),
  employees (acknowledge), and attendance (needs the answer).
- Outcome: HR drafts a version, the review chain approves it, and it is published. Employees in the
  audience get a message. An employee acknowledges the version before normal attendance. A material
  change needs a new acknowledgement; a minor change does not.
- Success signal: without an acknowledgement of the required version, the reader says "not compliant";
  a minor change does not block; HR cannot acknowledge for an employee; the stored acknowledgement names the
  exact version and its content hash (issue #19 acceptance criteria).
- Non-goals (neighbors only):
  - Attendance itself, the emergency path, and the review of emergency attendance: `attendance` (#23).
    Privacy notice gives the answer; attendance enforces it.
  - Withdrawal of consent, requests for privacy rights, retention and deletion of data: PRD row
    `data-protection` (#63) and open decision OD-022.
  - Naming the owner of the Legal/Compliance function (OD-012). The module needs a holder of the key; it does not name a person.
  - Translation of the notice; the text is Indonesian only.
  - Rich text, attachments, or a PDF of the notice.
  - Announcements with read acknowledgement (PRD `announcement`, #52): a different module and a different flow.
- Affected modules and data: new module `privacy-notice`; `settings` (one reference list kind for change categories,
  two parameters, one workflow process, template keys; data only); `employee` (reads the employee of an
  account and its state); `organization` through `platform/placement` (employee type on a date);
  `platform/notify` and `platform/jobs`; `me`-style self-service routes; `apps/web` (review screens, an
  acknowledgement screen, sidebar entry). Future reader: attendance.

## Codebase findings

Exists:
- An employee has exactly one account and an account belongs to at most one employee
  (`docs/modules/employee/README.md` BR1). Accounts without an employee (system administrators) exist and stay in the User menu (BR1, non-goals).
  The state of the employee is ACTIVE, SUSPENDED, and so on (`employee` BR5).
- Employee type and location come from the effective assignment on a business date
  (`apps/api/internal/platform/placement/effective.go:25`; `organization` BR4, BR26).
- Workflow definitions are Settings data (`docs/modules/settings/data.md:76-78`). The step-running engine is private to
  `modules/settings` and runs only "pending changes" (`docs/modules/settings/README.md` BR14, BR21–BR23); a module cannot
  import it (A02). The catalog registers a process with `AddProcess` (`apps/api/internal/platform/settings/catalog.go:216`)
  and a template with `AddTemplate` (`catalog.go:239`).
- A parameter is registered in the catalog with a JSON schema, scope levels, a sensitive flag, and an
  optional first value (`apps/api/internal/platform/hrsettings/hrsettings.go`; Settings → Catalog entries of other modules).
  A sensitive key gets no first value (Settings BR14).
- `platform/notify` writes in-app notifications and Web Push by chunks (`apps/api/internal/platform/notify/notify.go:17`).
- Act-as: a session where an account works as another. Settings already refuses a maker action in act-as (Settings BR37, `flow.md` → Pending change lifecycle). The act-as flag is in the request user (`apps/api/internal/platform/httpx/middleware/guard.go`).
- Self-service routes without `RequirePerm` exist only in `apps/api/internal/modules/me/` (AGENTS.md → Backend rules, S01, S05).
- The business time zone for dates of jobs and daily reads is `BUSINESS_TIME_ZONE`
  (`apps/api/internal/platform/config/config.go:39`).
- Settings `Reader.Resolve` returns the value and the version id of a parameter on a business date (`apps/api/internal/platform/settings/reader.go`).

Reuse: `platform/settings` (catalog, reader), `platform/placement`, `platform/notify`, `platform/jobs`,
`platform/activity`, `platform/rbac` company scope, `db.InTx`, the shared approval-step package that
`calendar` also needs (Q2; ARC designs it once).

Affected: none of the implemented modules changes behavior. `me` may host the self-service routes (open item for ARC,
A5). Settings gets data only.

Not found:
- No privacy notice, acknowledgement, or consent table, endpoint, or screen (`rg -i "privacy|privasi|consent"` in `apps/` finds only the words in docs).
- No permission key for a notice review.
- Development data: not read (no notice data exists; a worker does not run `psql`). Holders of the proposed review keys: none exist (L552 does not apply yet; see BR5).

Practice (accessed 2026-12-22):
- Practice: Processing personal data needs one legal basis (Pasal 20 UU 27/2022): explicit valid consent, a contract, a legal duty, and other bases. The controller must be able to show the proof of a consent that it asked for. Electronic and written consent have the same force. Source: UU 27/2022, <https://jdih.komdigi.go.id/produk_hukum/view/id/832/t/undangundang%2Bnomor%2B27%2Btahun%2B2022>; Hukumonline, "Persetujuan pemrosesan data pribadi dilakukan melalui persetujuan tertulis atau terekam", <https://www.hukumonline.com/berita/a/persetujuan-pemrosesan-data-pribadi-dilakukan-melalui-persetujuan-tertulis-atau-terekam-lt6565d6fcdac34/> [Likely: secondary summary; the articles were not read in full]. Consequence: the acknowledgement stores the exact version, the hash of its text, the account, and the server time.
- Practice: Whether an employee relation rests on consent or on the contract basis was not confirmed from these sources. The module records an acknowledgement and does not claim to be the legal basis. Legal/Compliance decides the basis (OD-012). [Menebak for the legal effect]
- Practice: Do not rely on a flag set by a client; the server decides compliance from stored rows. Source: OWASP ASVS 5.0 V2 (validate on the server), <https://github.com/OWASP/ASVS/tree/v5.0.0/5.0/en> [Certain]
- Practice: Maker and checker are different people; each state change is atomic. Source: NIST SP 800-53 r5 AC-5, <https://csf.tools/reference/nist-sp-800-53/r5/cm/cm-5/>; CWE-841, <https://cwe.mitre.org/data/definitions/841.html> [Certain]
- Practice: An audit record is never changed. Source: NIST SP 800-53 r5 AU-9, <https://csf.tools/reference/nist-sp-800-53/r5/au/au-3/> [Certain]
- Practice: Untrusted text is output-escaped; plain text avoids stored XSS. Source: OWASP Cross Site Scripting Prevention Cheat Sheet, <https://cheatsheetseries.owasp.org/cheatsheets/Cross_Site_Scripting_Prevention_Cheat_Sheet.html> [Certain]

Overlap decisions (with `settings`, `employee`, `calendar`):

| Concept | Owner | Decision |
|---|---|---|
| Review chain definition (steps, approver key, time limit, escalation) | `settings` workflow process `privacy_notice.publication` | New process, seeded. Step instances in `privacy-notice` (Q2). |
| Change categories, material categories, grace days | `settings` list and parameters | New data; code holds none (BR21). |
| Employee, account link, state | `employee` | Read only. |
| Employee type on a date | `organization` | Read only. |
| Notice versions, review history, acknowledgements | `privacy-notice` | New. These are records, not parameters. |
| Approval-step package | platform (shared with `calendar`) | ARC places it (A08). |
| Whether normal attendance is allowed | `attendance` (later) | Reads the answer of BR15; it adds its own emergency path. |

## Actors and permissions

Keys follow `docs/modules/rbac/README.md` levels (L243). The names are a proposal; `feature-design` confirms them.

| Actor | Can | Permission key | Scope (S05) | Status |
|---|---|---|---|---|
| Notice viewer | Read versions, review history, acknowledgement counts | `privacy-notice:read` (view) | Versions whose audience companies are all in the actor's access list; others 404 | planned |
| Notice author (HR) | Create and edit a draft, submit it, cancel its own draft | `privacy-notice:manage` (manage; depends on `privacy-notice:read`) | Same | planned |
| Security reviewer | Decide the IT/Security step | `privacy-notice:review:security` (manage; depends on read) | Same | planned |
| Legal reviewer | Decide the Legal/Compliance step | `privacy-notice:review:legal` (manage; depends on read) | Same | planned |
| Approver (board) | Decide the approval step | `privacy-notice:approve` (full; depends on read) | Same | planned |
| Master data administrator | Manage the list of change categories | `master-data:manage` (existing) | As Settings | planned |
| Settings maker, checker | Change the workflow version, the parameters | `settings:manage`, `settings:approve` (existing) | As Settings | planned |
| Employee (any active account of an employee) | Read the required notice and acknowledge it | none (self-service; own row only) | Own employee | planned |
| Feature module (code) | Read the compliance status of an employee | none (in-process reader) | n/a | planned |

The workflow names the key of each step, so a deployment can map the steps to other keys. A system position
passes every permission check. Do not use it to show a 403 or a hidden control. HR has no key that acknowledges for an employee.

## Scope

In scope:
- Versions with a draft, a review chain, and publication (BR1–BR7, BR24).
- Audience per version and the material flag (BR8, BR6).
- The compliance reader for attendance, with the grace period (BR9–BR11, BR15).
- The acknowledgement of the exact version by the employee (BR12–BR14).
- Notifications and the escalation of review steps (BR16, BR17).
- Company scope, permission keys, activity log (BR18, BR19).

Out of scope: see Problem and impact → Non-goals.

## Business rules

Terms: "Notice version" is one text with a number. "Published" means the final approval happened. "Material"
means that a new acknowledgement is required. An "audience" is a set of companies and an optional set of employee types.
A "business date" is passed by the caller (as in Settings).

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| BR1 | A notice version holds: a number that is unique and grows by one, a title, a plain-text body, an audience, the selected change categories, a material flag, a status, and, after submit, the SHA-256 hash of its title and body. | Issue #19 (versioned notice); UU 27/2022 proof | DB + service | planned |
| BR2 | The statuses are DRAFT, IN_REVIEW, and PUBLISHED. The only transitions are DRAFT → IN_REVIEW (submit), IN_REVIEW → DRAFT (a reject), and IN_REVIEW → PUBLISHED (the final approval). Title, body, audience, and categories change only in DRAFT. A published version is never edited or unpublished; a new version replaces it. | Issue #19; Q4 | service (atomic conditional update) | planned |
| BR3 | A submit copies the steps of the effective workflow version of the process `privacy_notice.publication` (all companies; no per-company version in this job). The seed has three steps: IT/Security review, Legal/Compliance review, board approval. Each step has an approver key, a time limit, and an escalation target. A later workflow version does not change a version in review. | Issue #19 (review flow); Settings BR22; Q2 | service | planned |
| BR4 | The author of the version cannot decide any of its steps. Each step gets exactly one decision; a second decision is refused. A reject at any step returns the version to DRAFT and stores the reason. | NIST AC-5; CWE-841; Settings BR15, BR17 | service + DB atomic update | planned |
| BR5 | A submit is refused (422 `WORKFLOW_STEP_NO_APPROVER`) when a step has no active account that holds its key within the audience scope. The reply names the step. The module never names a person for a step. | OD-012 (no Legal owner yet); A3 | service | planned |
| BR6 | The material flag is set at submit and stored. A version is material when at least one selected change category is in the Settings parameter `privacy_notice.material_categories`. A version with no earlier published version for any company of its audience is always material. A version needs at least one category. | Issue #19 (criteria from Settings); Q4 | service | planned |
| BR7 | The final approval sets PUBLISHED and the published time in one transaction. The hash of BR1 and the stored steps never change after that. | Issue #19; UU 27/2022 proof | service (`db.InTx`) | planned |
| BR8 | The audience has at least one company, and optionally employee types. Every company of the audience must be in the access list of the actor; otherwise 404. | ADR 0035; S05 | service | planned |
| BR9 | On a business date, the required version of an employee is the published material version whose audience holds the company of the employee and the employee type of its effective assignment on that date, with the latest published time (a tie goes to the higher number). When none exists, nothing is required. An account without an employee is never required. | Issue #19; Q4 | reader | planned |
| BR10 | The required version is the latest published material version (BR9). An employee is compliant when it has an acknowledgement of any version published at or after the required version. So an acknowledgement of a later minor version, including the latest published version, meets a required material version. An acknowledgement of a version published before the required version does not. | Issue #19 ("a minor change does not block") | reader | planned |
| BR11 | The grace period D (days) is the Settings parameter `privacy_notice.ack_grace_days`, seed 0, read on the business date. An employee that has at least one earlier acknowledgement is compliant by that older acknowledgement only while the business date is inside the half-open interval [published date, published date + D days). The interval ends before the date published date + D: with D = 7 and the published date 2027-03-01, the last compliant date is 2027-03-07. With D = 0 the interval is empty, so the employee is not compliant on the day of publication. After the interval, an older acknowledgement does not make the employee compliant; only an acknowledgement of the required version or a later one does. Before the published date the version is not yet published for the reader, so it is not required. An employee with no acknowledgement has no grace. The published date is the local date by `BUSINESS_TIME_ZONE`. | Q5 (user decision 2026-12-22) | reader | planned |
| BR12 | Only the employee of the signed-in account acknowledges, for itself. The request has no employee id. An act-as session is refused (403). No permission key allows an acknowledgement for another employee; HR cannot do it. An account without an employee gets 404. | Issue #19 ("HR must not acknowledge on behalf of an employee"); Settings BR37 | service | planned |
| BR13 | An acknowledgement names the version id and the content hash. A new acknowledgement is accepted only for the current version: the latest published version of the audience of the employee, material or minor. The service first looks for an existing acknowledgement of this employee for the sent version with the same hash; if it exists, the service returns it (200) even when the version is no longer the latest, because a retry is idempotent (BR14). Otherwise an older version, or a hash that does not match, answers 409 `VERSION_NOT_CURRENT`, and the body names the current version. | Issue #19 ("the exact version"); UU 27/2022 proof | service | planned |
| BR14 | An acknowledgement row holds: employee, version, content hash, account, and server time. It is unique per employee and version. A repeat returns the existing row and creates no second one; this check runs before the not-current check of BR13. No endpoint changes or deletes a row. | Issue #19; NIST AU-9 | DB unique + trigger | planned |
| BR15 | The reader `Status(employee, business date)` returns: required (yes or no), the required version id, and compliant. It is an in-process platform reader; attendance calls it. When no version is published it returns required = no. Privacy notice does not decide the emergency path. | Issue #19 ("emergency path stays available"); A08 | reader | planned |
| BR16 | A publish notifies the accounts of the employees in the audience once, with a link to the acknowledgement screen. The job runs in chunks. A notification failure does not roll back the publish. | Issue #19; Q5 | River job + `platform/notify` | planned |
| BR17 | A submit and each step decision notify the holders of the next step. A reject and the publish notify the author. When a step passes its time limit, a River job notifies the escalation target once. The text comes from the effective notification templates. | Settings BR23, BR25 | service + River job | planned |
| BR18 | A read of a version needs `privacy-notice:read`; a write needs `privacy-notice:manage`; a step needs its workflow key. A version whose audience has a company outside the access list answers 404 and a list leaves it out. | ADR 0035; S01, S05 | service | planned |
| BR19 | Every mutation writes one activity log line in the same transaction. An acknowledgement line holds the employee number and the version number only, never the text. | S02; employee BR17 | service | planned |
| BR20 | The body is plain text of at most 20,000 characters and the title at most 200. The web output is escaped; no HTML is stored or rendered. | OWASP XSS cheat sheet; [Guessing] for the limits | service + web | planned |
| BR21 | The change categories (list), the material categories (parameter), the grace days (parameter), the workflow process, and the template keys are Settings data. The code holds no category, no approver, and no day count. The fixed values are the status enum and the rules above. | Issue #19 AC; user decision "no hardcode" | catalog seed + archtest | planned |
| BR22 | The review history is append-only: each step decision stores step, actor, decision, reason, and time. No endpoint changes or deletes it. | NIST AU-9 | contract + trigger | planned |
| BR23 | A submit takes an idempotency key. The same key and body make one transition. | S11 | DB unique | planned |

## Acceptance criteria

| ID | Rule | Given / when / then | Screen | Covered by |
|---|---|---|---|---|
| AC1 | BR1, BR2 | Given a DRAFT version, when HR edits its body, then it is saved; given IN_REVIEW or PUBLISHED, when HR edits it, then 409. | `/privacy-notice/[id]` | test |
| AC2 | BR2, BR3 | Given the workflow version has 3 steps, when HR submits a DRAFT, then the version is IN_REVIEW with 3 waiting steps. | `/privacy-notice/[id]` | test |
| AC3 | BR4 | Given the Legal step rejects with a reason, when the version is read, then it is DRAFT, the reason is stored, HR can edit it, and a new submit starts at step 1. | `/privacy-notice/[id]` | test |
| AC4 | BR4 | Given the author also holds the key of step 1, when it decides step 1, then 403 and the step stays waiting. | - | test |
| AC5 | BR4 | Given two accounts approve and reject the same step in parallel, when both run, then one wins and the other answers 409. | - | concurrency test |
| AC6 | BR5 | Given no active account holds `privacy-notice:review:legal`, when HR submits, then 422 `WORKFLOW_STEP_NO_APPROVER` that names the Legal step, and the version stays DRAFT. | `/privacy-notice/[id]` | test |
| AC7 | BR6 | Given the material categories are `NEW_PURPOSE` and `NEW_RECIPIENT`, and an earlier published version exists, when a version with category `WORDING_ONLY` is submitted, then it is not material; with `NEW_PURPOSE` it is material. | - | test |
| AC8 | BR6 | Given no published version exists for the company, when a version with only `WORDING_ONLY` is submitted, then it is material. | - | test |
| AC9 | BR6 | Given a DRAFT with no category, when HR submits, then 422. | - | test |
| AC10 | BR7 | Given the last step approves, when the version is read, then it is PUBLISHED with the published time and the stored hash; an edit answers 409. | - | test |
| AC11 | BR8, BR18 | Given an actor whose access list lacks company B, when it creates a version with company B, or reads a version of company B, then 404. | - | test |
| AC12 | BR9 | Given version 4 is material for company A and employee type "Tetap", when an employee of company A with type "Kontrak" is checked, then nothing is required. | - | test |
| AC13 | BR9 | Given an account of a system administrator with no employee, when the reader asks, then required = no. | - | test |
| AC14 | BR10 | Given an employee acknowledged version 2 (material), and version 3 (minor) is published later, when the reader asks, then compliant (issue #19: "a minor change does not block"). | - | test |
| AC15 | BR10, BR11 | Given an employee acknowledged version 2, version 4 (material) is published, and D = 0, when the reader asks on the day of publish, then compliant = no and the required version is 4. | - | test |
| AC16 | BR11 | Given D = 7, version 4 is published on 2027-03-01, and the employee acknowledged version 2, when the reader asks on 2027-03-07, then compliant; on 2027-03-08, then not compliant. | - | test |
| AC17 | BR11 | Given D = 7 and an employee with no acknowledgement at all (new hire), when version 4 is required, then not compliant on the first day. | - | test |
| AC18 | BR12 | Given HR holds `privacy-notice:manage`, when it sends an acknowledgement with the id of another employee, then no such input exists (422 for an unknown field) and no row is created. | `/me/privacy-notice` | test |
| AC19 | BR12 | Given an act-as session of an account with an employee, when it acknowledges, then 403 and no row. | `/me/privacy-notice` | test |
| AC20 | BR12 | Given an account without an employee, when it acknowledges, then 404. | `/me/privacy-notice` | test |
| AC21 | BR13 | Given the current version is 4 and the employee never acknowledged version 3, when it acknowledges version 3, then 409 `VERSION_NOT_CURRENT` and the body names version 4. | `/me/privacy-notice` | test |
| AC22 | BR13 | Given the right version id and a wrong hash, when the employee acknowledges, then 409. | - | test |
| AC23 | BR14 | Given an acknowledgement exists, when the employee sends it again, then the same row returns and the row count stays 1. | `/me/privacy-notice` | test |
| AC24 | BR14 | Given an acknowledgement row, when any update or delete is tried, then refused. | - | DB test |
| AC25 | BR15 | Given no version is published, when the reader asks, then required = no. | - | test |
| AC26 | BR15 | Given version 4 is required and not acknowledged, when attendance asks, then compliant = no with version id 4 (the refusal of normal attendance is tested in the `attendance` job). | - | test |
| AC27 | BR16 | Given a publish with 340 employees in the audience, when the job runs, then each account gets one notification; a rerun sends no second one. | - | job test |
| AC28 | BR17 | Given a submit, when it commits, then the holders of step 1 get one notification; a reject notifies the author; an unanswered step past its limit notifies the escalation target once. | - | test + job test |
| AC29 | BR18 | Given an actor with `privacy-notice:read` only, when it submits a draft, then 403. | - | test |
| AC30 | BR19 | Given an acknowledgement, when it commits, then one log line holds the employee number and version number, and no text. | - | test |
| AC31 | BR20 | Given a body with `<script>alert(1)</script>`, when the screen shows it, then the text is escaped; a body of 20,001 characters answers 422. | `/privacy-notice/[id]` | test |
| AC32 | BR21 | Given an empty database after the catalog sync, when the code is searched for category names and day counts, then none are found; the list, parameters, and workflow come from seed data. | - | archtest + test |
| AC33 | BR22 | Given a step decision, when the history is read, then the row exists; no endpoint updates or deletes it. | - | test |
| AC34 | BR23 | Given two submits with the same idempotency key, when both run, then one transition happens. | - | test |
| AC35 | BR13, BR14 | Given the employee acknowledged version 4 and version 5 (minor) was published later, when the employee sends the acknowledgement of version 4 again with the right hash, then 200 and the existing row, no new row, and no 409. | `/me/privacy-notice` | test |
| AC36 | BR13 | Given version 5 is the latest published version and the employee has no acknowledgement of version 3, when it acknowledges version 3, then 409 `VERSION_NOT_CURRENT` naming version 5; given the right id of version 4 with a wrong hash and an existing row of version 4, then 409. | `/me/privacy-notice` | test |
| AC37 | BR10, BR13 | Given version 4 is material and required, version 5 (minor) is the latest published version, and the employee acknowledged version 2, when the employee reads the page, then `required_version_id` is 4 and the version to read is 5; when it acknowledges version 5, then 201 and the reader answers compliant. | `/me/privacy-notice` | test |
| AC38 | BR11 | Given D = 7 and version 4 (material) published on 2027-03-01, and the employee acknowledged version 2, when the reader asks on 2027-02-28, then version 4 is not yet required; on 2027-03-01 and on 2027-03-07, then compliant; on 2027-03-08 and later (for example 2027-03-20), then not compliant, although version 2 exists. | - | test |
| AC39 | BR11 | Given D = 0, version 4 published on 2027-03-01, and the employee acknowledged version 2, when the reader asks on 2027-03-01, then not compliant (the interval is empty); after the employee acknowledges version 4, then compliant. | - | test |
| AC40 | BR10, BR11 | Given D = 7, the grace has ended, and the employee acknowledged version 4 on 2027-03-10, when the reader asks on 2027-03-11, then compliant. | - | test |

QA scope: report needed: black box AC1–AC40, white box BR1–BR23. `feature-plan` copies this line into `Execution Context`.

## Abuse cases

Required: the module touches personal-data consent, permissions, and scoped data.

| ID | Case | Attack | Expected result | Rule | Test | Status |
|---|---|---|---|---|---|---|
| AB1 | Acknowledge on behalf | HR, or any actor, sends an acknowledgement for another employee (id in body or path) | No such input; 422 or 404; no row | S01, BR12 | AC18 | planned |
| AB2 | Act-as acknowledge | A holder of an act-as grant acknowledges as the target | 403; no row | BR12 | AC19 | planned |
| AB3 | Stale or forged version | Client sends an old version id or a changed hash | 409 `VERSION_NOT_CURRENT` | BR13 | AC21, AC22 | planned |
| AB4 | Cross-scope read | Actor outside a company of the audience asks for a version | 404 | S09, BR18 | AC11 | planned |
| AB5 | Self-approval | Author decides its own step | 403 | BR4 | AC4 | planned |
| AB6 | Double decision | Two approvers decide one step in parallel | One effect, the other 409 | D12–D14 | AC5 | planned |
| AB7 | Edit after publish | A client edits the text of a published version | 409; hash unchanged | BR2, BR7 | AC1, AC10 | planned |
| AB8 | Stored XSS | A body with HTML or a script | Escaped on output | BR20 | AC31 | planned |
| AB9 | Replay of ack | The same acknowledgement sent twice or in parallel | One row | BR14, D14 | AC23 | planned |

## Coverage

| # | Category | Status | Source |
|---|---|---|---|
| C1 | Problem and outcome | Clear | `Problem and impact`; issue #19 |
| C2 | Actors, permissions, scope | Clear | `Actors and permissions`; ADR 0035. Key names are a proposal (A5) |
| C3 | Scope and non-goals | Clear | `Scope` |
| C4 | Rules and examples | Clear | BR1–BR23, AC1–AC40 |
| C5 | Data, lifecycle, delete strategy | Clear | BR1, BR14, BR22 (nothing is deleted); retention is A4 |
| C6 | States and transitions | Clear | BR2 (version), BR4 (step) |
| C7 | UX flow and list mode | Partial | Screens go to `ui.md` in `feature-design`; list mode per screen is asked in design |
| C8 | Edge, failure, abuse cases | Clear | AB1–AB9; grace edge AC16 |
| C9 | Integrations and background work | Clear | BR16, BR17 (River, notify). No external system |
| C10 | Non-functional, privacy, compliance | Partial | The text is public inside the deployment; the acknowledgement is personal data of low class. The legal basis is Legal's decision (Practice, OD-012). Final retention is OD-011 (A4) |
| C11 | Impact on modules and contract | Clear | `Codebase findings` → Affected |
| C12 | Terminology | Partial | New terms go to `docs/product-context.md` in a plan task |
| C13 | Completion signal | Clear | AC1–AC40 |

## Clarifications

### Session 2026-12-22

Round 1 was answered by the user on 2026-12-22: option 1 for Q2, Q4, and Q5. Round 2 (Ready stop, the same day): the user answered "ya" and confirmed the other defaults as decisions. Rows A1–A8 are user decisions, no longer ASSUMPTION.

- Q2 (approval engine) → A: the step definitions stay in Settings workflow (process `privacy_notice.publication`); the step instances are in `privacy-notice`, run by the platform package that `calendar` also uses. (user decision 2026-12-22; source: `docs/modules/settings/data.md:76-78`, A02, A08)
- Q4 (who decides "material") → A: the author selects categories from a Settings list; a Settings parameter names the material categories; a version with one material category is material. The seed categories are `NEW_DATA_CATEGORY`, `NEW_PURPOSE`, `NEW_RECIPIENT`, `LONGER_RETENTION`, `NEW_COLLECTION_METHOD`, `WORDING_ONLY`, `CONTACT_UPDATE`; the first five are material. (user decision 2026-12-22; the seed category names are [Guessing])
- Q5 (grace period) → A: parameter `privacy_notice.ack_grace_days`, seed 0, range 0 to 90 [Guessing], so the first behavior is the one of issue #19 (block at once). An employee with no acknowledgement has no grace. (user decision 2026-12-22; the range 0 to 90 is [Guessing])
- Decision A1 (user decision 2026-12-22, round 2): the audience is the set of companies and optional employee types chosen by the author; the default in the form is every ACTIVE employee of the chosen companies. → BR8.
- Decision A2 (user decision 2026-12-22, round 2): the notice text is plain text, Indonesian only, at most 20,000 characters. [Guessing for the limit] → BR20.
- Decision A3 (user decision 2026-12-22, round 2): a submit is refused while a step has no holder, to show OD-012 at once instead of a version that waits for ever. [Guessing] → BR5.
- Decision A4 (user decision 2026-12-22, round 2): acknowledgement rows and versions are kept with no deletion job. Final retention is OD-011 and the data-protection row. → no cleanup job.
- Decision A5 (user decision 2026-12-22, round 2): the permission keys are a proposal; the self-service routes live in `me` or get an archtest exception (S01 names `modules/me` only). ARC decides in design.
- Decision A6 (user decision 2026-12-22, round 2): when no version is published, nothing is required (reader answers required = no). Otherwise a new deployment would block all attendance. [Guessing] → BR15.
- Decision A7 (user decision 2026-12-22, round 2): one workflow version for all companies; a per-company workflow version is not used for notices. → BR3.
- Decision A8 (user decision 2026-12-22, round 2): the published date for the grace period uses `BUSINESS_TIME_ZONE`, not the time zone of the location. → BR11.

### Design session 2026-12-22

- Design round 1 (user, 2026-12-22, option 1 for all four): list modes are paged (version list 20); the acknowledgement lives at `/me/privacy-notice` with its logic in `platform/privacynotice`, S01 unchanged. This closes Decision A5: routes `GET /api/app/me/privacy-notice` and `POST /api/app/me/privacy-notice/acknowledgements` sit in `modules/me`.
- User decision 2026-12-23 (mobile scope): every employee-facing page is in the employee shell and is mobile only. The acknowledgement page `Pemberitahuan Privasi` (`/me/privacy-notice`) moves there: one column, no desktop layout. The schedule pipeline owns the shell (ADR 0037 amendment, layout, landing rule, web app manifest); the frontend task of this page depends on the shell being on `staging`. The API and the BR/AC rows do not change.
- ARC decisions (ADR 0038): step instances stay in `privacy_notice_steps`; the shared package is `platform/approval`; the readers are `platform/privacynotice` and `platform/calendar`.
- Design decision: `version_no` is assigned at the first submit by a counter row. A draft shows "Draf". Reason: BR1 says the number grows by one, and a deleted draft must leave no gap. A never-submitted draft can be deleted. No BR or AC changes.
- Design decision: the approve and reject routes use `RequireAnyPerm(review:security, review:legal, approve)` and the service checks the key of the current step. The author gets 403 `SELF_APPROVAL` (AC4).
- Design decision: the first value of `privacy_notice.material_categories` makes it a non-sensitive parameter; Settings BR14 forbids a first value on a sensitive key. ARC confirms in the plan.
- Open for the plan: the migration numbers, the lock namespace numbers, and the review-step time limit of 72 hours [Guessing].

## SOP decisions

| Rule | Decision |
|---|---|
| D10, FD04 | The version list is paged, 20 rows. Steps and history are full lists. |
| D11 | No soft-delete flag. Only a never-submitted draft is deleted. Published versions, decisions, and acknowledgements are never deleted. |
| D12–D14 | Step decision, edit, and submit use conditional updates. Acknowledge uses `ON CONFLICT DO NOTHING`. |
| J01, J02 | The API inserts jobs only. The publish fan-out and the escalation run in `cmd/worker`. A job that must commit with its data uses `InsertTx`. |
| S01, S05 | Admin routes chain the four layers. The two self-service routes are in `modules/me`, own employee only. |
| S02 | Every mutation writes a log line. An acknowledgement line holds the employee number and the version number only. |
| S11 | Submit has `idempotency_key` and `request_hash`. |
| S15 | The acknowledgement route uses the default rate limit. |
| H06 | The body is plain text, escaped on output, and never logged. |

Dependencies on the parallel pipelines (not designed here):
- `feature/company-access-scope` (user, rbac, activity-log): activity log lines hold the employee number and the version number only (BR19). Company filtering of log rows lands there.
- `feature/employee-import` (employee): an imported employee has no acknowledgement and so is required at once (BR11, AC17). The reader needs no import change. No other dependency.
- Module `calendar` of this branch: shares the approval-step package (Q2).
- `attendance` (later pipeline): reads BR15 and refuses normal attendance; it keeps the emergency path.

## Ready

Ready: 2026-12-22, user — the Definition of Ready holds (`feature-discovery` step 7). 23 rules, 34 examples, 0 ASSUMPTION (A1–A8 are user decisions), 9 abuse cases.

SA hand-off (2026-12-22, solo mode):
- The module has screens: `SA` still writes the `ui.md` requirements (`feature-design` step 6 part A). PRD row: `ready`, Next `SA`.
- Self-review SA: every BR has an AC; each rejecting rule has a negative AC; the grace example is computed (AC16: published 2027-03-01, D = 7, compliant on 2027-03-07, not compliant on 2027-03-08); coverage C7, C10, and C12 stay Partial by design (screens, retention, and terms are written in design or by the business).
- Open items for `ARC`: the shared approval-step package (one design with `calendar`); the place of the self-service routes (Decision A5); the permission key names and levels; the trigger or constraint that keeps acknowledgement rows append-only (BR14).
- SA executor: claude:sonnet (this session).

## Open questions

- None blocks the plan. The place of the self-service routes is decided (`modules/me`, design round 1).
- The owner of Legal/Compliance (OD-012) — owner: the board (business), blocks: production publish, not the design.
