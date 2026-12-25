# Settings

Status: implemented (`docs/plans/2026-12-22-settings.md`)
Owner modules: backend `apps/api/internal/modules/settings/`, contract `packages/contract/openapi/paths/settings.yaml`, form schemas `packages/shared/src/settings/`, frontend `apps/web/src/features/settings/`
Base path: `/api/app/settings`
Plans: [2026-12-22-settings](../../plans/2026-12-22-settings.md)

## Purpose

Settings is the one place where an administrator sets the business parameters of HRIS. Feature
modules read their parameters from it instead of from constants in code. A parameter value has
an effective date, so a change applies from a known day and old records keep the value they used.
Settings also holds the master data of the organization structure (companies, locations, employee
types), the approval workflows, and the message templates.

## Problem and impact

- Problem: HRIS keeps business values as constants in Go code. A change needs a developer, a
  release, and a deploy. The code has no history of when a value changed or who changed it.
- Who has it: the HR and system administrators of a deployment that holds several companies.
  They must adapt HRIS to the policy of each company and to new regulation. The developers must
  not hard-code business values (user decision, 2026-12-22).
- Outcome: an administrator proposes a new parameter value for a scope, with an effective date and
  a reason. The value applies from that date, after the approval that its parameter needs. Feature
  code reads the value and the version id that apply on a business date for a scope.
- Success signal: a feature module reads a parameter through the reader. An administrator changes
  the value in the UI without a deploy. A record made before the change keeps its old version id
  (user decision "no hardcode", 2026-12-22; issue #11 acceptance criteria).
- Non-goals:
  - Authentication values (login limits, sessions, act-as) stay as built. A per-deployment change
    goes to the process environment (Q16).
  - Audit retention stays in code (Q23).
  - Infrastructure configuration (database URL, credentials, ports, token keys, worker retries,
    upload limits, job schedules) stays in the process environment
    (`apps/api/internal/platform/config/config.go:16`; The Twelve-Factor App, Config).
  - Company filtering in `user`, `rbac`, and `activity-log` is a separate job (Q24).
  - Location groups, geofences, contracts, and the Employee record are other PRD rows (Q6).
  - MFA. Step-up is a password entry until the MFA row is built (Q7).
  - Feature flags.
  - A category view of the parameters (for example Kehadiran & Jam Kerja, Cuti, Lembur, Penggajian). It is built with the first feature module that registers real parameters (PRD row "Settings category view"; Clarifications U1).
- Affected modules and data: new module `settings`; `rbac` (new permission keys, the account
  company access list, the replaced key `system:settings:manage`); `me` notifications (first
  producer); `apps/web` route `/system-settings` and its sidebar entry. Future readers: attendance,
  leave, overtime, payroll, lifecycle (PRD rows with status `idea`).

## Codebase findings

Exists:
- Permission `system:settings:manage`, level `full`, no dependencies (`packages/contract/permissions.yaml:6`).
- Route `/system-settings` with a permission guard and a `ComingSoon` page
  (`apps/web/src/app/(application)/system-settings.tsx:6-14` (replaced by `apps/web/src/app/(application)/system-settings/route.tsx` and `index.tsx` in `cf82d21e`; the `ComingSoon` page ended there)), a sidebar entry "Pengaturan System"
  (`apps/web/src/components/layout/sidebar.config.ts:75-81`), and a route guard test
  (`apps/web/src/test/system-settings/routes.test.ts`).
- Route `/settings` is the RBAC screen "Struktur Organisasi", not business settings
  (`apps/web/src/components/layout/sidebar.config.ts:69-74`). Two similar names exist; `ui.md` sets the screen names.
- Scope entities that exist now: `divisions` (tree through `parent_id`) and `positions` (with `rank`)
  (`apps/api/migrations/00001_hris_init.sql:16-39`). Work locations, employee types, and employees do not
  exist (PRD rows "Work locations…" and "Employee record…" are `idea`).
- Business and policy values in code today:
  - Login limits `loginAttemptMax = 10`, `loginIPAttemptMax = 30`, window 900 s (`apps/api/internal/modules/auth/service.go:29-32`).
  - Activity log retention `RetentionDays = 365` (`apps/api/internal/modules/activitylog/schema.go:20`).
  - Fixed time zone WIB for the cleanup schedule and log text (`apps/api/internal/modules/activitylog/jobs.go:111`, `apps/api/internal/modules/me/actas.go:34-38`).
  - Act-as session maximum 60 minutes (`apps/api/internal/platform/rbac/actas.go:20`).
  - Upload size limits for photo and signature (`apps/api/internal/modules/me/profile.go:25-27`, `apps/api/internal/modules/me/signature.go:21-23`).
- Audit: `activity.Writer` writes one text row per mutation (`Log`, `LogTx`, `LogAsTx`;
  `apps/api/internal/platform/activity/activity.go:96-146`). It has no old value, new value, or approver field.

Reuse:
- `db.InTx`, `activity.Writer.LogTx`, `httpx` errors and `WriteSuccess`, `middleware.RequirePerm`,
  `platform/redis` for a cache, River (`platform/jobs`) for a job at a version boundary.
- Frontend: `components/ui/` (form, table, dialog), `lib/api.server.ts`, `<Can>`.

Constraints:
- A module never imports another module, and `platform/` never imports `modules/` (A02–A04, A08;
  `apps/api/internal/archtest/archtest.go:37`). A reader that other modules call cannot live in
  `modules/settings`. ARC decides its place in design.

Not found:
- No settings, parameter, or version table in `apps/api/migrations/`.
- No settings endpoint in `packages/contract/openapi/paths/`.
- No approval (maker–checker) primitive in `apps/api/internal/platform/`.
- No deployment time zone setting; the code uses a fixed WIB offset.
- Development data: not read (no settings table exists).

Practice (accessed 2026-12-22):
- Practice: A date-effective object is a set of rows with a start and an end date; an update adds a row and closes the previous one the day before. Source: Oracle HCM, Date Effectivity, <https://docs.oracle.com/en/cloud/saas/human-resources/faiam/date-effectivity.html> [Certain]
- Practice: A correction (change a row, no new history) differs from an update (new row); SAP SuccessFactors audits them as COR and EDU. Source: Oracle, Date Effective Correction, <https://docs.oracle.com/en/cloud/saas/human-resources/farws/Date_Effective_Correction.html>; SAP KBA 2669167, <https://userapps.support.sap.com/sap/support/knowledge/en/2669167> [Certain]
- Practice: Keep an effective date (when a change applies) and an entry date (when it was recorded); read "as of" a date. Source: Workday Admin Guide, <https://doc.workday.com/admin-guide/en-us/reporting-and-analytics/custom-reports-and-analytics/set-up-reports/dan1370796621462.html> [Certain]
- Practice: Resolve a scoped value in a fixed order from the most specific level to the least specific, and stop at the first hit. Source: Oracle, How an Individual's Schedule Is Identified, <https://docs.oracle.com/en/cloud/saas/human-resources/faiam/how-an-individual-s-schedule-is-identified.html> [Certain]
- Practice: Avoid bitemporal tables: forbid retroactive change, or store the input with each action. Source: Fowler, Bitemporal History, <https://martinfowler.com/articles/bitemporal-history.html> [Certain]
- Practice: Reject overlapping periods per key with `EXCLUDE USING GIST` and `btree_gist` on a `daterange` `[from, to)`; `WITHOUT OVERLAPS` needs PostgreSQL 18. Source: PostgreSQL 14 Range Types, <https://www.postgresql.org/docs/14/rangetypes.html>; PostgreSQL 18 release, <https://www.postgresql.org/about/news/postgresql-18-released-3142/> [Certain]
- Practice: Define which changes need approval, and enforce dual authorization for named changes. Source: NIST SP 800-53 r5 CM-3, CM-5(4), AC-5, <https://csf.tools/reference/nist-sp-800-53/r5/cm/cm-5/> [Certain]
- Practice: Audit records hold what, when, where, source, outcome, and identity, and are protected from change. Source: NIST SP 800-53 r5 AU-3, AU-9, <https://csf.tools/reference/nist-sp-800-53/r5/au/au-3/>; OWASP Logging Cheat Sheet, <https://cheatsheetseries.owasp.org/cheatsheets/Logging_Cheat_Sheet.html> [Certain]
- Practice: Validate on the server; use multi-user approval for high-value flows and extra authentication for highly sensitive operations. Source: OWASP ASVS 5.0.0, 2.2.2, 2.3.5, 7.5.3, <https://github.com/OWASP/ASVS/tree/v5.0.0/5.0/en> [Certain]
- Practice: Validate structured values with JSON Schema 2020-12 keywords (`minimum`, `maximum`, `enum`); `format` is not an assertion by default. Source: JSON Schema Validation 2020-12, <https://json-schema.org/draft/2020-12/json-schema-validation> [Certain]
- Practice: Keep infrastructure configuration in the environment; a feature flag is a different concept from a business value. Source: The Twelve-Factor App, Config, <https://12factor.net/config>; OpenFeature Glossary, <https://openfeature.dev/specification/glossary> [Certain]
- Practice: `NOTIFY` arrives only after commit, and Redis Pub/Sub is at-most-once; pair them with a revision check and a TTL. Source: PostgreSQL NOTIFY, <https://www.postgresql.org/docs/current/sql-notify.html>; Redis Pub/Sub, <https://redis.io/docs/latest/develop/pubsub/> [Certain]
- Practice: Indonesian working time, overtime, minimum wage, PPh 21 TER, and BPJS rates and caps change by regulation and by date. Source: PP 35/2021, <https://peraturan.bpk.go.id/Details/161904/pp-no-35-tahun-2021>; PMK 168/2023, <https://peraturan.bpk.go.id/Details/286951/pmk-no-168-tahun-2023>; PP 51/2023, <https://peraturan.bpk.go.id/Details/270269/pp-no-51-tahun-2023> [Certain]
- Practice: An approval bypass (CWE-841) and two approvers in a race are the main abuse cases; make each state change atomic. Source: CWE-841, <https://cwe.mitre.org/data/definitions/841.html>; PortSwigger, Race conditions, <https://portswigger.net/web-security/race-conditions> [Certain]

Full research notes: `/tmp/settings-module/research.md` (session scratch).

## Actors and permissions

| Actor | Can | Permission key | Scope (S05) | Status |
|---|---|---|---|---|
| Settings viewer | Read the catalog, values, versions, change history, workflows, templates | `settings:read` (view) | Companies in the actor's access list; global values are readable by every holder | implemented |
| Settings maker | Propose a value version, a workflow version, or a template version; correct or cancel a future version | `settings:manage` (manage; depends on `settings:read`) | Scopes inside the actor's companies; global scope needs the all-companies key (BR27) | implemented |
| Settings checker | Approve or reject a pending change of another maker | `settings:approve` (full; depends on `settings:read`) | Same as the maker | implemented |
| Master data administrator | Create, edit, deactivate companies, locations, employee types, and list items | `master-data:manage` (full) | Companies in the actor's access list; a new company needs the all-companies key | implemented |
| Group administrator | Access every company, also companies created later | `company:access:all` (full; Q10, D1) | Every company | implemented |
| Account administrator | Set the company access list of an account | `system:account:assign` (existing, full) | Every account | implemented |
| Any active account | Read reference data through `/lookups` (id, code, name, active) | none | Companies in its access list and their locations; employee types: all (Q29) | implemented |
| Feature module (code) | Read a value and its version id for a scope and a business date | none (in-process reader) | n/a | implemented |

A system position passes every permission check. Do not use it to show a 403 or a hidden
control. `system:settings:manage` is removed. A Jabatan that held it gets `settings:read` and
`settings:manage` (Q27).

## Vocabulary

`docs/product-context.md` → Domain Vocabulary holds these terms (T30).

| Term | Meaning |
|---|---|
| Company | A legal entity inside one deployment. A level of the organization structure, not a tenant |
| Company access list | The companies whose data an account may read and change |
| Location | A place of work (office, store, or plant) of one company, with a location type and an IANA time zone |
| Employee type | A reference list item that classifies employees (for example permanent, contract) |
| Parameter | A business value that feature code reads by key, defined in the catalog |
| Catalog | The list of parameters: key, owner module, value type, unit, limits, sensitive flag, allowed scope levels |
| Scope | The level and the target where a value applies: global, company, location, division, position, employee type, or employee |
| Version | One value of a parameter at one scope for a period `[effective from, effective to)` |
| Business date | The local date of a transaction that the caller passes to the reader |
| Pending change | A proposed version of a sensitive parameter, workflow, or template that waits for approval |
| Maker, checker | The actor who proposes a change, and the other actor who approves or rejects it |
| Workflow | A versioned list of approval steps with an approver rule, a condition, a time limit, and an escalation target |
| Template | A versioned text of one kind (first kind: notification text) with named placeholders |
| Reference list | A generic list kind that a module registers; its items have a code, a name, an active flag, and an order |

## Scope

In scope:
- Company access: an access list per account and an all-companies key, used by Settings, master
  data, and `/lookups` (Q5, Q9, Q10, Q24, Q29). An ADR records this model first (S09).
- Master data: companies; locations with a location type and a time zone; employee types; one
  generic reference list mechanism (Q6, Q17).
- Parameter catalog from seeds or migrations; typed values with server-side validation (Q20).
- Scoped values at seven levels with effective-dated versions and a reader for feature modules
  (Q3, Q8, Q12, Q26).
- Maker–checker for sensitive parameters with a password entry by the checker (Q4, Q7, Q22).
- A generic approval workflow engine; first consumer: approval of pending changes (Q13, Q28).
- Templates with versions; first kind: notification text; first notifications: approval messages (Q14).
- Change history, append-only (issue #11).
- Impact preview (Q19, Q25).
- A cache with invalidation (issue #11).
- An archtest that checks the parameter keys that modules read (Q15).
- The Settings screens under `/system-settings` with infinite lists (Q18).

Out of scope: see `Problem and impact` → Non-goals.

## Business rules

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| BR1 | Each catalog entry has a key, an owner module, a value type, a unit, limits, a sensitive flag, and the allowed scope levels. | Issue #11; Q20 | DB constraint | implemented |
| BR2 | Only a seed or a migration adds or changes a catalog entry. The API has no endpoint that writes the catalog. | Q20 | contract | implemented |
| BR3 | The server refuses a value that does not match the value type of its parameter, or that is outside its limits. | Issue #11; OWASP ASVS 2.2.2; JSON Schema 2020-12 | service | implemented |
| BR4 | The server refuses a value for a scope level that the catalog entry does not allow. | Q3; BR1 | service | implemented |
| BR5 | The reader resolves a value from the most specific level to the least specific: employee, employee type, position, division, location, company, global. It stops at the first level that has a version covering the business date. | Issue #11 order; Oracle schedule resolution | reader | implemented |
| BR6 | At the division level, a division without its own version uses the version of its nearest ancestor division. | Q26; `apps/api/internal/platform/rbac/actas.go:200` | reader | implemented |
| BR7 | The reader returns the value and the id of the version that it used. When no level has a covering version, it returns an error and never a value from code. | Issue #11; user "no hardcode" | reader | implemented |
| BR8 | The versions of one parameter at one scope never overlap. A version covers the half-open period `[effective from, effective to)`. | Issue #11; PostgreSQL range types | DB constraint | implemented |
| BR9 | A new version starts on a date that has not begun at any active location, by the time zone of each location. | Q8; Q12 | service | implemented |
| BR10 | When a new version starts after an open-ended version at the same scope, the open-ended version ends on the start date of the new version. | Oracle Date Effectivity | service (one transaction) | implemented |
| BR11 | A version whose start date has begun at any active location is never changed or deleted. A correction is a new version. | Q8; Fowler, Bitemporal History | service | implemented |
| BR12 | A future version can be corrected or cancelled before its start date begins. A cancel gives the previous version back its earlier end date. | Q8; Oracle Date Effective Correction | service | implemented |
| BR13 | A change to a parameter without the sensitive flag applies on submit and writes a change history row. | Q4 | service | implemented |
| BR14 | A change to a sensitive parameter, to a workflow, or to a template is a pending change. It has no effect until a checker approves it. | Q4; Q28 | service | implemented |
| BR15 | The maker of a pending change cannot approve or reject it. | Issue #11; NIST SP 800-53 AC-5 | service | implemented |
| BR16 | A checker enters the password again before an approval. A wrong password refuses the approval. | Q7; Q22; OWASP ASVS 7.5.3; 401 as in `apps/api/internal/modules/me/profile.go:166-167` | service | implemented |
| BR17 | One pending change gets exactly one final decision. A second decision is refused. | PortSwigger, Race conditions | DB (atomic update) | implemented |
| BR18 | Approval of a pending change whose start date has already begun at any active location is refused, and the change becomes expired. | BR9 | service | implemented |
| BR19 | Every change writes a change history row: target, scope, old value, new value, period, reason, maker, checker, and times. The reason is required. | Issue #11; NIST AU-3 | service | implemented |
| BR20 | No endpoint changes or deletes a change history row. | NIST AU-9; OWASP ASVS 16.4.2 | contract | implemented |
| BR21 | A workflow version lists ordered steps. Each step has an approver rule (a permission key inside the company scope), an optional condition, a time limit, and an escalation target. | Issue #11; Q13 | service | implemented |
| BR22 | A workflow version applies to one company or to all companies. A pending change follows the version that is effective on its submit date for its company; without one, or for a scope not bound to one company, it follows the all-companies version. A later workflow version does not change it. | Issue #11 (versioned workflow); D8 | service | implemented |
| BR23 | When a step passes its time limit, the workflow notifies the escalation target of that step. | Issue #11 | River job | implemented |
| BR24 | A template version uses only the placeholders that its kind allows. The server refuses an unknown placeholder. | Q14 | service | implemented |
| BR25 | A new pending change notifies the checkers of its current step. A decision notifies its maker. The text comes from the effective notification template. | Q14 | service | implemented |
| BR26 | An actor reads and changes values, master data, and pending changes only for scopes inside its company access list. | Q5; Q9; Q24 | service | implemented |
| BR27 | Only an actor with the all-companies key changes a value at a scope that is not bound to one company (global, division, position, employee type) or creates a company. | Q10; Q21; D5 | service | implemented |
| BR28 | The all-companies key covers every company, also a company created after the grant. | Q10 | service | implemented |
| BR29 | Each location belongs to one company and has a location type and an IANA time zone. | Q6; Q12 | DB constraint | implemented |
| BR30 | A reference list item has a code that is unique in its list kind, a name, an active flag, and an order. | Q17 | DB constraint | implemented |
| BR31 | A master data item that a version or another record uses is deactivated, never deleted. | D11 | service | implemented |
| BR32 | `/lookups` returns only active items. For companies and locations it returns only those in the actor's company access list. | Q29 | service | implemented |
| BR33 | Before submit, the impact preview lists the versions that the change ends or replaces. For a division or position scope it also shows the number of accounts in that scope. | Q19; Q25; NIST CM-3 b | service | implemented |
| BR34 | A committed change reaches every reader before its next read on a later business date. | Issue #11; PostgreSQL NOTIFY; Redis Pub/Sub | reader cache | implemented |
| BR35 | Every parameter key that a feature module reads exists in the catalog seed. | Q15 | archtest | implemented |
| BR36 | The catalog has no entry for an invariant of issue #11: evidence immutability, server time, separation of duties, mandatory audit, server-side authorization, the paid payroll snapshot, data holds, idempotency. | Issue #11 | code review | implemented |
| BR37 | During act-as, a write that starts or decides an approval (a sensitive change, a workflow or template version, approve, reject) is refused. Other Settings writes run as the target; the history row also names the real actor. | Act-as BR7, BR12; D7 | service | implemented |
| BR38 | "Data Master" is its own sidebar entry in the group Administrasi. It opens five submenus: "Perusahaan & Lokasi", "Penempatan", "Kontrak & Status", "Kalender & Jadwal", "Privasi" (the last two: user decision 2026-12-23, calendar and privacy-notice). The entry shows only with `master-data:manage`. | Q31; Q32 | web navigation (UX only; the API `RequirePerm` decides) | implemented (`docs/plans/2026-12-23-data-master-menu.md`) |
| BR39 | Each master data list is one tab of exactly one submenu. Perusahaan & Lokasi: Perusahaan, Tipe Lokasi, Lokasi. Penempatan: Tipe Penempatan, Tipe Karyawan, Mode Kerja. Kontrak & Status: Jenis Kontrak, Alasan Perubahan Status. Kalender & Jadwal: Jenis Hari (the schedule reference lists join it later). Privasi: Kategori Perubahan Privasi. | Q30; Q31; user 2026-12-23 | web navigation | implemented (`docs/plans/2026-12-23-data-master-menu.md`) |
| BR40 | "Pengaturan" holds only Parameter, Persetujuan, Workflow, and Template. It opens only with `settings:read`. | Q30 | web navigation (UX only) | implemented (`docs/plans/2026-12-23-data-master-menu.md`) |

## Acceptance criteria

| ID | Rule | Given / when / then | Screen | Covered by |
|---|---|---|---|---|
| AC1 | BR1 | Given the seed adds parameter `test.max_items` (integer, min 1, max 10, not sensitive, levels global and division), when the catalog list loads, then the entry shows its type, limits, and levels. | `/system-settings/parameters` | QA black box |
| AC2 | BR2 | Given a holder of every settings key, when it sends `POST` to a catalog path, then the reply is 404 or 405 and the catalog is unchanged. | - | route test |
| AC3 | BR3 | Given `test.max_items` with max 10, when a maker submits 11, then the reply is 422 `VALIDATION_ERROR` and no version exists. | `/system-settings/parameters/$key/versions/new` | service test |
| AC4 | BR3 | Given `test.max_items`, when a maker submits the text "five", then the reply is 422 `VALIDATION_ERROR`. | `/system-settings/parameters/$key/versions/new` | service test |
| AC5 | BR4 | Given `test.max_items` allows global and division, when a maker submits a value for a position scope, then the reply is 422. | `/system-settings/parameters/$key/versions/new` | service test |
| AC6 | BR5 | Given a global version 5 and a division version 7 for division D, both from 2027-01-01, when the reader resolves for an account in division D on 2027-01-02, then it returns 7. | - | reader test |
| AC7 | BR5 | Given only a global version 5, when the reader resolves for an account in division D on 2027-01-02, then it returns 5. | - | reader test |
| AC8 | BR5 | Given a division version 7 for D and a position version 9 for position P, when the reader resolves for an account in D with position P, then it returns 9. | - | reader test |
| AC9 | BR6 | Given division C is a child of division D, D has version 7, and C has none, when the reader resolves for an account in C, then it returns 7. | - | reader test |
| AC10 | BR6 | Given C has its own version 8 and D has 7, when the reader resolves for an account in C, then it returns 8. | - | reader test |
| AC11 | BR7 | Given a global version with id V1 from 2027-01-01, when the reader resolves on 2027-03-01, then it returns the value and V1. | - | reader test |
| AC12 | BR7 | Given no version covers 2026-06-01 at any level, when the reader resolves on that date, then it returns an error. | - | reader test |
| AC13 | BR8 | Given a global version `[2027-01-01, 2027-07-01)`, when a version `[2027-03-01, 2027-05-01)` is inserted at the same scope, then the database refuses it. | - | DB test |
| AC14 | BR9 | Given an active location in Asia/Jayapura and the server time 2027-01-31 23:30 Asia/Jakarta, when a maker submits a version from 2027-02-01, then the reply is 422, because 2027-02-01 has begun in Asia/Jayapura. | `/system-settings/parameters/$key/versions/new` | service test (fixed clock) |
| AC15 | BR9 | Given the same time and only Asia/Jakarta locations, when a maker submits a version from 2027-02-01, then the version is saved. | `/system-settings/parameters/$key/versions/new` | service test (fixed clock) |
| AC16 | BR10 | Given an open-ended global version from 2027-01-01, when a version from 2027-04-01 is saved at the same scope, then the first version ends on 2027-04-01. | `/system-settings/parameters/$key` | service test |
| AC17 | BR11 | Given a version that started on 2027-01-01 and today 2027-02-01, when a maker edits or deletes it, then the reply is 409 `CONFLICT`. | `/system-settings/parameters/$key` | service test |
| AC18 | BR12 | Given a future version from 2027-04-01 that ended an earlier open-ended version, when the maker cancels it, then the earlier version is open-ended again. | `/system-settings/parameters/$key` (dialog "Batalkan versi") | service test |
| AC19 | BR13 | Given `test.max_items` is not sensitive, when a maker submits 6 from tomorrow, then the version is scheduled at once and one change history row exists. | `/system-settings/parameters/$key/versions/new` | service test |
| AC20 | BR14 | Given `test.rate` is sensitive, when a maker submits a value, then a pending change exists and the reader still returns the old value. | `/system-settings/parameters/$key/versions/new`, `/system-settings/approvals/$changeId` | service test |
| AC21 | BR15 | Given a pending change made by account A, when account A approves it, then the reply is 403 and the change stays pending. | `/system-settings/approvals/$changeId` | service test |
| AC22 | BR16 | Given a pending change made by A, when checker B approves with a wrong password, then the reply is 401 and the change stays pending. | `/system-settings/approvals/$changeId` (dialog "Setujui perubahan?") | service test |
| AC23 | BR16 | Given a pending change made by A, when checker B approves with the right password, then the version is scheduled and the history row names A and B. | `/system-settings/approvals/$changeId` | service test |
| AC24 | BR17 | Given a pending change, when two checkers send approve and reject at the same time, then exactly one decision succeeds and the other gets 409. | `/system-settings/approvals/$changeId` | concurrency test |
| AC25 | BR18 | Given a pending change from 2027-02-01, when a checker approves it on 2027-02-02, then the reply is 409 and the change is expired. | `/system-settings/approvals/$changeId` | service test (fixed clock) |
| AC26 | BR19 | Given a maker submits without a reason, then the reply is 422. | `/system-settings/parameters/$key/versions/new` | service test |
| AC27 | BR20 | Given a change history row, when any actor sends `PATCH` or `DELETE` to its path, then the reply is 404 or 405. | - | route test |
| AC28 | BR21, BR22 | Given workflow version W1 with two steps is effective on the submit date, and W2 with one step becomes effective later, when the change moves on, then it still needs both steps of W1. | `/system-settings/workflows/$key` | service test |
| AC29 | BR23 | Given a step with a time limit of one day passed, when the escalation job runs, then the escalation target gets one notification. | - | job test |
| AC30 | BR24 | Given the notification kind allows `{maker_name}`, when a maker saves a template with `{salary}`, then the reply is 422. | `/system-settings/templates/$key` | service test |
| AC31 | BR25 | Given checkers B and C hold the approver rule of step 1, when A submits a sensitive change, then B and C each get one notification and A gets none. | `/system-settings/approvals` | service test |
| AC32 | BR26 | Given actor A has company X only, when A reads or submits a value for a location of company Y, then the reply is 404. | `/system-settings/parameters/$key` | service test |
| AC33 | BR27 | Given actor A without the all-companies key, when A submits a global value, then the reply is 403. | `/system-settings/parameters/$key/versions/new` | service test |
| AC34 | BR28 | Given actor G holds the all-companies key, when company Z is created after the grant, then G can read the values of Z and submit a value for the company scope Z. | - | service test |
| AC35 | BR29 | Given a maker creates a location without a time zone, then the reply is 422. | `/master-data/locations` | service test |
| AC36 | BR30 | Given employee type code `PKWT` exists, when another item `PKWT` is created in the same list kind, then the reply is 409. | `/master-data/employee-types` | service test |
| AC37 | BR31 | Given a location that a version uses, when an administrator deletes it, then the reply is 409, and deactivate succeeds. | `/master-data/locations` | service test |
| AC38 | BR32 | Given account A has company X only, when A calls the companies lookup, then the reply lists X only. | `/settings` (dialog "Akses Perusahaan") | route test |
| AC39 | BR33 | Given 4 accounts have a Jabatan in division D, when a maker previews a value for D, then the preview shows 4 and the versions that it ends. Given 3 accounts hold position P, a preview for P shows 3. | `/system-settings/parameters/$key/versions/new` | service test |
| AC40 | BR33 | Given a value for a location scope, when a maker previews it, then the preview says the count needs the Employee record module. | `/system-settings/parameters/$key/versions/new` | UI test |
| AC41 | BR34 | Given a cached value, when a new version from tomorrow commits, then a read for tomorrow returns the new value. | - | reader test |
| AC42 | BR35 | Given a module reads key `test.unknown` that the catalog seed lacks, when the archtest runs, then it fails and names the key. | - | archtest |
| AC43 | BR36 | Given the catalog seed, when QA reads it, then no entry controls an invariant of BR36. | - | QA white box |
| AC44 | BR27 | Given actor A without the all-companies key, when A submits a value for a division scope, then the reply is 403 and no version or pending change exists. | `/system-settings/parameters/$key/versions/new` | service test |
| AC45 | BR26 | Given actor A has company X only, when A lists, edits, or deletes a location of company Y through master data, then the list leaves it out and each write answers 404. | `/master-data/locations` | service test |
| AC46 | BR26 | Given a pending change at a location scope of company Y, when actor A with company X only opens the worklist or the change detail, then the list leaves it out and the detail answers 404. | `/system-settings/approvals` | service test |
| AC47 | BR22 | Given company X has its own workflow version WX (one step) and the all-companies version WA has two steps, when a maker submits a sensitive value for a location of X, then the change follows WX; a sensitive value for a division follows WA. | - | service test |
| AC48 | BR22, BR27 | Given actor A without the all-companies key, when A submits an all-companies workflow version, then the reply is 403; a version for company X in A's scope is accepted as a pending change. | `/system-settings/workflows/$key/versions/new` | service test |
| AC49 | BR37 | Given an act-as session, when the actor submits a value of `test.max_items` (not sensitive), then the version is saved and its history row names the target as maker and the real actor; a value of `test.rate` (sensitive) answers 403 `ACT_AS_BLOCKED`. | - | service test |
| AC50 | BR37 | Given an act-as session as a checker, when the actor approves or rejects a pending change, then the reply is 403 `ACT_AS_BLOCKED` and the change stays pending. | - | service test |
| AC51 | BR34, BR6 | Given a cached value for division C through its parent D, when C moves under division E that has its own version, then the next read for C returns the version of E. | - | reader test |
| AC52 | BR38, BR40 | Given an account with only `master-data:manage`, when the sidebar shows, then Data Master holds the five submenus and Pengaturan is absent. | sidebar | component test |
| AC53 | BR38 | Given an account with only `settings:read`, when it opens `/master-data/companies`, then the page redirects to `/`, and the sidebar has no Data Master. | `/master-data/$list` | route test |
| AC54 | BR39 | Given a master data administrator, when it opens the submenu "Perusahaan & Lokasi", then the tabs are Perusahaan, Tipe Lokasi, Lokasi in this order, and Perusahaan is selected. | `/master-data/companies` | component test |
| AC55 | BR39 | Given a master data administrator, when it opens the submenu "Kontrak & Status", then the tabs are Jenis Kontrak and Alasan Perubahan Status. | `/master-data/contract-types` | component test |
| AC56 | BR39 | Given the page `/master-data/locations`, when it shows, then the tab Lokasi is selected and only the submenu "Perusahaan & Lokasi" is active. | `/master-data/locations` | component test |
| AC57 | BR39 | Given a list name `positions`, when an administrator opens `/master-data/positions`, then the page answers not found. | `/master-data/$list` | route test |
| AC58 | BR40 | Given an account with `settings:read` and `master-data:manage`, when it opens Pengaturan, then the tabs are Parameter, Persetujuan, Workflow, Template. | `/system-settings` | component test |
| AC59 | BR39 | Given a master data administrator, when it types "mode kerja" in "Cari menu", then the result is the submenu Penempatan. | sidebar search | component test |
| AC60 | BR39 | Given a master data administrator, when it opens the submenu "Penempatan", then the tabs are Tipe Penempatan, Tipe Karyawan, Mode Kerja in this order, and Tipe Penempatan is selected. | `/master-data/assignment-types` | component test |
| AC61 | BR39 | Given Lokasi with the search "Jakarta", a company filter, and the status Nonaktif, when the administrator opens the tab Perusahaan before or after the search reaches the URL, then the search is empty, the status is Aktif, and the URL holds no `search` and no `company_id`, also 500 ms later. | `/master-data/companies` | component test |
| AC62 | BR38, BR39 | Given a master data administrator, when it opens the submenu "Kalender & Jadwal", then the only tab is Jenis Hari, it is selected, and only that submenu is active. | `/master-data/day-types` | component test |
| AC63 | BR38, BR39 | Given a master data administrator, when it opens the submenu "Privasi", then the only tab is Kategori Perubahan Privasi, it is selected, and only that submenu is active. | `/master-data/privacy-change-categories` | component test |

QA scope: report needed: black box AC1–AC51, white box BR1–BR37. The Data Master menu job adds AC52–AC63 and BR38–BR40.

## Abuse cases

| ID | Case | Attack | Expected result | Rule | Test | Status |
|---|---|---|---|---|---|---|
| AB1 | Self-approval | The maker approves its own pending change through the API | 403; the change stays pending | BR15 | AC21 | implemented |
| AB2 | Approval race | Two checkers decide the same pending change in parallel | One decision; the other gets 409 | BR17 | AC24 | implemented |
| AB3 | Back-dated value | A maker sends a past start date through the API to change paid history | 422; no version | BR9, BR11 | AC14, AC17 | implemented |
| AB4 | Cross-scope write | An actor sends the id of a location or division scope of a company outside its list | 404; not in any list | BR26 | AC32, AC45, AC46 | implemented |
| AB5 | Approval bypass by workflow edit | A maker removes an approval step and activates the workflow alone, or adds a weaker company version | The workflow change is a pending change; self-approval 403; an all-companies version needs `company:access:all` | BR14, BR15, BR22 | AC48 | implemented |
| AB6 | Tampered value | The client sends a value outside the limits or of another type | 422 | BR3 | AC3, AC4 | implemented |
| AB7 | Double submit | The same change sent twice or in parallel | One version or one pending change; the second gets 409 or the same record | S11 | service test | implemented |
| AB8 | Cross-company change by a company admin | An actor without the all-companies key submits a global or division value | 403 | BR27 | AC33, AC44 | implemented |
| AB9 | Password guessing at approval | A checker session tries many passwords | 401 each; a rate limit on the approval password check (design picks it) | BR16 | route test | implemented |
| AB10 | Template injection | A template holds HTML or a script | The text is stored and shown as plain text; unknown placeholders 422 | BR24 | service test | implemented |
| AB11 | Catalog write | An actor tries to create a parameter through the API | 404 or 405 | BR2 | AC2 | implemented |
| AB12 | Lookup leak | An account reads the companies or locations of another company through `/lookups` | Not in the reply | BR32 | AC38 | implemented |

## Coverage

| # | Category | Status | Source |
|---|---|---|---|
| C1 | Problem and outcome | Clear | User "no hardcode" (2026-12-22); issue #11 |
| C2 | Actors, permissions, scope | Clear | Q5, Q9, Q10, Q11, Q21, Q24, Q27, Q29; S09 goes to an ADR before design |
| C3 | Scope and non-goals | Clear | Q1, Q6, Q16, Q17, Q23, Q24 |
| C4 | Rules and examples | Clear | BR1–BR37, AC1–AC51 |
| C5 | Data, lifecycle, delete strategy | Clear | BR8, BR11, BR20, BR31; Q8 |
| C6 | States and transitions | Clear | Version: scheduled → effective → ended; future: corrected or cancelled. Pending change: pending → approved, rejected, or expired (BR12–BR18) |
| C7 | UX flow and list mode | Clear | Q18 (infinite), D3, D4; `ui.md` → Screen flow, Elements, States |
| C8 | Edge, failure, and abuse cases | Clear | AB1–AB12; BR9, BR17, BR18 |
| C9 | Integrations and background work | Clear | No integration API (`docs/product-context.md`); River escalation job (BR23); cache invalidation (BR34) |
| C10 | Non-functional, privacy, compliance | Partial | Audit (BR19, BR20); cache freshness (BR34). Volume limits come in design |
| C11 | Impact on modules and the contract | Clear | Problem and impact → affected modules |
| C12 | Terminology | Clear | Vocabulary table; product-context gets it after the plan approval (L549) |
| C13 | Completion signal | Clear | AC1–AC51; QA scope line |

## Clarifications

### Session 2026-12-22

- Q1: Scope of this job → A: all of issue #11 in one job (user). The agent recommended a split; the user kept one job. The plan delivers it in ordered slices.
- Q2: Scope "company" → A: one deployment holds several subsidiaries (legal entities), and more can be added (user). This adds an organization boundary: the open decision "Organization or tenant isolation" (`AGENTS.md`, S09) applies.
- Q3: Scope levels → A: every level now: global, company, location, division, position, employee type, employee (user).
- Q4: Maker–checker → A: per parameter; a parameter that the catalog marks sensitive needs a second person; other parameters apply at once with an audit row (user; NIST SP 800-53 CM-5(4); OWASP ASVS 2.3.5).
- Q5: Company model → A: a company is a legal entity inside one deployment and a level of the organization structure. An actor sees only the data of the companies in its access scope; some actors have access to every company (user). An ADR records this model and its authorization mechanism; the user approves it before the rest of the design (S09).
- Q6: Masters for the scope levels → A: this job builds the masters for company, location, and employee type as part of the master data of issue #11. The employee level becomes usable when the Employee record module exists. Geofences and contracts stay in their own PRD rows (user).
- Q7: Step-up → A: a password entry; MFA replaces it when its PRD row is built (user; OWASP ASVS 7.5.3).
- Q8: Effective date → A: a date (not a time), today or later only. An effective version is never edited; a correction is a new version. A future version can be corrected or cancelled before it applies (user; Fowler, Bitemporal History; Oracle, Date Effective Correction).
- Q9: Company and the existing structure → A: an account gets its own list of companies that it may access. A division can serve several companies (user).
- Q10: Access to every company → A: a permission key at level `full` that a Jabatan can hold; the permission editor grants it, and the activity log records the grant (user).
- Q11: Permission keys → A: `settings:read` (view), `settings:manage` (manage; maker), `settings:approve` (full; checker), `master-data:manage` (full). They replace `system:settings:manage`. Reference data is read through `/lookups` without a key (user).
- Q12: Time zone → A: each location stores its IANA time zone (WIB, WITA, or WIT). The reader returns the version that covers the local business date of the transaction. A new version may start only on a date that has not begun at any location (user; Workday as-of reporting; PostgreSQL date/time types).
- Q13: Approval workflow → A: a generic workflow engine; its first consumer is the approval of pending changes (user).
- Q14: Templates → A: a store of templates per kind with versions; the first kind is notification text (user). Correction: no code on `staging` creates a notification yet (`apps/api/internal/modules/me/notification_test.go:12`), so the first notifications are the approval messages of this job.
- Q15: Gate → A: an archtest checks the parameter keys that modules read; the ban on literal business values is a review rule in `backend-code-review` (user).
- Q16: Existing values in code → A: authentication stays as built; a per-deployment change goes to the process environment, not to Settings (user).
- Q17: Master data lists → A: one generic list mechanism; this job fills companies, locations, and employee types; other lists come with their modules (user).
- Q18: List mode → A: infinite for every Settings screen (user).
- Q19: Impact preview → A: the number of accounts in the scope, plus the versions that the change replaces (user; NIST SP 800-53 CM-3 b).
- Q20: Catalog → A: developers add entries through a module seed or migration; administrators set only values and versions (user).
- Q21: Global values → A: only an actor with the all-companies key changes a global value (user).
- Q22: Password entry → A: the checker enters the password before it approves a pending change (user; OWASP ASVS 7.5.3).
- Q23: Audit retention → A: stays in code or the process environment (user; NIST SP 800-53 AU-9).
- Q24: Company access scope → A: used by Settings and master data in this job; `user`, `rbac`, and `activity-log` get it in a separate job before employee or salary data arrives (user).
- Q25: Impact preview counts → A: an account count for division and position scopes; company, location, and employee type scopes show that the count needs the Employee record module (user).
- Q26: Division tree → A: a child division without its own version uses its nearest ancestor, the same as the act-as division grant (user; `apps/api/internal/platform/rbac/actas.go:200`).
- Q27: Replaced key → A: a Jabatan with `system:settings:manage` gets `settings:read` and `settings:manage` (user).
- Q28: Workflow and template changes → A: always a pending change with maker–checker and a password entry (user; CWE-841; NIST SP 800-53 CM-5(4)).
- Q29: Lookups → A: companies and locations are filtered by the company access list; employee types are not (user).
- D1: All-companies key name → A: `company:access:all` (user).
- D2: Where the company access list is set → A: the account assignment dialog of Struktur Organisasi, with the Jabatan; key `system:account:assign` (user).
- D3: Screens → A: one sidebar entry "Pengaturan" with tabs Parameter, Persetujuan, Workflow, Template, Data Master; each tab shows by permission. It replaces "Pengaturan System" (user).
- D4: Structured JSON values → A: a form built from the JSON Schema of the catalog entry; no raw JSON editor; the server still validates (user).
- ASSUMPTION: With no active location, BR9 uses the time zone that the process environment names → design names the variable; the start bundle shows it.
- ASSUMPTION: A pending change expires when its start date begins before approval (BR18) → the maker submits it again.
- ASSUMPTION: This job seeds no business parameter; tests use fixture catalog entries (`test.*`) → the first business parameters come with their modules.
- ASSUMPTION: A company has a code and a legal name only; tax and social security identifiers come with the payroll rows → the start bundle shows it.
- ASSUMPTION: C7 screens, main path, and empty and error states → defined in `ui.md` (2026-12-22) with the infinite list mode of Q18.
- ASSUMPTION: A correction or a cancel of a future version of a sensitive parameter is also a pending change (BR14 reads "a change to a sensitive parameter") → `ui.md` labels these actions "Ajukan" and "Ajukan Pembatalan"; the start bundle shows it.
- D8: Workflow per company → A: a workflow version applies to one company or to all companies (user rejected the global-only proposal). The process list still comes from seeds (BR2). BR22 carries it.
- ASSUMPTION: The location type of BR29 is a reference list kind (`location_type`), so its items are data, not code (Q17, user "no hardcode") → `ui.md` lists "Tipe Lokasi" under Data Master.
- D9: Reject note → A: optional, like the approval note (user rejected the required note).
- ASSUMPTION: D2 names "the account assignment dialog". Struktur Organisasi has no such dialog: an account joins a Jabatan through a picker in the Jabatan side panel (`apps/web/src/features/rbac/role/components/account-assign-picker.tsx`). The company access dialog opens from the account row of that panel → `ui.md` → Company access dialog; the start bundle shows it.
- ASSUMPTION: C10 volume limits (catalog size, versions per scope, page size of the infinite lists) → design sets them from the list rules of `frontend-ui`.

### Design session 2026-12-22

- D5: Write rule for scopes not bound to one company → A: a value at the `global`, `division`, `position`, or `employee_type` scope needs `settings:manage` and `company:access:all`. A company administrator sets only `company` and `location` values (user). The `employee` scope follows the employee's company, like `location` (BR26). The reason: a division can serve several companies (Q9). BR27 and AC44 carry it.
- D6: Earliest start date → A: the day after the latest local date over the active locations, as BR9 says; "today" is refused (user). This corrects the wording "today or later" of Q8.
- D7: Writes during act-as → A: the user rejected the block of every write. Act-as BR7 still refuses a write that starts or decides an approval; other writes run as the target, and the history names the real actor (BR37). The agent kept BR7 because it is an approved rule of `docs/modules/act-as/README.md`.
- D10: Reader cache → A: the reader has a cache (user rejected the no-cache proposal). Each read checks one revision row, so BR34 still holds (ADR 0036 decision 4).

### Screenshot review 2026-12-22

- U1: Parameter presentation → A: keep one Settings engine (versions, scopes, approval, history, audit). Show parameters per category with readable names. Keep the flat list as "Semua Parameter" (user). The problem: the parameter list shows every parameter of every module in one flat table, and its first column is the technical key. Each feature module declares the category of its parameters in the code registry, so no category is hard-coded in Settings. Records with their own list and life cycle (work schedules, leave types) stay in their feature modules. A parameter holds one value per scope. Timing: built with the first feature module that registers real parameters, because no real parameter exists yet.

### Session 2026-12-23

- Q30: Place of Data Master → A: its own menu, grouped, because one tab holds too many lists. UX change only; the UI keeps the repo components (user). This replaces the Data Master part of D3.
- Q31: Groups → A: three groups by the form that uses each list: Perusahaan & Lokasi, Penempatan, Kontrak & Status (user).
- Q32: Shape → A: one sidebar entry "Data Master" with three submenus; the lists of a submenu are tabs. The user asked for submenus; a fourth sidebar level was refused because of DS-L06 (user).
- Q33: Run → A: inline; frontend executor claude:claude-opus-5-6 (this session); doc and code reviewer codex:gpt-6.3-astra, effort high, cap 2; GitHub tracking: no (user). Finish: push the branch and open a PR into `staging` (user, at the Ready stop; replaces "stop before push").
- ASSUMPTION: The new paths are `/master-data/$list` and `/master-data/contract-types`. The old paths get no redirect, because Settings is not released on `main`.
- ASSUMPTION: "Cari menu" finds a submenu by the name of any of its lists (AC59).
- ASSUMPTION: A tab change drops the filters of the previous list, as the select "Daftar" does today (AC61).
- ASSUMPTION: The texts that say "Pengaturan › Data Master" change to the new place (company access dialog, permission scope label).

## Catalog entries of other modules

Settings seeds no business parameter itself (see the ASSUMPTION above). A feature module registers its parameters in the code catalog (BR2, BR35).
The Web Push job registers these three. Owner module `notification`; design: `docs/modules/notification/data.md` → Settings parameters.

| Key | Value type | Schema (limits) | Scope levels | Sensitive | First value | Status |
|---|---|---|---|---|---|---|
| `notification.push_types` | object | `{"types": [enum NotificationType], unique}` | global | no | `{"types":["GENERAL"]}` | implemented |
| `notification.push_content_mode` | enum | `generic`, `full` | global | yes (BR14: needs approval) | none: the sender uses `generic` while the key has no version | implemented |
| `notification.push_ttl_seconds` | integer, unit seconds | 60 to 2,419,200 | global | no | 86,400 | implemented |
| `notification.quiet_hours` | object | `{"enabled", "start": "HH:MM", "end": "HH:MM", "time_zone"}`; `Check` refuses `start` equal to `end` and an unknown zone | global | no | `{"enabled":false,"start":"22:00","end":"06:00","time_zone":"Asia/Jakarta"}` | implemented (`docs/plans/2026-12-24-notification-quiet-hours.md`) |

Delta (quiet hours, `docs/modules/notification/quiet-hours.md`, implemented): an optional hook `Check func(value json.RawMessage) error` on `platformsettings.Parameter`. A JSON Schema cannot compare two fields of a value or load an IANA zone, and the quiet-hours value needs both (BR50). The hook runs after the schema check in `validateValue` (`apps/api/internal/modules/settings/service_version.go:190`) for a new version and a correction, and in the catalog sync for a `FirstValue`. A hook error is the same 422 `invalid_value` on `value` (BR3). The hook is pure (no database, no clock). Existing keys have no hook and do not change. Settings BR3 and BR7 stay as they are.

Decision (Web Push DECISION A12, `ARC` in solo mode, 2026-12-22): a catalog entry gets an optional field `FirstValue` on `platformsettings.Parameter`.
The catalog sync writes it once, as a global version that applies from the sync day, when the key has no version. It follows `Process.FirstSteps` and `Template.FirstTitle`.
The sync checks `FirstValue` against `ValueSchema`. `FirstValue` is allowed only on a non-sensitive key: the sync refuses a catalog entry that has `Sensitive` and a `FirstValue`. BR14 stays unchanged and has no approval bypass.
A sensitive key such as `notification.push_content_mode` gets no first value. Its reader supplies a privacy-safe fallback in code (`generic`) while the key has no version; an approved version replaces it.
A key that has a version is never changed by the sync. The change is a Settings code change (status `implemented`): it needs its own test, including the refusal on a sensitive key, and one line in the catalog sync flow (`flow.md`), written by the Web Push plan.
The three parameters are `implemented` (`apps/api/internal/platform/notify/push.go`, `apps/api/internal/app/catalog.go`). A reader of a non-sensitive key fails closed on `ErrNoValue`: push stays off until a version exists.

## Ready

Ready: 2026-12-22, user — the Definition of Ready holds (`feature-discovery` step 7). The user kept one job for all of issue #11 (Q1).
Ready kept: 2026-12-22, user — D5 widens BR27 and adds AC44; D6 confirms BR9. Start bundle 2026-12-22: the user rejected four assumptions; D7–D10 change BR22, add BR37 and AC47–AC51.

SA hand-off (2026-12-22, solo mode, one holder for all positions):
- Self-review SA (`feature-design` step 6 part A): pass. D1–D4 are in the docs. Every screen has a Screen flow entry and an `Elements` table. No permission matrix cell is empty. The Screen design decisions table comes before `Elements`. Every AC with a screen names it. New assumptions are `ASSUMPTION` rows.
- Open questions for `ARC`: the platform place of the settings reader, the workflow engine, and the notification producer (A08); the rate limit of the approval password check (AB9); the environment variable for the fallback time zone; the seeded first workflow version of the approval process, so a sensitive change can be approved at all.
- SA executor: claude:opus (this session).
- GitHub: milestone #10; phase issues SA #67, ARC #68, BE #69, FE #70, QA #71.

## Delta: employee scope (hr-core)

Status: `implemented`. Source: [`employee`](../employee/README.md) BR18–BR19 and [`organization`](../organization/README.md) BR25–BR26. The plan is [`2026-12-22-hr-core`](../../plans/2026-12-22-hr-core.md).

| Item | Delta |
|---|---|
| Column `employee_id` | New column on `settings_parameter_versions` and `settings_changes`, FK to `employees` (RESTRICT) |
| Scope CHECK | The migration that refuses `scope_level = 'employee'` (`00003_settings.sql`) is replaced. The CHECK accepts `employee` only with `employee_id` set |
| `scope_key` and EXCLUDE index | The generated column `scope_key` and the `EXCLUDE USING gist` index are rebuilt to include `employee_id` |
| Reader subject | The reader subject is the set of scope targets (company, location, division, position, employee type) that the caller passes with the business date to the reader (`Subject` in `apps/api/internal/platform/settings/reader.go:23`). It gains `employee_id`. Division, position, location, company, and employee type come from the effective assignment on the business date (organization BR26) |
| Impact preview | The note "Jumlah karyawan tersedia setelah modul Data Karyawan dibuat" becomes `employee_count` for company, location, and employee type scopes |
| Level select | "Karyawan" appears in the level options and the scope target search |
| Master data `$list` | Three new URL values: `work-arrangements`, `assignment-types`, `status-change-reasons`. Their kind names use underscores: `work_arrangement`, `assignment_type`, `status_change_reason` |
| Parameter catalog | Six new keys, listed in the table below |
| `ui.md` | The level "Karyawan" is shown in the level filter and the level select (company-bound level) |

The `hr-core` job registers these six parameters (`apps/api/internal/platform/hrsettings/hrsettings.go`). Each has the global scope level only, is not sensitive, and has no approval flow. The value of a key is read on the business date of the caller.

| Key | Owner module | Value type | Schema (limits) | Scope levels | Sensitive | First value | Status |
|---|---|---|---|---|---|---|---|
| `employee.number.format` | `employee` | object | `{"width": integer 1 to 9}` | global | no | `{"width":4}` | implemented |
| `employee.required_fields` | `employee` | object | `{"fields": [enum birth_date, gender, phone, personal_email], unique}` | global | no | `{"fields":["birth_date","phone"]}` (r2: `personal_email` removed from the seed; a Talenta file cannot supply it, BR9 of `docs/modules/employee/README.md`; an existing database keeps its stored value) | implemented |
| `organization.assignment.priority` | `organization` | object | one integer 1 to 1000 per assignment type code | global | no | `{"PRIMARY":1,"TEMPORARY":2,"BUSINESS_TRAVEL":3}` | implemented |
| `organization.contract.expiry_window_days` | `organization` | integer, unit days | 1 to 365 | global | no | 30 | implemented |
| `organization.assignment.backdate_max_days` | `organization` | integer, unit days | 0 to 3650 | global | no | 90 | implemented |
| `organization.contract.fixed_term_max_years` | `organization` | integer, unit years | 1 to 50 | global | no | 5 | implemented |

**Revision r2 (2026-12-23, user decisions of the same day):** `employee.import.max_rows` has the first value **1,000** (was 500; the upper bound 2,000 stays until the measurement of 1,000 rows, BR52); `employee.import.retention_days` is replaced by `employee.import.expiry_days` (first value 7: a batch with no action expires after 7 days, and the staged rows are deleted at the final state, so no retention window exists); `employee.import.max_new_positions` is new. The plan task T8 may already hold the three r1 keys in a track worktree (not on this branch); it must change then (hand-off report). No release holds the old keys, so no value migration is needed. No other Settings rule changes; Talenta status names are not a Settings value (the import matches the reference items of `employee_type`; an alias parameter is an open item of `ARC`).

The job `employee-import` (`docs/modules/employee/README.md` → Import delta) registers five more parameters (three of r1, `max_new_positions` added by r2, `credential_ttl_hours` added by r2b, `retention_days` replaced by `expiry_days`). The encryption key of the credential file is not a Settings value: it is the secret `IMPORT_CREDENTIAL_KEY` in the process configuration. Each has the global scope level only, is not sensitive, and has no approval flow. They are `implemented` (plan: [`2026-12-22-employee-import`](../../plans/2026-12-22-employee-import.md)). `employee.password_change.deadline_days` is a user decision (30 days); the two import numbers are ASSUMPTION A13 of the employee README, accepted at its Ready.

| Key | Owner module | Value type | Schema (limits) | Scope levels | Sensitive | First value | Status |
|---|---|---|---|---|---|---|---|
| `employee.import.max_rows` | `employee` | integer, unit rows | 1 to 2000 (the upper bound keeps the publish transaction and the 2 MiB file limit in step) | global | no | 1000 | implemented |
| `employee.import.expiry_days` **(r2, replaces `employee.import.retention_days`)** | `employee` | integer, unit days | 1 to 30 | global | no | 7 | implemented |
| `employee.import.credential_ttl_hours` **(r2b, new)** | `employee` | integer, unit hours | 1 to 72 (an undownloaded credential file is deleted after this time; the accounts stay) | global | no | 24 | implemented |
| `employee.import.max_new_positions` **(r2, new)** | `employee` | integer, unit positions | 0 to 200 (0 turns the creation of positions by an import off) | global | no | 20 | implemented |
| `employee.username.self_change_interval_days` **(r3, new; category "Akun")** | `employee` | integer, unit days | 0 to 365 (the wait after an own username change; 0 turns the limit off; an HR change ignores it) | global | no | 90 **[Guessing: proposal for the DESIGN review]** | implemented |
| `employee.password_change.deadline_days` | `employee` | integer, unit days | 1 to 365 | global | no | 30 | implemented |

## Delta: schedule parameters

Status: `planned`. Source: [`schedule`](../schedule/README.md) BR11, BR14, BR18, BR20. The `schedule` job registers these keys in Go. None is sensitive and none has an approval flow. A seed marked [Guessing] in the schedule README (A3, A8) needs review before the first deployment value.

| Key | Owner module | Value type | Schema (limits) | Scope levels | Sensitive | First value | Status |
|---|---|---|---|---|---|---|---|
| `schedule.roster.period_days` | `schedule` | integer, unit days | 1 to 31 | global, company, location | no | 7 | planned |
| `schedule.roster.start_weekday` | `schedule` | integer | 1 to 7 (Monday is 1) | global, company, location | no | 1 | planned |
| `schedule.flexible.limits` | `schedule` | object | `{"enabled": boolean, "max_start_shift_minutes": 0 to 720, "max_end_shift_minutes": 0 to 720}` | global, company, location | no | `{"enabled":false,"max_start_shift_minutes":0,"max_end_shift_minutes":0}` | planned |
| `schedule.break.min_continuous_minutes` | `schedule` | integer, unit minutes | 0 to 1440 | global, company | no | 240 | planned |
| `schedule.roster.correction_max_days` | `schedule` | integer, unit days | 0 to 90 | global, company | no | 7 | planned |
| `schedule.conflict.rules` | `schedule` | object | `EMPTY_SHIFT`, `WEEKLY_OFF_COUNT`, `MIN_REST`, `TIME_ZONE`, `PLACEMENT_MISMATCH`: `{"enabled": boolean}` only (fixed WARN; EMPTY_SHIFT changed from BLOCK by answer d1). `DOUBLE_ASSIGNMENT`, `OVERLAP`, `INACTIVE_EMPLOYEE`: no entry (fixed BLOCK, always on). The object has no severity field. Changed by user decision 3 and answer d1 | global, company | no | the five WARN rules: enabled | planned |
| `schedule.roster.bulk_max_periods` | `schedule` | integer, unit periods | 1 to 52 | global, company | no | 13 (legacy §5.3) | planned |
| `schedule.rest.weekly_days_off` | `schedule` | integer, unit days | 0 to 7 | global, company | no | 1 (the rule WEEKLY_OFF_COUNT warns when the count differs) | planned |
| `schedule.rest.min_hours_between_shifts` | `schedule` | integer, unit hours | 0 to 48 | global, company | no | 11 | planned |
| `schedule.rest.weekly_window_days` | `schedule` | integer, unit days | 1 to 31 (the week length of WEEKLY_OFF_COUNT) | global, company | no | 7 | planned |
| `schedule.import.max_rows` | `schedule` | integer, unit rows | 1 to 5,000 | global | no | 2,000 | implemented (schedule BR45) |
| `schedule.import.max_file_bytes` | `schedule` | integer, unit bytes | 1,024 to 5,242,880 | global | no | 1,048,576 | implemented (schedule BR45) |

## Delta: announcement parameters and templates

Status: `planned`. Source: [`announcement`](../announcement/README.md) BR8, BR12, BR22, BR23, BR27 and [`announcement/data.md`](../announcement/data.md) → Settings parameters. Data only: no Settings code, table, endpoint, or screen changes. The announcement job registers these entries in the code catalog (BR2, BR35). Plan: [`docs/plans/2026-12-22-announcement.md`](../../plans/2026-12-22-announcement.md).

| Key | Owner module | Value type | Schema (limits) | Scope levels | Sensitive | First value | Status |
|---|---|---|---|---|---|---|---|
| `announcement.ack_required_default` | `announcement` | boolean | `true` or `false` | global | no | `true` [Menebak] | planned |
| `announcement.default_display_days` | `announcement` | integer, unit days | 1 to 365 | global | no | 14 [Menebak] | planned |
| `announcement.reminder_offsets` | `announcement` | object | `{"days": [integer 0 to 30], unique, up to 5 items}` | global | no | `{"days":[1]}` [Menebak] | planned |
| `announcement.max_recipients` | `announcement` | integer, unit employees | 1 to 20,000 | global | no | 5,000 [Menebak] | planned |
| `announcement.max_listed_employees` | `announcement` | integer, unit employees | 1 to 1,000 | global | no | 500 [Menebak] | planned |
| `announcement.reminder_hour` | `announcement` | integer, hour of day in `Asia/Jakarta` | 0 to 23 | global | no | 8 [Menebak] | planned |

The last three rows were added on 2026-12-23 (legacy review, user decision Q3). The six parameters of the owner module `announcement` form its category in the planned category view (the category name is "Pengumuman"; the view itself is built by the Settings module, not by this delta). The delta adds no generic parameter outside that category and changes no other row. The user plans a later revision of the Settings module per built module.

Three templates of kind "notification text" (Settings BR24: only the placeholders that the kind allows). Each first version is written by the catalog sync (`Template.FirstTitle`, `FirstBody`).

| Template key | Used by | Placeholders | Status |
|---|---|---|---|
| `announcement.published_notice` | the publish notice to each recipient | title, due date | planned |
| `announcement.reminder_notice` | the daily reminder | title, due date | planned |
| `announcement.schedule_cancelled_notice` | a scheduled publish that found no recipient (announcement `flow.md`) | title | planned |

The three parameters are not sensitive, so the catalog sync writes their first value once (decision A12 of the Web Push job). A reader fails closed on `ErrNoValue`. The key prefix `announcement.` is the module name, as the other entries.
## Delta: calendar and privacy-notice

Status: `planned`. Source: [`calendar`](../calendar/README.md) BR23–BR33 and [`privacy-notice`](../privacy-notice/README.md) BR3, BR6, BR11, BR21. Settings gets data only. No Settings code, table, or route changes. The plan names the seed migration.

| Item | Delta |
|---|---|
| Reference list kinds | `day_type` (seed: `HOLIDAY_NATIONAL` "Libur Nasional", `COLLECTIVE_LEAVE` "Cuti Bersama", `HOLIDAY_LOCAL` "Libur Daerah", `HOLIDAY_COMPANY` "Libur Perusahaan", `MALL_CLOSURE` "Libur Mall", `SUBSTITUTE_WORKDAY` "Hari Kerja Pengganti"); `privacy_change_category` (seed: `NEW_DATA_CATEGORY`, `NEW_PURPOSE`, `NEW_RECIPIENT`, `LONGER_RETENTION`, `NEW_COLLECT_METHOD`, `WORDING_ONLY`, `CONTACT_UPDATE`) |
| Master data `$list` | Two new URL values: `day-types` and `privacy-change-categories`. Their kind names use underscores |
| Workflow processes | `calendar.change_approval` (approver key `calendar:approve`; one first step; time limit 72 hours [Guessing]; escalation key `company:access:all`); `privacy_notice.publication` (approver keys `privacy-notice:review:security`, `privacy-notice:review:legal`, `privacy-notice:approve`; three first steps; 72 hours [Guessing]; escalation key `company:access:all`) |
| Notification templates | One template key per event of each module (submitted, step decision, rejected, published, escalated). Allowed placeholders follow the existing pending-change templates: `maker_name`, `subject`, `step_order`, `decision`, `checker_name` |
| Reader | None changes. The new modules read through `platform/settings` `Reader.Resolve` |

New parameter keys (global scope level only, no approval flow):

| Key | Owner module | Value type | Schema (limits) | Sensitive | First value | Status |
|---|---|---|---|---|---|---|
| `calendar.sync.enabled` | `calendar` | boolean | true or false | no | true | planned |
| `calendar.sync.years_ahead` | `calendar` | integer, unit years | 0 to 2 | no | 1 | planned |
| `calendar.source_day_types` | `calendar` | object | keys `NATIONAL_HOLIDAY` and `COLLECTIVE_LEAVE`; each value is a day type code of 1 to 50 characters and an active item of the kind `day_type` | no | `{"NATIONAL_HOLIDAY":"HOLIDAY_NATIONAL","COLLECTIVE_LEAVE":"COLLECTIVE_LEAVE"}` | implemented (calendar BR23) |
| `calendar.import.max_rows` | `calendar` | integer, unit rows | 1 to 2,000 | no | 500 | planned (delta 2026-12-23, calendar BR45) |
| `calendar.import.max_items` | `calendar` | integer, unit items | 1 to 100 | no | 100 | planned (delta 2026-12-23, calendar BR45) |
| `calendar.import.max_file_kib` | `calendar` | integer, unit KiB | 16 to 2,048 | no | 256 | planned (delta 2026-12-23, calendar BR45) |
| `privacy_notice.material_categories` | `privacy-notice` | object | `{"codes": [string], unique}`; each code is an active item of `privacy_change_category` | no | the first five seed categories [Guessing] | planned |
| `privacy_notice.ack_grace_days` | `privacy-notice` | integer, unit days | 0 to 90 | no | 0 | planned |

`privacy_notice.material_categories` is non-sensitive on purpose: a sensitive key cannot have a first value (BR14). ARC confirms in the plan. The outbound host of the holiday source is process configuration, not a Settings parameter (calendar BR30): a user must never set a URL.

## Delta: Data Master menu

Status: implemented (`docs/plans/2026-12-23-data-master-menu.md`). Discovery 2026-12-23. This delta changes navigation only. It changes no API, contract, permission key, table, or form field.

Problem and impact:
- Problem: Data Master is the fifth tab of Pengaturan. Its lists sit behind the select "Daftar", so an administrator sees one list at a time. Jenis Kontrak has a page but no link.
- Who has it: the master data administrator (`master-data:manage`).
- Outcome: the administrator sees Data Master in the sidebar, picks a group, and sees every list of that group.
- Success signal: each of the eight lists opens from the sidebar in at most three clicks, with no typed URL.
- Non-goals: new lists, new fields, a setup wizard, a new visual style, a change to Struktur Organisasi, and a new permission key.
- Affected modules: `settings` (shell, routes, seven lists), `organization` (the Jenis Kontrak screen), `rbac` (two texts that name the old place).

Findings (the code before this change, `e3ad584`):
- The select "Daftar" holds seven lists (`apps/web/src/features/settings/settings-access.ts:31-39`).
- Jenis Kontrak is a static route (`apps/web/src/app/(application)/system-settings/master-data/contract-types.tsx:8` (moved to `apps/web/src/app/(application)/master-data/contract-types.tsx` in `6148d258`)). A link to it: not found in `apps/web/src`.
- Jenis Kontrak renders its own title inside the Pengaturan shell, so the page has two `h1` titles (`apps/web/src/features/organization/components/contract-type-list.tsx:67`, `apps/web/src/features/settings/components/settings-shell.tsx:21`).
- The assignment form reads `assignment_type`, `employee_type`, and `work_arrangement` together (`apps/web/src/features/organization/components/assignment-form-fields.tsx:26-31`). They form the group Penempatan.
- A location needs a company and a location type (`apps/api/migrations/00003_settings.sql:96-97`). Lokasi is therefore the last tab of its group.
- The sidebar supports a branch with children and the extra active paths `match` (`apps/web/src/components/layout/sidebar.config.ts:29`, `:111-115`).
- "Cari menu" matches item titles and `keywords` (`apps/web/src/components/layout/navigation-search.ts:21-32`).
- Settings is not on `origin/main` (checked 2026-12-23). No API link points to `/system-settings/master-data`.
- The parity gate needs an entry for a new route folder (`scripts/parity/allowlist.ts:5-9`, L567).
- The search text waits 500 ms before it reaches the URL (`apps/web/src/shared/hooks.ts:20-49`). The lists share one route component, so a waiting text can reach the next list. AC61 covers it.
- `usePageTitle` keeps the last title until the next call (`apps/web/src/components/providers/page-title.tsx:32-37`). Each page needs its own call.
- Development data: not read. No rule depends on it.
- Practice: side navigation groups related items and has at most three levels (SAP Fiori for Web 1.154, Side Navigation → Anatomy, https://www.sap.com/design-system/fiori-design-web/v1-154/ui-elements/side-navigation/usage; read in the local copy of the `sap-fiori` skill). DS-L06 sets the same limit.
- Practice: use tabs when views hold different object types (SAP Fiori for Web 1.154, List Report, https://www.sap.com/design-system/fiori-design-web/v1-154/page-types/floorplans/list-report-floorplan-sap-fiori-element/usage). A select hides its options until it opens (same edition, Select → When to Use, https://www.sap.com/design-system/fiori-design-web/v1-154/ui-elements/select/usage).

Coverage: C1 Clear (Q30). C2 Clear (BR38, BR40; no key changes). C3 Clear (non-goals above). C4 Clear (BR38–BR40, AC52–AC63). C5, C6, C9 N/A (no data or job change). C7 Clear (Q31, Q32; list mode stays as Q18). C8 Clear (AC53, AC57). C10 N/A (no new data). C11 Clear (affected modules above). C12 Clear (list names stay). C13 Clear (AC52–AC63).

Ready: 2026-12-23, user.

## Delta: Data Master import

Status: `implemented` ([`2026-12-23-master-data-import`](../../plans/2026-12-23-master-data-import.md); built and integrated at O7, QA deferred). Tier Full. Branch `feature/master-data-import`. Requirement of the user (2026-12-23): add CSV import to every module that can use it, use a queue when the work is heavy, show a loader in the frontend, and give a CSV template to download. The user decided to add the import to Data Master as a new feature.
Design scope: `product`. This README holds the shared rules (BR41–BR59). The lists that other modules own have their own rows: [`organization`](../organization/README.md) (Jenis Kontrak, BR27–BR30) and [`rbac`](../rbac/README.md) (Divisi, Posisi, BR9–BR12).
Platform: the import uses the shared platform on `staging` (PR #95; docs [`import-platform`](../import-platform/README.md)). It gives the Go packages `platform/csvimport` (reader, template writer, issues) and `platform/importrun` (the table `import_runs`, the chunk runner, the cleanup job), shared contract schemas, and web parts in `apps/web/src/components/import/`. This job writes no second parser, no second run store, and no second upload component. The mapping of the parts is in [`flow.md`](flow.md) → Delta: Data Master import.
Decisions of 2026-12-23 (user and ARC, binding for every import, `/tmp/next/import-common.md`): review before execute; execute processes only the valid rows; execute always runs in a River job; the preview runs in the request with the row cap; the run store is the table `import_runs` (preview kept 30 minutes, result 7 days; migration 00029 of the platform); a cell that starts with `+` or `-` is refused unless the column is a number or a phone; the review shows the row errors paged, 20 rows per page. The answers of the user to MQ1–MQ5 are in Clarifications.

### Import: problem and impact

- Problem: an administrator who sets up a deployment, or who moves data from a legacy system, adds each company, location, and list item by hand in a side panel. A deployment has tens of locations and dozens of list items.
- Who has it: the master data administrator (`master-data:manage`) and the account that keeps the organization structure (`system:division:manage`, `system:position:manage`).
- Outcome: the administrator downloads a template, fills it in a spreadsheet, uploads the CSV, sees each row checked, starts the import, sees a loader with progress, and reads a result with counts and the failed rows.
- Success signal: a file of 1,000 rows imports with no timeout and no second pass; running the same file twice makes no duplicate; a row that breaks a rule is named by its row number.
- Non-goals: XLSX; import of Jabatan (Role) and its permission keys (a privilege path, S14); deactivate, reactivate, or delete by import; import of an account, an employee, a contract, or an assignment; export that round-trips into the import; a second pipeline per list; a new permission key (MQ2).
- Affected modules and data: `settings` (companies, locations, five reference lists; one Settings parameter), `organization` (contract types), `rbac` (divisions, positions), `platform/csvimport` (shared parts), River worker (three job kinds), `apps/web` (an import page per list, a button on each tab). No new table of this job (the platform owns any run table).

### Import: codebase findings

- Master data lives in three modules, not one. Companies, locations, and the reference lists are in `settings` (`apps/api/internal/modules/settings/service_masterdata.go`). Contract types are in `organization` (`docs/modules/organization/api.md:19-21`). Divisions and positions are in `rbac` (`apps/api/internal/modules/rbac/service_division.go:180`, `service_position.go:59`), and their screen is Struktur Organisasi at `/settings`, not a Data Master tab (BR39; AC57 says `/master-data/positions` answers not found).
- A module never imports another module (`apps/api/internal/modules/doc.go`, A04). One import module that writes all tables would copy the create rules of three modules.
- The create rules already live in services: `CreateCompany` needs `company:access:all` (`service_masterdata.go:126-131`); `CreateLocation` needs a company in the actor scope and an active `location_type` item (`:326-385`); `CreateReferenceItem` checks the kind and the code format (`:539-585`); `CreateDivision` takes `lockDivisionTree`, checks the parent and the sibling name, and makes the slug (`service_division.go:180-216`); `CreatePosition` takes `lockPositionOrder`, checks the name, and sets the next rank (`service_position.go:59-94`).
- Keys: company `code` is unique (`00003_settings.sql:31`); location `(company_id, code)` is unique (`:98`); reference item `(kind, code)` is unique (`:71`); contract type `lower(name)` is unique (`00007_organization.sql`, `contract_types_name_lower_key`); division name is unique per parent, case-insensitive (rbac BR8); position name is unique only by the service lock (no database constraint, `service_position.go:106`).
- Divisions have no unique name across parents, so a bare parent name can be ambiguous (rbac BR8, AC11).
- The code of a company, a location, and a list item never changes after create (`UpdateLocation` comment; `UpdateReferenceItem` comment). The code is the natural key of an update.
- An `assignment_type` item has no use until Settings holds its priority (organization BR2).
- No import code exists in HRIS yet. Employee import is designed on `feature/employee-import` and is not merged; it uses a staging table and an approval, which master data does not need.
- Development data: not read. No rule here depends on it.

Practice (accessed 2026-12-23):
- Practice: validate and show errors per row before any write; run the load as a background job with progress. Source: the repo skill `import-pipeline` (preview → execute → status) [Certain for the repo rule]. External ERP practice was not searched in this session [Menebak that it agrees].
- Practice: a re-runnable load uses a natural key and "skip existing" or "update existing", so one file runs twice with no duplicate. Source: PostgreSQL `INSERT … ON CONFLICT`, <https://www.postgresql.org/docs/current/sql-insert.html> [Certain].
- Practice: CSV cells that start with `=`, `+`, `-`, `@`, tab, or CR can run as a formula when a spreadsheet opens a later export. OWASP CSV Injection, <https://owasp.org/www-community/attacks/CSV_Injection> [Certain].

Recommendation: each owner module imports its own lists, with its own routes and one River job kind, on the shared platform. One mode per file: `skip` (default) or `update`, for the lists that have a code key; divisions and positions are create-only. The import never changes `active`. The job always runs in the queue.

### Import: business rules

Terms: a "list" is one of the ten master data lists of BR39 plus divisions and positions. A "key" is the natural key that matches a row to a record. A "row error" stops that row only.

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| BR41 | One import is one CSV file for exactly one list. The list comes from the page where the import starts. The file is UTF-8 (a byte-order mark is allowed), has one header row, and uses a comma or a semicolon. No other file type is accepted. The header names are the columns of `api.md` → Import columns; an unknown, missing, or repeated header answers 400 and names the header. A header such as `active`, `id`, or `deleted_at` is unknown (mass assignment). | User requirement 2026-12-23; `import-pipeline`; platform | platform reader + service | planned |
| BR42 | Execute always runs in a River job, also for a small file. There is no synchronous write path; only the preview (parse and checks) runs in the request, bounded by the row cap. The state is `queued`, `active`, `completed`, or `failed`, with a progress value of 0 to 100. The page polls the status every second and shows a loader with the progress until the state is `completed` or `failed`. | User requirement 2026-12-23 (queue, loader); `import-pipeline` anti-pattern "bulk insert in the request" | River worker | planned |
| BR43 | A file has at most `master_data.import.max_rows` data rows. The value is a Settings parameter (global scope, integer, seed 1,000, range 1 to 5,000). The file size limit is the fixed limit of the platform (S06). A file over a limit answers 413 before any row check, and no preview exists. | User requirement ("limits as parameters"); S06 | service | planned |
| BR44 | The template download returns a CSV file with the header row of the list and one comment row `#CONTOH` with made-up values (`csvimport.ServeTemplate`). The file has a byte-order mark and CRLF line ends. The header is the same ordered list that the validator reads (`csvimport.Spec`). The comment row is not data and does not count (platform BR5, BR9). The download needs the same key as the import and writes no activity line. | User requirement; `import-pipeline` | service + contract | planned |
| BR45 | A key matches a row to a record. Mode `skip` (default): a row whose key exists is not written and counts as `skipped`. Mode `update`: a row whose key exists updates the columns of its list (`api.md` → Import columns) and counts as `updated`. A row whose key is new creates a record and counts as `created`. Companies, locations, the five reference lists, and contract types have both modes. Divisions and positions have no mode: an existing name is `skipped`. | Design (MQ5) | service | planned |
| BR46 | In mode `update`, a column that is empty keeps the stored value; the import never clears a value. The import never changes a key, the company of a location, or `active`. A required column that is empty makes a row error when the key is new. When the key exists, an empty cell keeps the stored value (AC67). | Design | service | planned |
| BR47 | The import never deactivates, reactivates, or deletes a record, and the file has no `active` column. A new record is active. The administrator deactivates or deletes a record on the list (BR31). | Task rule of the user's coordinator (2026-12-23) | service + contract | planned |
| BR48 | A reference in a row uses a code or a name, never an id: `company_code` (a company in the access list of the actor), `location_type_code` (an active item of the kind `location_type`). A reference that does not exist, is out of scope, or is inactive gives one row error that does not tell which of the three it is (S05). | Design; ADR 0035; BR32 | service | planned |
| BR49 | A row follows the rules of the manual create and update of its list (code format, name length, time zone, name uniqueness, slug, locks). The import calls the same service functions, with the chunk transaction. It owns no second copy of a rule. A row that the manual form refuses with 422 or 409 is a row error with the same text. | Coding guideline 3 (DRY) | service | planned |
| BR50 | Preview is the review step. It parses the file in the request (bounded by BR43), checks every row, and checks the keys and the references with batched queries (`= ANY($1)`, D09). It reports `total_rows`, `valid_rows`, `error_rows`, `warning_rows`, the counts of valid rows by action (create, update, skip), the first 200 row issues with row number, column, code, and severity (the exact total too), and at most 10 sample rows. A key that appears twice in the file makes the second row an error. A key that already exists is a warning `KEY_EXISTS` (the action depends on the mode chosen at execute). The preview writes no master data row. It stores the run in `import_runs` (state `previewed`, 30 minutes) with the valid rows only as payload, owned by the uploader. | Decision 2026-12-23; `import-pipeline`; D09; platform BR8, BR10, BR15 | service | planned |
| BR51 | Execute processes only the valid rows. A row with an error in the review is never written, and the uploader can fix the file and upload again instead. The worker reads the payload from `import_runs`, resolves the references again for each chunk, writes chunks of at most 500 rows (`importrun.RunChunks`: one `db.InTx` per chunk, with the progress update in the same transaction), and a retry resumes at the next chunk. A reference that vanished between preview and execute makes that row `failed` with a fixed code. A key that another writer created in the meantime counts as `skipped`. The result of a `completed` run holds `created`, `updated`, `skipped`, `failed`, and `rejected` (= `error_rows` of the review), and the issues of the `failed` rows (first 200). When the job fails after its last attempt, the run is `failed` with a fixed `failed_code` (`INTERNAL` or `INVALID_PAYLOAD`), the result is empty, and the chunks that were already committed stay written; a new upload in mode `skip` finishes the load with no duplicate. A `failed` run stays in `import_runs` for 7 days (platform BR16), so its status stays readable and a repeat execute of its id answers 409. This differs from a run that is gone (deleted by the cleanup job, or never made): its status and execute answer 404, and a job that starts on a gone run cancels and writes nothing. | Decision 2026-12-23 (valid rows only); MQ5 answer; `import-pipeline` (J04, J06, D03, D09); platform BR13 | River worker | planned |
| BR52 | The execute handler runs `Store.Enqueue` (`previewed` → `queued`), `Jobs.InsertTx`, and the activity line in one transaction (platform BR11). If one step fails, the whole transaction rolls back: the run stays `previewed`, the reply is 500, and the same `import_id` can be executed again until it expires. After a commit the run is `queued`, and a second execute of the same `import_id` answers 409 in every later state (`queued`, `active`, `completed`, `failed`); the job is unique by `import_id` as the second guard. Imports of one list or of different lists may run at the same time: each chunk takes the same locks as the manual write, for one transaction (`flow.md`), and `ON CONFLICT` makes a key race safe. There is no one-run-per-list rule. | J03; platform BR11 | `importrun.Store.Enqueue` + unique args | planned |
| BR59 | Execute is a separate, explicit action after the review. The page shows it only on the Pratinjau step. It is disabled when `valid_rows` is 0. Its confirm dialog names both counts, with the shared wizard text: "Impor <n> baris valid? <m> baris tidak valid tidak akan diimpor." One mapping of the execute reply, in check order: unknown `import_id`, another owner, another module or list, or a run that was never made by a preview: 404; the run is not `previewed` (already `queued`, `active`, `completed`, or `failed`): 409; the preview expired (`expires_at` passed): 400 `IMPORT_PREVIEW_EXPIRED`; the run has 0 valid rows (platform `ErrNoValidRows`): 400 with the platform code for no valid rows. A `previewed` run is a valid review state, so the status of a `previewed` run is 404 (platform BR12) and the execute of it succeeds. A `failed` or `completed` run is kept 7 days: its execute answers 409 and its status is readable; after the cleanup job removed it, both answer 404. A `previewed` run past `expires_at` answers 400 until the cleanup job removes it, then 404. | Decision 2026-12-23 (review before execute); platform BR11, BR12, BR21 | service + web | planned |
| BR53 | No new permission key. A route needs the key that the manual write of its list needs, plus the company rule: companies, locations, reference lists, and contract types need `master-data:manage`; the companies import also needs `company:access:all` (BR27); a location row needs its company in the access list of the actor (BR26); divisions need `system:division:manage`; positions need `system:position:manage`. The template, preview, execute, and status routes of a list all use that key. | `backend-auth`; BR27; MQ2 | `RequirePerm` + service | planned |
| BR54 | Preview and status are visible only to the uploader. Another account, also with the same key, gets 404. | S05 | service | planned |
| BR55 | Execute writes one activity line when it enqueues (list, mode, row counts) and the worker writes one line when it finishes (the five counts). Neither line holds a cell value. The line of a manual create is not repeated per row. | S02; Clarification A-LOG | service | planned |
| BR56 | A cell that starts with `=`, `@`, a tab, or a carriage return is a row error `FORMULA_CHARACTER` (platform `CheckRow`). A cell that starts with `+` or `-` gets the same error unless the column is a number or a phone; no Data Master list has such a column, so every `+` or `-` start is refused here. It protects the later export of the same data. | OWASP CSV Injection | platform | planned |
| BR57 | Each Data Master tab shows a secondary action "Impor CSV" beside its primary action. It shows only for an actor who holds the key of BR53 for that list. The button opens the import page of the list. `<Can>` and the route guard are UX only; the API decides. | `ui.md` → Import | web (UX) | planned |
| BR58 | After the state `completed` or `failed`, the page shows the result and invalidates the list queries once per `import_id`. An `assignment_type` import that created at least one record shows the notice "Tipe penempatan baru belum bisa dipakai sampai prioritasnya diisi di Pengaturan" (organization BR2). | `import-pipeline` (FD05) | web | planned |

### Import: acceptance criteria

| ID | Rule | Given / when / then | Screen | Covered by |
|---|---|---|---|---|
| AC62 | BR57 | Given an account with `master-data:manage` only, when it opens `/master-data/locations`, then the button "Impor CSV" shows beside "+ Tambah Lokasi". On `/master-data/companies` the button is absent, because the account lacks `company:access:all`. | `/master-data/$list` | component test |
| AC63 | BR44 | Given the list `locations`, when the administrator downloads the template, then the first row is `company_code`, `code`, `name`, `location_type_code`, `time_zone` in this order, the second row starts with `#CONTOH`, the file starts with a byte-order mark, the line ends are CRLF, and no activity line exists. | `/master-data/import/$list` | service test + UI test |
| AC64 | BR43 | Given `master_data.import.max_rows` = 1,000, when a file has 1,001 data rows, then the reply is 413 and no preview exists. A file of 1,000 rows is accepted. | `/master-data/import/$list` | service test |
| AC65 | BR45 | Given company `MDL` exists and `FLB` does not, when a file with both codes runs in mode `skip`, then `FLB` is created, `MDL` is not changed, and the result says created 1, skipped 1. | `/master-data/import/companies` | service test |
| AC66 | BR45, BR47 | Given an inactive company `MDL`, when a file with `MDL` and a new `legal_name` runs in mode `update`, then the legal name changes, the company stays inactive, and the result says updated 1. | `/master-data/import/companies` | service test |
| AC67 | BR46 | Given location `JKT` with the time zone `Asia/Jakarta`, when a row of mode `update` has an empty `time_zone`, then the time zone stays. A row with an empty `name` for a new code is a row error. | `/master-data/import/locations` | service test |
| AC68 | BR48, BR54 | Given actor A with company X only, when a location row names the code of company Y, then the row error is the same text as for an unknown company code, and no location is written. | `/master-data/import/locations` | service test |
| AC69 | BR48 | Given the location type item `HQ` is inactive, when a location row uses `HQ`, then the row has an error. | `/master-data/import/locations` | service test |
| AC70 | BR50 | Given a file where the key `JKT` of company X appears in rows 2 and 5, when the preview runs, then row 2 is valid and row 5 has an error that names row 2. | `/master-data/import/locations` | service test |
| AC71 | BR49 | Given a location row with the time zone `Mars/Base`, then the preview shows the same message as the manual form, and a code `jkt` in lower case is a row error like in the manual form. | `/master-data/import/locations` | service test |
| AC72 | BR51 | Given a valid preview with 3 location rows, when company Y is deleted before the job runs, then the rows of Y are `failed`, the others are `created`, and the result lists the failed rows. | `/master-data/import/locations` | job test (held write) |
| AC73 | BR50, BR51 | Given a preview with 2 valid rows and 1 row error, when the administrator executes, then 2 records exist, the result says rejected 1, and the row with the error is not written. The preview said valid 2, errors 1. | `/master-data/import/$list` | service test |
| AC74 | BR52, BR59 | Given an import of `locations` is `queued`, when a second execute of the same `import_id` arrives, then the reply is 409 and one job exists. Two parallel executes of one `import_id` make one job. Executes of two different `import_id` of one list are both accepted. | `/master-data/import/$list` | service test |
| AC75 | BR54 | Given actor A uploaded a preview, when actor B with the same key reads its preview or status, then the reply is 404. | – | service test |
| AC76 | BR41 | Given a file with the header `active`, when it is uploaded, then the reply is 400 and names `active`. A file with a missing required header answers 400 and names it. | `/master-data/import/$list` | service test |
| AC77 | BR53 | Given an account without `master-data:manage`, when it calls the template, preview, execute, or status route of a settings list, then each reply is 403 (401 without a session). An account with `master-data:manage` and without `company:access:all` gets 403 on the companies routes. | – | route test |
| AC78 | BR42 | Given an import in the state `active` with progress 40, when the page polls, then the page shows a progress bar at 40 and a loader label. At `completed` the polling stops and the result shows. | `/master-data/import/$list` | UI test |
| AC79 | BR58 | Given a `completed` import of `work-arrangements`, then the list query of that list refreshes once. Given an `assignment-types` import that created 2 items, then the notice of BR58 shows. | `/master-data/import/$list` | UI test |
| AC80 | BR55 | Given an import that created 3 records, then one activity line exists at enqueue and one at finish, and neither holds a cell value. | – | service test |
| AC81 | BR45 | Given the same file runs twice in mode `skip`, then the second result says created 0 and skipped = the row count; no record is duplicated. | `/master-data/import/$list` | service test |
| AC82 | BR56 | Given a text cell `=cmd()`, then the row is a row error. | `/master-data/import/$list` | service test |

| AC83 | BR59 | Given a preview with 112 valid rows and 8 rows with errors, when the administrator presses "Jalankan Impor", then a confirm dialog says "Impor 112 baris valid? 8 baris tidak valid tidak akan diimpor." and nothing is written before the confirm. With 0 valid rows the button is disabled. | `/master-data/import/$list` | UI test |
| AC84 | BR59 | Given the cases in check order, when execute is called: an unknown id, an id of account B, or an id of another list answers 404; a run in `queued`, `active`, `completed`, or `failed` answers 409; a `previewed` run past `expires_at` and not yet cleaned answers 400 `IMPORT_PREVIEW_EXPIRED` (404 after the cleanup job deleted it); a `failed` or `completed` run within its 7 days answers 409 on execute and its status is readable; a `previewed` run that is expired and has 0 valid rows answers 400 `IMPORT_PREVIEW_EXPIRED` (the expiry check comes before the valid-rows check, BR59); a `previewed` run that is not expired and has 0 valid rows answers 400 (`ErrNoValidRows`); a valid `previewed` run answers 202. The status of a `previewed` run is 404. | – | service test |
| AC86 | BR52 | Given a forced error in `Jobs.InsertTx`, when execute is called, then the reply is 500, the run is still `previewed`, no job and no activity line exist, and a second execute of the same `import_id` answers 202. | – | service test (forced error) |
| AC87 | BR51, BR52 | Given a job whose last attempt fails after chunk 1 of 2, then the run is `failed` with `failed_code` `INTERNAL`, chunk 1 stays written, the status of the kept run is readable with the empty result, an execute of the same `import_id` answers 409 (404 only after the cleanup job removed the run after 7 days), and a new upload and execute in mode `skip` creates the rest with no duplicate. | `/master-data/import/$list` | job test with a forced error |
| AC88 | BR53, BR57 | Given an account with `master-data:manage` and without `company:access:all`, when it opens `/master-data/import/companies` directly, then the route refuses (redirect as AC53), and the four company import routes each answer 403. With `company:access:all` the page opens. | `/master-data/import/companies` | route test + route test (API) |
| AC85 | BR50 | Given a file with 45 row issues, then the review table shows 20 rows per page with a pager (3 pages) and the count line "45 masalah" (the line "Menampilkan {loaded} dari {total} masalah" shows only when the API sent fewer issues than the total; platform BR8); given 450 issues, it shows the first 200 and "Menampilkan 200 dari 450 masalah". Given a key that exists, the row has the warning `KEY_EXISTS`, is counted in `valid_rows`, and shows "Peringatan". | `/master-data/import/$list` | UI test + service test |

QA scope: black box AC62–AC88 plus the shared cases of `.agents/skills/import-pipeline/references/tests.md`; white box BR41–BR59. The job `master-data-import` adds these to AC1–AC61 and BR1–BR40.

### Import: abuse cases

| ID | Case | Attack | Expected result | Rule | Test | Status |
|---|---|---|---|---|---|---|
| AB13 | Mass assignment | A column `active`, `id`, `company_id`, or `deleted_at` in the file | 400 with the header name | BR41, BR47 | AC76 | planned |
| AB14 | Cross-company import | HR of company X puts a location row for company Y | The same row error as an unknown code; nothing written | BR48 | AC68 | planned |
| AB15 | Company by a company admin | An account without `company:access:all` imports companies | 403 on every route | BR53 | AC77 | planned |
| AB16 | Formula cell | A name starts with `=` and a later export opens in a spreadsheet | Row error | BR56 | AC82 | planned |
| AB17 | Preview theft | Account B reads the preview or status of account A | 404 | BR54 | AC75 | planned |
| AB18 | Double execute | The user clicks Execute twice, or two tabs execute one `import_id` | One job; the second call answers 409 | BR52, BR59 | AC74, AC84 | planned |
| AB19 | Oversized file | A 2 GB file, or 10 million rows | 413 before row checks; the request body limit stops the upload | BR43 | AC64 | planned |
| AB20 | Privilege path by Jabatan | A file tries to create a Jabatan (Role) with permission keys | No such list or column; the import has no Role | Non-goals | – | planned |

### Import: coverage

C1 Clear. C2 Clear (BR53, MQ2 answered). C3 Clear. C4 Clear (BR41–BR59, AC62–AC88). C5 Clear (BR45–BR47). C6 Clear (the four job states, BR42). C7 Clear (MQ3 answered; page, not dialog, in `ui.md`). C8 Clear (AB13–AB20). C9 Clear (River, BR42, BR52). C10 Clear (BR43, S06). C11 Clear. C12 Clear (terms: "impor", "templat", "dilewati", "ditolak", "gagal"). C13 Clear (AC62–AC88).

### Import: clarifications

Session 2026-12-23:
- A1 (user requirement, verbatim in the job brief): CSV import for every module that can use it; a queue when heavy; a loader in the frontend; a downloadable CSV template. The user decided to add Data Master import as a new feature.
- A2 (decision of the user's coordinator for this job): per list, decide create only or create and update, the parent references, and that deactivation is not by import. The answers are BR45–BR48.
- A-LOG ASSUMPTION: the activity log holds one summary line per execute and one per finish, not one line per row (BR55). A manual create writes one line per record. (decided by MQ4).
- ASSUMPTION: header names are lower-case snake case like the employee import columns, and the reader compares them without regard to case. [Menebak]
- ASSUMPTION: the row limit seed is 1,000 and its range is 1 to 5,000. About 350 employees exist today; a master data file with more than 1,000 rows is not expected. [Menebak]
- ASSUMPTION: the import page is a page, not a dialog, because the review needs the width for the summary, the sample rows, and the issue table (`ui.md` → Screen design decisions). The start bundle can change it.
- MQ1 → A (user, via the coordinator, 2026-12-23): a division row names its parent with `parent_path`.
- MQ2 → A (user): no new permission key; an import uses the key of the manual write of its list (BR53).
- MQ3 → A (user): divisions and positions are imported from Struktur Organisasi (`/settings`), not from Data Master tabs.
- MQ4 → A (user): two summary activity lines per import (BR55); the A-LOG assumption above is now a decision.
- MQ5 → A (user): execute writes the valid rows after the review, and reports the rejected rows (BR51, BR59).
- Decision 2026-12-23 (user and ARC, `/tmp/next/import-common.md`): review before execute (BR50, BR59); execute processes only valid rows and the confirm text names both counts (BR59); execute always runs in a River job and the preview runs in the request (BR42); the run store is Postgres `import_runs`, preview kept 30 minutes and result 7 days (BR50, `flow.md`); a `+` or `-` start is refused unless the column is a number or a phone (BR56); the review table is paged, 20 rows per page (AC85); the platform migration is 00029 (this job adds none).
- Change of design from the platform (2026-12-23): the preview cache is the table `import_runs` through `platform/importrun`, not a Redis cache. The rule "one run per list" is removed (BR52): the platform execute is unique by `import_id`, and the chunk locks and `ON CONFLICT` already make parallel runs safe.

## Delta: name tidy-up parameter (implemented, job `name-tidy-up`, rules in [`employee`](../employee/README.md) → Name tidy-up delta)

The job registers one parameter in `platform/hrsettings` (new file `hrsettings_name_tidy.go`, like the calendar and privacy files). It has the global level only, is not sensitive, and has no approval flow. The value is read on the business date of the caller. The editor is the tab "Perapian Nama" (below), not the generic version form.

| Key | Owner module | Value type | Schema (limits) | Scope levels | Sensitive | First value | Status |
|---|---|---|---|---|---|---|---|
| `name_tidy.rules` | `settings` | object | `fixed_words`: up to 200 strings of 1 to 30 characters with no white space or control character; `short_capitals_max_letters`: integer 0 to 10 (exact schema: `employee/data.md` → Name tidy-up) | global | no | `{"fixed_words":["bin","binti","van","de","al"],"short_capitals_max_letters":3}` | implemented |

| ID | Rule | Source | Status |
|---|---|---|---|
| BR-NT1 | The Settings shell has a tab "Perapian Nama" at `/system-settings/name-tidy` with the guard `settings:read`. The page saves through the existing version route; Settings gets no new endpoint, key, or table. A save needs `settings:manage` and `company:access:all` (BR27) | employee BR71, DQ1 | implemented |
| BR-NT2 | The Settings reader resolves `name_tidy.rules` for the five write paths and the two imports of the employee delta. The employee import reads the rules once at upload (`employee/import_stage.go:327`), and its publish job uses the staged value. The position import reads them at the preview (`rbac/import_job.go:185`) and again when the execute job starts (`rbac/import_job.go:372`); the parameter appears in the generic list like any other, with its Indonesian name and description | employee BR71, BR74 | implemented |

Screen: [`employee/ui.md`](../employee/ui.md) → Name tidy-up page. The tab row of the shell: `ui.md` → Delta "Tab Perapian Nama". AC: AC169, AC175, AC176 of the employee README.

## Open questions

None for the design. MQ1–MQ5 are answered (Clarifications). The start bundle still asks the execution mode and the executors (`feature-plan` step 7). `Ready` is not recorded here; the user gives it.

