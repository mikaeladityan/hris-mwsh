# Activity log

Status: implemented; retention change implemented ([2026-11-24-data-retention](../../plans/2026-11-24-data-retention.md), branch `bugfix/data-retention`, Full); bounded list count implemented ([2026-11-25-activity-log-bounded-count](../../plans/2026-11-25-activity-log-bounded-count.md), branch `feature/activity-log-bounded-count`, Full)
Owner modules: backend `apps/api/src/modules/application/activity-log/` and `apps/api/src/queues/activity-log.*.ts`,
contract `packages/shared/src/activity-log/`, frontend `apps/web/src/features/activity-log/`
Base path: `/api/app/activity-logs`
Decision record: [`0012-data-retention`](../../architecture/0012-data-retention.md)
Design: [ui.md](ui.md), [api.md](api.md), [data.md](data.md), [flow.md](flow.md)
Plans: [2026-11-24-data-retention](../../plans/2026-11-24-data-retention.md), [2026-11-25-activity-log-bounded-count](../../plans/2026-11-25-activity-log-bounded-count.md)
Legacy docs (history): `apps/api/docs/application/activity-log/`

## Purpose

The activity log is the audit trail of HRIS. `src/lib/activity-logger.ts` appends one row per
mutation (S02). Admins read and filter it. This change keeps a rolling window of 365 days: a daily
job deletes older rows, and no job or user can delete newer rows.

## Problem and impact

The plan holds the discovery record: [plan → Discovery](../../plans/2026-11-24-data-retention.md#discovery)
(problem, findings with sources, weak points, coverage). In short: a semiannual job truncates the
whole table, and the manual clean can delete any row. Both break the audit trail.

Bounded list count (#441): [plan → Discovery](../../plans/2026-11-25-activity-log-bounded-count.md#discovery). In short: every list request
counts all matching rows (5,000,000 rows → list p95 729.9 ms at concurrency 25,
`docs/benchmarks/2026-11-25-large-data.md`), and the list order has no tie-breaker.

## Actors and permissions

| Actor | Can | Permission key | Scope (S05) | Status |
|---|---|---|---|---|
| Holder of the read key | Read and filter the log | `activity_log:read` | all rows | implemented |
| Holder of the clean key | Start a manual clean of rows older than N days (N >= 365) and read its status | `activity_log:clean` | all rows | implemented |
| Worker (system) | Delete rows older than 365 days daily | – (`system@system.local`) | all rows | implemented |

## Scope

In scope:
- The daily retention job, the removal of the semiannual wipe, and the manual clean limit.

Out of scope:
- What the log records (S02 is unchanged).
- Archive to S3 or cold storage (no requirement; UU PDP Pasal 43(1)(a) favors deletion).
- `suspicious_activities` (no writer; plan NOTES item 4).

## Business rules

Plan IDs are kept, so the plan, the tests, and the QA report use one numbering.

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| BR1 | The system keeps every activity log row whose `created_at` is within the last 365 days | user 2026-11-24 | job + shared schema | implemented |
| BR2 | A daily job at 03:00 WIB deletes every activity log row older than 365 days, in batches of 1000. It takes `activity-log:clean:lock`; a run that finds the lock held skips | Q2 | job + service | implemented |
| BR3 | The daily job writes one `CLEAN` row as `system@system.local` only when it deleted one or more rows | Q2 | job | implemented |
| BR4 | No job deletes the whole activity log. The code has no wipe, and the worker bootstrap removes the semiannual `wipe` repeatable entry from Redis | user 2026-11-24 | job bootstrap + processor | implemented |
| BR5 | The manual clean accepts only `mode: "olderThan"` with `days >= 365`; it refuses `mode: "all"`, `days < 365`, and `days > 36500` with 422 `VALIDATION_ERROR` (the maximum keeps the cutoff a valid date; CODE review be r1 a-F2) | Q1 | shared schema | implemented |
| BR6 | The clean dialog offers only "older than N days": presets 365, 730, 1095 and a custom value of at least 365 | Q1, D2 | form | implemented |
| BR7 | The activity log list orders rows by `created_at` newest first, then by `id` highest first | #441; D10 | service | implemented |
| BR8 | A list request without a `search` or `email` filter counts at most `MAX_LIST_WINDOW + 1` (10,001) matching rows. With a `search` or `email` filter, the count reads every match through the trigram index, with no row limit | #441; Q2 2026-11-25; ADR 0013; T14 decision 2026-11-25 (user: hybrid) | service | implemented |
| BR9 | When more than 10,000 rows match, the response marks the total as capped. At 10,000 rows or fewer, the total is exact and not capped | Q2 2026-11-25 | service + `@hris/shared` | implemented |
| BR10 | A capped list shows "10.000+" as its total and the window info text. `total_capped` decides it for every `take`; the screen does not derive it from `total`. An exact total shows as before | Q2 2026-11-25; DESIGN r1 F1 | web list | implemented |
| BR11 | The list stays paged: the user can open any page inside the window | Q3 2026-11-25 | web list | implemented |
| BR12 | Every filter applies to the rows and to the count in the same way | #441 | service | implemented |

## Acceptance criteria

| ID | Rule | Given / when / then | Screen | Covered by |
|---|---|---|---|---|
| AC1 | BR1, BR2 | Given rows at now−364 d and now−366 d, when the daily job runs, then the 364-day row stays and the 366-day row is gone | - | service test |
| AC2 | BR2 | Given 2 500 rows older than 365 days, when the job runs, then it deletes 2 500 rows in 3 batches (1000 + 1000 + 500) | - | service test |
| AC3 | BR2 | Given another holder of `activity-log:clean:lock`, when the daily job runs, then it deletes no row and reports `skipped` | - | processor test |
| AC3b | BR2 | Given a queued manual `clean` job whose controller lock expired and another token holds the lock, when the job starts, then it deletes no row and reports `skipped`; with an empty lock, it takes the lock and runs | - | processor test |
| AC3c | BR2 | Given a run that deleted one batch, when its lock is taken by another token before the next batch, then the run stops, reports `interrupted` with the rows deleted so far, and deletes no further batch | - | processor test |
| AC4 | BR3 | Given 0 rows older than 365 days, when the daily job runs, then no `CLEAN` row is written | - | processor test |
| AC5 | BR3 | Given 3 rows older than 365 days, when the daily job runs, then one `CLEAN` row by `system@system.local` names 3 deleted rows | - | processor test |
| AC6 | BR4 | Given the old `wipe` repeatable entry (`0 3 1 1,7 *`, `Asia/Jakarta`) and its delayed job in Redis, when the worker bootstrap runs, then Redis holds only the daily entry and no delayed `wipe` job | - | Redis test |
| AC7 | BR4 | Given a stale job named `wipe` arrives, when the processor runs, then it deletes no row and fails as an unknown job | - | processor test |
| AC8 | BR5 | Given a token with `activity_log:clean`, when it sends `{ mode: "olderThan", days: 365 }`, then the API answers 202 with a `jobId` | `/activity-log` clean dialog | route test |
| AC9 | BR5 | Given the same token, when it sends `{ mode: "olderThan", days: 364 }`, then the API answers 422 `VALIDATION_ERROR` | - | route + shared test |
| AC10 | BR5 | Given the same token, when it sends `{ mode: "all" }`, then the API answers 422 `VALIDATION_ERROR` | - | route + shared test |
| AC11 | BR6 | Given the clean dialog opens, then it shows no "Semua log" option, presets 365, 730, and 1095 hari, and a custom value below 365 shows "Minimal 365 hari"; "Bersihkan" opens a ConfirmDialog "Hapus log lebih lama dari N hari?", and only its confirm sends the request | `/activity-log` clean dialog | UI test + QA black box |

| AC12 | BR7 | Given rows id 10, 11, 12 with the same `created_at` and `take=2`, when page 1 and page 2 load, then page 1 is [12, 11] and page 2 is [10] | - | service test |
| AC13 | BR7 | Given 5 rows and `take=2`, when page 3 loads, then it holds 1 row; when page 4 loads, then it holds 0 rows and the total is 5 | - | service test |
| AC14 | BR7 | Given page 1 loaded with `take=2` over rows [12, 11, 10], when row 13 is written and page 2 loads, then page 2 is [11, 10]: row 11 at the page edge repeats (offset paging; no row is skipped by an insert) | - | service test |
| AC15 | BR7 | Given page 1 loaded with `take=2` over rows [12, 11, 10, 9], when the retention job deletes row 9 and page 2 loads, then page 2 is [10] | - | service test |
| AC16 | BR8, BR9 | Given 10,001 rows match, when the list loads, then `total` is 10,000 and `total_capped` is true | - | service test |
| AC17 | BR9 | Given exactly 10,000 rows match, when the list loads, then `total` is 10,000 and `total_capped` is false | - | service test |
| AC18 | BR9 | Given no row matches, when the list loads, then `items` is empty, `total` is 0, and `total_capped` is false | - | service test |
| AC19 | BR12 | Given 20,000 rows where 30 have `activity = LOGIN`, when the list loads with `activity=LOGIN`, then `total` is 30 and `total_capped` is false | - | service test |
| AC26 | BR12 | Given 20,000 rows where 30 match each filter, when the list loads with `search`, then with `email`, then with `date_from` and `date_to`, then for each filter `total` is 30, `total_capped` is false, and every returned row matches it | - | service test (one case per filter) |
| AC20 | BR8 | Given 5,000,000 rows in the `bench:large` fixture, when the activity log flow runs without a text filter, then the count statement processes at most 10,001 rows; with `search` or `email`, the count plan uses the trigram index (Bitmap Index Scan), not the primary key; on the same data, filters, and hardware as the baseline | - | benchmark rerun |
| AC27 | BR8, BR9 | Given 10,001 rows whose `description` contains one needle, when the list loads with `search` = that needle, then `total` is 10,000 and `total_capped` is true | - | service test |
| AC21 | BR10, BR11 | Given a capped response with `take=20`, when the list renders, then the footer reads "Menampilkan 1-20 dari 10.000+", the window info text shows, and "Halaman terakhir" opens page 500 | `/activity-log` | UI test + QA black box |
| AC24 | BR10, BR11 | Given a capped response with `take=30`, when the list renders, then the footer reads "Menampilkan 1-30 dari 10.000+", the window info text shows, and "Halaman terakhir" opens page 333 | `/activity-log` | UI test |
| AC25 | BR10, BR11 | Given a capped response with `take=500`, when the list renders, then the footer reads "Menampilkan 1-500 dari 10.000+", the window info text shows, and "Halaman terakhir" opens page 20 | `/activity-log` | UI test |
| AC22 | BR10 | Given an exact total of 25 with `take=20`, when the list renders, then the footer reads "Menampilkan 1-20 dari 25" and no window info text shows | `/activity-log` | UI test |
| AC23 | - | Given no token, the list answers 401; given a token without `activity_log:read`, it answers 403 | - | route test |

QA scope (retention): report needed: black box AC8–AC11, white box BR1–BR6.
QA scope (bounded count): report needed: black box AC21–AC25, white box BR7–BR12.

## Abuse cases

| ID | Case | Attack | Expected result | Rule | Test | Status |
|---|---|---|---|---|---|---|
| AB1 | Erase own trail | A holder of `activity_log:clean` cleans rows of the last days | 422 `VALIDATION_ERROR`; no row deleted | BR5 | AC9 | implemented |
| AB2 | Bypass the dialog | A client posts `{ mode: "all" }` or `days: 1` directly | 422 from the `@hris/shared` schema on the server | BR5 | AC10 | implemented |
| AB3 | Parallel cleans | The daily job and a manual clean run at the same time | One holds the lock; the job skips, the manual clean answers 409 `CONFLICT` | BR2 | AC3 | implemented |
| AB4 | Stale wipe | A delayed `wipe` job is still in the queue at deploy | It deletes nothing | BR4 | AC6, AC7 | implemented |
| AB5 | Count flood | Many parallel list requests without a filter on a large table | Each request counts at most 10,001 rows | BR8 | AC20 | implemented |
| AB6 | Deep page | `page × take` above 10,000 | 422 `VALIDATION_ERROR` (ADR 0013) | – | shared window test | implemented |

No model of this module belongs to a scope, so the AB4 cross-scope row of the template does not apply (S09).

## SOP decisions

| Rule | Decision | Reason |
|---|---|---|
| D11 | Hard delete of rows older than 365 days by a daily repeatable job, batches of 1000 | Rolling window (user); neighbors use the same batch (`auth/cleanup/cleanup.service.ts:4`) |
| J09 | Repeatable job with a fixed `jobId` and `tz: "Asia/Jakarta"`; the bootstrap removes the legacy `wipe` entry by name | A new pattern is a new entry; the old one stays in Redis (ADR 0012) |
| H06 | Breaking change of `RequestActivityLogSchema`: `mode: "all"` and `days < 365` are refused | Business rule BR5; the web app ships in the same release and is the only client |
| H06 | Additive optional field `total_capped` in `ResponseActivityLogListSchema` (the API always sends it; the web reads a missing value as `false`); `total` keeps its type and is at most 10,000 | Design Q-D1 2026-11-25; the schema is not `.strict()`, and the web app is the only client |
| D10 | Stable order `created_at desc, id desc`; count bounded by the list window when no text filter is set | #441; ADR 0013 |
| D02 | With `search` or `email`, the count has no `take`: Prisma renders `count({ take })` as `ORDER BY id LIMIT`, and the planner then scans the primary key instead of the trigram index (email at 5M: 262 ms bounded vs 156 ms unbounded) | T14 plan evidence `docs/benchmarks/2026-11-25-activity-log-bounded-count/plans/count-variants.out`; user 2026-11-25 |
| D02 | No new index, pending the plan check of `data.md` → List read rules. A filter group whose new plan adds a full Sort that the `created_at`-only order does not have stops the plan: an index is a migration and goes to the user | #441 constraint "do not add indexes without the query plan"; DESIGN r1 F2 |

## Coverage

See [plan → Discovery → Coverage](../../plans/2026-11-24-data-retention.md#coverage): every category is Clear.

## Clarifications

See [plan → Discovery → Clarifications](../../plans/2026-11-24-data-retention.md#clarifications).
Design session 2026-11-24: D2 → presets 365, 730, 1095 hari and a custom value of at least 365 (user).

Bounded list count: [plan → Discovery → Clarifications](../../plans/2026-11-25-activity-log-bounded-count.md#clarifications) (Q1–Q5, ASSUMPTION A1).
Design session 2026-11-25: Q-D1 → the response keeps `total` (at most 10,000) and adds `total_capped: boolean` (user).

## Ready

Ready: 2026-11-24, user (plan → Discovery → Ready).
Ready (bounded list count): 2026-11-25, user ([plan → Discovery → Ready](../../plans/2026-11-25-activity-log-bounded-count.md#ready)).

## Delta: company access scope (discovery 2026-12-22, branch `feature/company-access-scope`, tier Full)

Status of every item of this delta: implemented (docs/plans/2026-12-22-company-access-scope.md).

Shared discovery (problem, weak points, findings, coverage, Clarifications Q1–Q5, ASSUMPTION A1–A4):
[`user`](../user/README.md). This section holds the rules and examples of `activity-log`. ADR:
[0035](../../architecture/0035-company-access-scope.md). Prefix `BR-L` and `AC-L`. The base rules above keep their IDs.
Setup names: companies A and B; `hr-a` scope {A} with `activity_log:read`; `group` holds `company:access:all`; log rows:
`r-a` (company A), `r-b` (company B), `r-none` (no company: a login, an old row, a global Settings change).

### Business rules (company access scope)

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| BR-L1 | A log row carries at most one company: a new nullable column `company_id` on `logging_activities`, with an index on (`company_id`, `created_at`). The writer takes the company from the caller: the company of an employee row, a company-bound Settings change, or one company of an account row. An action that touches several companies (an account with a list of two companies, a change of a company access list) writes one row per touched company in the same transaction (ASSUMPTION A5). A caller that gives no company writes an untagged row. The company is fixed at write time and never changes when a list changes later. | Q4 (user, 2026-12-22); S02; OWASP logging | `activity.Writer` + module services | implemented |
| BR-L2 | An untagged row is visible to the all-companies scope only. This holds for every row that exists before the release (no backfill), for login and logout rows, for rows of a global Settings value, and for rows of a system or developer actor. | Q4; ASSUMPTION A3 | query | implemented |
| BR-L3 | The list shows a row with a company to a non-all reader when that company is in the scope of the reader. The row leaves the list otherwise; no 404 applies, because the list has no id route. The scope comes from `rbac.CompanyScope`; in an act-as session it is the scope of the target. | ADR 0035 points 4, 5; `user` BR6 | query | implemented |
| BR-L4 | Every filter (`activity`, `email`, `search`, dates) and the page count work inside the scope. The capped count of BR8 and the exact count of BR8 count visible rows only. A filter never shows that a hidden row exists. | BR8, BR9, BR12 of the base rules | query | implemented |
| BR-L5 | A row written in an act-as session keeps the real actor email (BR12 of act-as). It carries the tags of the action, not of the actor. | S02; act-as BR12 | writer | implemented |
| BR-L6 | The clean (`POST /activity-logs/clean`) and its status route need `company:access:all` on top of `activity_log:clean`. The clean deletes rows of every company, so it stays global. The daily job stays system-level. BR5 of the base rules stays. | ASSUMPTION A2 | service | implemented |
| BR-L7 | The release adds no backfill and no migration of old rows. A reader without the all-companies scope sees only rows that the new code writes after the release. | ASSUMPTION A1 | release step | implemented |
| BR-L9 | The list shows a column "Perusahaan" with the code of the company of the row, and "-" for an untagged row. There is no company filter. Screen: `/activity-log` (header "Perusahaan"; a UI test asserts it). | Design Q2 (user, 2026-12-22) | service + web | implemented |
| BR-L8 | A mutating handler of `employee`, `organization`, `settings`, `rbac`, and `user` passes its companies to the writer in the same transaction as the write (`LogTx`). A review check lists each caller of the writer and names its tag or its reason for none. | S02; BR-L1; blast radius | handlers | implemented |

### Acceptance criteria (company access scope)

| ID | Rule | Given / when / then | Screen | Covered by |
|---|---|---|---|---|
| AC-L1 | BR-L1 | Given `hr-a` creates an account for company A, when the change commits, then one row exists with company A; given `group` changes the company list of an account from {A} to {B}, then two rows exist: one with company A and one with company B | - | service test |
| AC-L2 | BR-L3 | Given rows `r-a`, `r-b`, `r-none`, when `hr-a` lists, then only `r-a` appears, `total` is 1 | `/activity-log` | service test + QA black box |
| AC-L3 | BR-L2 | Given the same rows, when `group` lists, then all three appear | `/activity-log` | service test |
| AC-L4 | BR-L2 | Given a login by `hr-a`, when `hr-a` lists, then the login row is absent; `group` sees it | `/activity-log` | service test |
| AC-L5 | BR-L4 | Given 30 rows of company B whose description holds the text `needle-b` and no row of company A holds it, when `hr-a` lists with `search` = `needle-b`, then `items` is empty, `total` is 0, and `total_capped` is false | `/activity-log` | service test |
| AC-L6 | BR-L4 | Given 10,001 rows of company A and 50,000 of company B, when `hr-a` lists with no text filter, then `total` is 10,000 and `total_capped` is true; the count statement reads at most 10,001 visible rows | `/activity-log` | service test + benchmark rerun |
| AC-L7 | BR-L3 | Given `group` in an act-as session as `u-b` (list {B}) with `activity_log:read` in its Jabatan (design fix 2026-12-22: `hr-a` cannot act as an account of company B, `user` BR5), when it lists, then `r-b` appears; `r-a` and `r-none` do not | - | service test |
| AC-L14 | BR-L9 | Given `r-a` and `r-none`, when `group` lists, then the column "Perusahaan" reads the code of company A for `r-a` and "-" for `r-none`; the header is "Perusahaan" | `/activity-log` | service test + UI test (header) |
| AC-L8 | BR-L5 | Given `group` acts as `u-a` and changes `u-a` profile, when the change commits, then the row names `group` email, starts with `[act-as <u-a email>]`, and carries company A | - | service test |
| AC-L9 | BR-L6 | Given a holder of `activity_log:clean` without the all-companies key, when it sends the clean or reads its status, then 403; with the key and `days: 365`, then 202 | `/activity-log` clean dialog | route test |
| AC-L10 | BR-L6 | Given the daily job runs, when old rows of every company exist, then it deletes rows of every company older than 365 days as before | - | processor test (exists; keep) |
| AC-L11 | BR-L7 | Given rows written before the release, when `hr-a` lists after it, then none of them appears | `/activity-log` | service test |
| AC-L12 | BR-L8 | Given each mutating handler in the list of callers, when it commits, then its row carries the companies named in the plan or the reason for none | - | route test per module + review check |
| AC-L13 | BR-L3 | Given no token, the list answers 401; given a token without `activity_log:read`, 403 | - | route test (exists; keep) |

QA scope: black box AC-L2–AC-L9 and AC-L14 (two companies, two readers, a group reader, an act-as session); white box BR-L1–BR-L9.
`feature-plan` copies this line into `Execution Context`.

### Abuse cases (company access scope)

| ID | Case | Attack | Expected result | Rule | Test | Status |
|---|---|---|---|---|---|---|
| AB-L1 | Search oracle | `hr-a` searches a text that only company B rows hold, and reads `total` | `total` is 0; no sign of a hidden row | BR-L4 | AC-L5 | implemented |
| AB-L2 | Read another company | `hr-a` lists all rows to read employee numbers of company B | Rows of B are absent | BR-L3 | AC-L2 | implemented |
| AB-L3 | Clean of others | A company administrator with `activity_log:clean` deletes rows of company B | 403 without the all-companies key | BR-L6 | AC-L9 | implemented |
| AB-L4 | Act-as row forgery | An actor acts as another company to write rows tagged B | The row carries the tags of the action; the actor email stays real | BR-L5 | AC-L8 | implemented |
| AB-L5 | Untagged leak | A new handler forgets the tag and a company row becomes untagged | The row is visible to the all-companies scope only (fail closed); the review check of BR-L8 finds the caller | BR-L2, BR-L8 | AC-L12 | implemented |
| AB-L6 | Count flood in scope | Many parallel list requests of a non-all reader on a large table | The count stays bounded to 10,001 visible rows | BR-L4 | AC-L6 | implemented |

### Design (2026-12-22)

Files: [ui.md](ui.md), [api.md](api.md), [data.md](data.md), [flow.md](flow.md) (each has a "Delta: company access scope" section).
Decided in design: one nullable `company_id` column without a foreign key, an index built `CONCURRENTLY` in its own goose
file, a separate scoped query for a reader without the all-companies scope, new writer methods that write one row per
company, and the column "Perusahaan" (user, design Q2). `total_capped` for a scoped count means the same as in BR9, over
visible rows (BR-L4). Open for the plan: the plan check of `data.md` (D02) at 5,000,000 rows.

### SOP decisions (company access scope)

| Rule | Decision | Reason |
|---|---|---|
| D02 | A separate scoped list query; the all-companies reader keeps its plan | `data.md` |
| D11 | No delete change; the new column has no foreign key | `data.md` → Data rules |
| H06 | Additive `company_code`; the clean routes get a second guard | `api.md` |
| S02 | New writer methods; a caller without a company writes an untagged row (fail closed) | `flow.md` |
| DS-G03 | Column "Perusahaan" is text, left-aligned | `ui.md` |

### Clarifications and Ready

Q4 → A: see [`user` → Clarifications](../user/README.md#clarifications) (user, 2026-12-22). ASSUMPTION A5 (one row per company) needs the user to see it at the Ready stop.
Ready: 2026-12-22, user (see [`user` → Ready](../user/README.md#ready)).
