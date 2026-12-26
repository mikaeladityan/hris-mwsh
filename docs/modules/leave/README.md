# Leave

Status: ready (discovery passed the Ready stop on 2026-12-24). Design written: [ui.md](ui.md), [data.md](data.md), [api.md](api.md), [flow.md](flow.md). Plan approved 2026-12-25: [plan](../../plans/2026-12-24-time-off.md). Status: every item is `implemented` ([plan](../../plans/2026-12-24-time-off.md)).
Owner modules (target): backend `apps/api/internal/modules/leave/`, contract `packages/contract/openapi/paths/leave.yaml`, form schemas `packages/shared/src/leave/`, frontend `apps/web/src/features/leave/`
Base path (target): `/api/app/leave`. The self-service routes of an employee live under `/api/app/leave/me/`: two `GET` routes (`me/balances`, `me/ledger`). Rule S01 allows no `RequirePerm` only for the named attendance routes, so this design changes S01 and BSEC001 to add these two routes ([api.md](api.md)).
Plans: [2026-12-24-time-off](../../plans/2026-12-24-time-off.md) (`implemented`).
Branch: `feature/time-off` (from `staging`). Tier: Full. Design scope: `product` (with `permohonan` and `overtime`).

Sibling files: [`permohonan`](../permohonan/README.md) (request flow), [`overtime`](../overtime/README.md).

## Purpose

Leave keeps the leave balance of each employee as an append-only ledger. It grants the annual leave on each work anniversary, expires old days, holds days for a pending request, and records usage, adjustments, and compensatory credit. It owns the list of leave types. It has no request flow: `permohonan` asks `leave` to hold, use, and release days through a port.

## Problem and impact

- **Problem.** No leave balance exists. A request module cannot refuse a request that exceeds the balance, and HR keeps the balance outside HRIS. UU 13/2003 Pasal 79 ayat 2 huruf c (as amended by UU 6/2023) gives at least 12 work days of annual leave after 12 months of continuous work. Nothing in HRIS tracks it.
- **Who has it.** The employee (sees the balance and the history). HR (loads the opening balance, corrects, adjusts in bulk). `permohonan` (needs a safe hold). `overtime` (credits compensatory leave).
- **Outcome.** Each employee has two balances: annual and compensatory. Each balance is the sum of immutable ledger entries. A balance never goes below zero.
- **Success signal.** (1) Replaying the ledger gives the shown balance. (2) 20 parallel requests for the last day give one success. (3) HR loads the opening balances of all employees from one file with one reason. (4) No number is in code.
- **Non-goals.**
  - The request, approval, and cancel flow (`permohonan`).
  - Cash for unused leave (uang cuti) and pay rules. Payroll rows decide that later.
  - Long leave (istirahat panjang, PP 35/2021 Pasal 35 and the MK decision 168/PUU-XXI/2023 on UU 6/2023 Pasal 79 ayat 5). No module needs it now. [Likely]: the court removed the word "dapat", so certain companies must give it under their agreements. The company must confirm whether it applies (open question).
  - Hourly leave (user answer Q7).
  - A leave balance for an unpaid type. "Tanpa upah" deducts nothing.
  - Reconciliation with the legacy leave data, other than the adjustment upload.
- **Affected modules and data.** `permohonan` (port), `overtime` (compensatory credit port), `employee` (join date, status, employee type, gender), `settings` (parameters, the list), `schedule` and `calendar` (work-day counting through `platform/plannedwork`), `activity-log`, `jobs` (River), `import-platform` (adjustment upload), `notification`. New data: leave types (list items with attributes), ledger entries, grant markers, adjustment import runs.

## Codebase findings

### Exists (on `staging`)

- No leave code. `attendance` records a punch but never leave: attendance A4 says "until `leave` exists, an approved leave does not change the daily status" (`docs/modules/attendance/README.md:512`).
- The employee record has `join_date` and `resign_date`, a `status`, and a company: `docs/modules/employee/data.md:24`, `:39`, `:120`. Employee types are a reference list. A Settings parameter can use the scope "employee type".
- `platform/plannedwork` answers the planned work of an employee on a date (status, hours, calendar effect). It is the right reader to count work days (`apps/api/internal/platform/plannedwork/reader.go`). Calendar effects OFF, WORK, HALF are in `docs/modules/calendar/README.md` BR12, BR28.
- The CSV import platform gives the reader, limits, template, formula guard, run record, and River job: `apps/api/internal/platform/csvimport/`, `importrun/`. Employee import uses a Settings row cap (`employee.import.max_rows`, 2,000 at most: `docs/modules/settings/README.md:441`). XLSX is not supported and is a stated non-goal (`docs/modules/import-platform/README.md:15`).
- Data Master reference lists live in `settings` with item code, name, active, order. A list with item attributes does not exist (open item O2 of `permohonan`).
- Locks: per-employee advisory locks and a namespace registry exist (`plannedwork.LockEmployeesExclusive`, `docs/modules/attendance/README.md:398`). A hold needs the same kind of lock (D12–D14).

### Legacy input

- Legacy PRD §9.2, §9.3 (balance ledger for annual and compensatory leave), §18.4 (adjustment upload: employee number and days, one reason for all rows, preview, one adjustment per row, annual only). The PRD text is not in the repository; see the note in `permohonan` → Legacy input. [Likely] for section numbers.
- Legacy analysis section V row 14: balance from a ledger; 12 days after 12 months of work. OD-009 (carry-over, expiry, half day and hour) and OD-010 (eligibility per employee type, document rules) were open in the legacy. The user answered them (Q4, Q5, Q7).
- Legacy decision ATT-03, KH4: working on a holiday gives compensatory leave by default; money compensation needs a separate policy.

### Practice (research, 2026-12-24)

- Practice: annual leave is at least 12 work days after 12 months of continuous work; the employer may give more. UU 13/2003 Pasal 79 ayat 2 huruf c, as amended by UU 6/2023. Sources: <https://www.hukumonline.com/klinik/a/kapan-pekerja-bisa-menikmati-hak-cuti-tahunan--lt4f1e22e54ef9d/>, <https://katadata.co.id/berita/nasional/aturan-cuti-karyawan-swasta-2024-berdasarkan-uu-cipta-kerja-terbaru/65a890f2cf24b>. [Likely] (the official text of UU 6/2023 was not read).
- Practice: a fixed-term worker (PKWT) has the same right when the 12-month condition holds. [Guessing]: the sources read do not say this; the law names "pekerja/buruh" without a contract split.
- Practice: UU 6/2023 weekly rest is 1 day for a 6-day week and 2 days for a 5-day week (Pasal 79 ayat 2 huruf b). The MK decision 168/PUU-XXI/2023 touched this letter; the new wording was not verified. [Likely]
- Practice: Talenta and other HRIS products keep leave as a balance with accrual or an anniversary grant, a request that holds days, and an adjustment by HR with a reason. Vendor pages are marketing; the pattern matches the user answers. [Guessing] for details.
- Practice: an append-only ledger with lots (grant, use, expire) and first-expiring-first use is the standard way to expire leave without losing history. Pattern from the attendance corrections (append-only, `docs/modules/attendance/README.md:172`, T11). [Likely]

### Not found / gaps

- The text of UU 6/2023 Pasal 79 and PP 35/2021 could not be read from the primary PDF (scanned file). Article numbers come from `pasal.id` and secondary sources. See ASSUMPTION A7.
- No dev-database query applies: no leave column exists. The accounts that hold the future keys: none.

## Weak points of the request

1. **[Resolved]** The user answers "no carry-over" and "expiry 6 months after the period end" could conflict. The user confirmed the reading of A5: a lot is usable until 6 months after its period ends, then the remaining days lapse except up to the carry-over limit (first value 0).
2. **[Resolved]** The PRD row said the adjustment file may be XLSX, and no XLSX reader exists. The user chose CSV only (Q11). PRD row 108 now says CSV.
3. **[Likely]** A bulk adjustment changes many balances with one reason and no second approver. That is a money-like control gap. The controls are: one ledger entry per row with actor and reason, a row cap, formula guard, a self-adjust refusal, a run summary in the activity log, and a count alert like attendance BR44.
4. **[Likely]** The first grant. An employee with 3 years of work on the go-live day has no GRANT yet. The anniversary job would grant on the next anniversary only. The opening balance comes from the adjustment upload (that is why row 108 exists). The design must stop the job from granting the past anniversaries (open item O1).
5. **[Likely]** Leave types decide pay and legal rights. A wrong seed value is a legal risk. The seed values come from the law as read in secondary sources. HR confirms them before production (A7).

## Actors and permissions

| Actor | Can | Permission key | Scope (S05) | Status |
|---|---|---|---|---|
| Employee | Read own balances and ledger | none (self-service under `/api/app/leave/me/`) | own rows | implemented |
| HR | Read any balance and ledger; adjust one balance with a reason; upload adjustments | `leave:balance:read`, `leave:balance:adjust` | company access list | implemented |
| Admin | Same as HR; adjusts the balance of HR | the keys of HR | company access list | implemented |
| Data Master manager | Manage the list of leave types. A type is one catalog for all companies, so a write also needs the all-company access (`company:access:all`); a manager of one company reads only | `master-data:manage` (existing key; no new key) | all companies for a write | implemented |
| `permohonan` (port) | Hold, use, release, and reverse days for a request | none (internal port) | the request's employee | implemented |
| `overtime` (port) | Credit compensatory days | none (internal port) | the employee | implemented |
| System (River job) | Grant on anniversaries; expire lots | none | all | implemented |

HR cannot adjust the balance of their own account. Admin does it (as attendance BR22).

## Scope

In scope:
- The two balances (annual, compensatory) and the append-only ledger.
- The grant job, the expiry job, and the lot rule.
- Leave types as a Data Master list with attributes and the seed.
- The port for `permohonan` and the port for `overtime`.
- Single adjustment by HR and the adjustment upload (annual leave only).
- The employee view of balance and ledger; the HR view.

Out of scope: see Non-goals.

## Business rules

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| BR1 | The ledger is append-only: no update and no delete of an entry (S13). Entry kinds: `GRANT`, `HOLD`, `USE`, `RELEASE`, `EXPIRE`, `ADJUST`, `COMP_CREDIT`, `CARRY`, `REVERSAL`. Each entry has the employee, the bucket (`ANNUAL` or `COMPENSATORY`), signed units, the actor or `system`, a reference (request id, run id, or anniversary), and a reason when the kind needs one. A balance is the sum of entries. | legacy §9.2; S13; attendance T11 | service + DB | implemented |
| BR2 | Units are integers of half-days: 1 unit is a half day, 2 units is one day. No float is stored or summed. The screen shows days with one decimal. | user Q7 | DB integer + service | implemented |
| BR3 | On each work anniversary (`join_date` plus n periods, n at least 1, a period is `leave.annual.period_months`, first value 12) a daily job writes one `GRANT` of `leave.annual.days` days (first value 12) for an employee who is active and eligible (`leave.annual.eligible`, first value true for every employee type). One employee has at most one grant per period, identified by its start date (unique key). The length of a period is read on its start date, so a change of `leave.annual.period_months` applies only to periods that start after it (AC31). The job settles every period it passes with a mark, also a zero grant or a not-eligible period (eligibility is checked at settle time, not when selecting), so the next due date of that employee (`next_due_on`) moves on. The go-live date `grant_from` is fixed and the progress is per employee. The period is from its start to the day before the next one. Each due grant date is judged by the employee's effective status on that date: active gives the grant (also when the job runs late), inactive gives a skipped period (a mark, no grant) (AC35). | user Q4; law Pasal 79 (2)(c) | River job + unique | implemented |
| BR4 | A grant lot expires on its `expires_on` = the next anniversary plus `leave.annual.expiry_months` months (first value 6). The lot is usable through the day before `expires_on`: a new hold checks the usable balance by the business date, so a lot on its `expires_on` cannot be held even before the job runs, and units that return to a lapsed lot are not usable. A hold made earlier stays protected in the lots it was allocated to, also when a new lot appears later (AC30). On `expires_on` a job writes one `EXPIRE` for the units left in the lot, except the carry-over of BR5. | user Q4 | River job | implemented |
| BR5 | The carry-over limit `leave.annual.carry_over_max_days` (first value 0) is the number of days of the expiring lots that move into a new carry lot instead of expiring. The move is a transfer: a `CARRY` entry out of the source lot and an equal `CARRY` entry into the carry lot, in one transaction, so the balance does not change by the move. The limit left for a period is the limit minus the carry already stored for it. The moved days expire with the date of the next period. With the first value 0, every unused day expires at `expires_on`. | user Q4; user confirmation of A5 | River job | implemented |
| BR6 | Use takes units from the lot with the earliest `expires_on` first. A use that spans two lots writes one `USE` per lot. | ledger practice | service | implemented |
| BR7 | Available balance = balance minus the open holds. A hold above the available balance answers 422 `INSUFFICIENT_BALANCE`. Hold, use, release, and reversal for one request are idempotent by an operation record: `(reference type, reference id, operation kind)` is unique, and a replay returns the stored entries without choosing lots again. | user Q8; D03 | service + lock | implemented |
| BR8 | `permohonan` calls: `Hold` at submit; `Use` at approval (converts the hold, same transaction as the approval); `Release` at reject, cancel, or expiry; `Reverse` for the days of an approved cancellation. Leave never decides a request. | user Q1, Q8 | port | implemented |
| BR9 | Days are counted per request from the type's `count_basis`: `WORK_DAYS` counts the planned work days of the range from `plannedwork` (rest days, calendar OFF days, and an approved day off do not count; a HALF calendar day counts as a full requested day); `CALENDAR_DAYS` counts every date. A request whose count is 0 answers 422 `NO_WORK_DAY`. | law "hari kerja"; ASSUMPTION A8 | service | implemented |
| BR10 | A half day (1 unit) is allowed only when the type allows it and the request covers one date. | user Q7 | service | implemented |
| BR11 | A leave type is an item of the Data Master list "Jenis Cuti/Izin". Attributes: `deducts` (`NONE`, `ANNUAL`, `COMPENSATORY`), `paid`, `document_rule` (`NEVER`, `FROM_NTH_DAY`, `ALWAYS`), `max_days_per_request`, `allows_half_day`, `backdate_limit_work_days`, `count_basis`, `excuses_attendance`, `eligible_gender` (none or `FEMALE`). Seed: tahunan, sakit, haid, melahirkan, menikah, keluarga meninggal, izin khusus lain, tanpa upah, cuti pengganti, tugas luar. The numbers are Settings values. | user Q5; law Pasal 81, 82, 93 | list + Settings | implemented |
| BR12 | A request keeps a snapshot of the attributes of its type on the submit date. A later change of the type does not change a request in flight or decided. | S13; ASSUMPTION A6 | service | implemented |
| BR13 | A type with `eligible_gender` `FEMALE` refuses an employee whose gender is not `FEMALE` (422 `TYPE_NOT_ALLOWED`). | law Pasal 81, 82 | service | implemented |
| BR14 | Compensatory credit (`COMP_CREDIT`) comes only through the port of `overtime`. Each credit is a lot with `expires_on` = the credit date plus `leave.comp.expiry_days` days (first value 90). The type "cuti pengganti" deducts from this bucket. | legacy ATT-03; user Q10 (expiry 90 days accepted) | port + job | implemented |
| BR15 | HR adjusts one balance with a signed number of half-days and a reason of 10 to 1,000 characters (`ADJUST`). An adjustment that would make the balance negative answers 422. HR cannot adjust the own balance. | legacy §9.2; attendance BR22 | service | implemented |
| BR16 | The adjustment upload takes a CSV file through `csvimport` (user Q11; no XLSX) with two columns: employee number and days (a number in steps of 0.5, positive or negative). The screen asks for one reason for all rows. The preview shows each row as valid or with an issue. The run writes one `ADJUST` on the annual bucket per valid row and skips the others. | legacy §18.4; user Q11 | import platform | implemented |
| BR17 | Row issues of the upload: unknown number (the same issue and text for a number outside the company access list of the uploader, so the file does not reveal other companies), employee not active, duplicate number in the file, days not in steps of 0.5, days equal to 0, balance would go negative, the own number of the uploader. The limits come from the platform: 5 MiB, the Settings row cap `leave.adjust_import.max_rows` (first value 2,000 [Guessing]), formula guard, comma or semicolon. | import-platform BR; user Q11 | service | implemented |
| BR18 | The upload run and its history belong to the account that made it: a run of another account is 404 for every role, also Admin. A run writes one activity log summary (count, reason, run id) and each entry keeps the reason. The summary row is created at execute and keeps the final state after the run record is cleaned. More than 20 adjustment operations by one actor in one business date raise one alert of the same kind as attendance BR44 (a code invariant). The unit is one operation (a call, or one valid upload row). The alert refuses nothing. | attendance BR44; S02 | service + job | implemented |
| BR19 | An employee reads the own balances and ledger. HR reads any in the company access list. An approver (the direct Atasan who decides, or an Atasan who reads the tree, user Q12) sees the balance snapshot of the requester in the request detail (read through the port, not a new key). | user Q12; S05 | service | implemented |
| BR20 | When an employee becomes inactive, the ledger stays and the balance is frozen. No hold is accepted. Payout is out of scope. | user non-goal (payroll later) | service | implemented |
| BR21 | The code holds no business value. Settings category "Cuti" holds `leave.annual.days`, `leave.annual.eligible`, `leave.annual.expiry_months`, `leave.annual.carry_over_max_days`, `leave.comp.expiry_days`, `leave.adjust_import.max_rows`, and the per-type numbers (shape: open item O2 of `permohonan`). Units of half-days and the alert threshold of 20 adjustment operations per actor per day are code invariants with a reason. Category "Cuti" also holds `leave.annual.period_months` (first value 12). | user "no hardcode" | catalog + archtest | implemented |

## Acceptance criteria

Fixture: employee Reffy, `join_date` 2025-03-10, employee type "Tetap", eligible; HR Sinta; Admin Ardi.

| ID | Rule | Given / when / then | Screen | Covered by |
|---|---|---|---|---|
| AC1 | BR3 | Given the job runs on 2026-03-10, then Reffy gets one `GRANT` of 24 units. The lot has `expires_on` 2027-09-10 (next anniversary 2027-03-10 plus 6 months). Running the job again the same day writes nothing. | - | job test (fixed clock) |
| AC2 | BR3 | Given the job runs on 2026-03-09 (11 months and 29 days), then no grant exists. | - | job test |
| AC3 | BR3 | Given `leave.annual.eligible` is false for the employee type "Magang", then no grant exists for such an employee. | - | job test |
| AC4 | BR4 | Given a lot of 24 units with 10 left and `expires_on` 2027-09-10, when the job runs on 2027-09-09, then nothing expires. On 2027-09-10 one `EXPIRE` of 10 units exists and the balance is 0. | - | job test |
| AC5 | BR5 | Given carry-over 2 days (4 units), and a lot with 10 units left, when it expires, then the source lot gets `CARRY −4` and `EXPIRE −6` (it ends at 0) and the carry lot gets `CARRY +4`. The balance is 4 and replaying the ledger gives 4. A second run after a hold release carries only the limit that is left. With carry-over 0, all 10 expire. | - | job test, replay test |
| AC6 | BR6 | Given lot A 4 units (`expires_on` 2027-03-10) and lot B 24 units (`expires_on` 2028-03-10), when a request uses 5 days (10 units), then `USE` is 4 from A and 6 from B. | - | service test |
| AC7 | BR7 | Given 24 units and a hold of 6, then the available balance is 18 and the balance is 24. A hold of 20 units gives 422 `INSUFFICIENT_BALANCE`. A second hold of 14 units is accepted (the usable balance 18 is already net of the first hold) and leaves 4. A second hold of 19 units gives 422. | - | service test |
| AC8 | BR7 | Given 2 available units, when two holds of 2 units run in parallel, then one succeeds and one gets 422; the available balance is 0, never negative. | - | concurrency test |
| AC9 | BR7, BR8 | Given the port gets `Use` twice for the same request, then one `USE` set exists and the second call returns the first result. | - | service test |
| AC10 | BR8 | Given `Release` for a request with a hold of 6 units, then the available balance returns to the balance. A `Release` for a request that was already used gives 409. | - | service test |
| AC11 | BR9 | Given Reffy works Monday to Friday and the calendar has OFF on Wednesday 2027-01-13, when she asks annual leave Monday 2027-01-11 to Friday 2027-01-15, then the count is 4 days (8 units). A range Saturday to Sunday gives 422 `NO_WORK_DAY`. | - | service test (fake reader) |
| AC12 | BR9 | Given a type "melahirkan" with `CALENDAR_DAYS`, when the range is 2027-02-01 to 2027-02-10, then the count is 10 days and no annual balance moves (`deducts` NONE). | - | service test |
| AC13 | BR10 | Given a type with `allows_half_day`, a half day on one date holds 1 unit. A half day over two dates gives 422. A type with `allows_half_day` false gives 422. | - | service test |
| AC14 | BR11 | Given the seed list, then ten items exist. "Tugas luar" has `deducts` NONE, `paid` true, `excuses_attendance` false. "Sakit" has `deducts` NONE and `document_rule` `FROM_NTH_DAY`. "Tahunan" has `deducts` ANNUAL and backdating 0. | `/master-data/jenis-cuti` | migration + service test |
| AC15 | BR12 | Given a pending request with a type snapshot (day limit 12), when HR changes the limit to 5, then the request still uses 12 and a new request uses 5. | - | service test |
| AC16 | BR13 | Given type "haid" with `eligible_gender` FEMALE, when a male employee sends it, then 422 `TYPE_NOT_ALLOWED`. | - | service test |
| AC17 | BR14 | Given a credit of 2 units on 2027-03-01 and `leave.comp.expiry_days` 90, then the lot expires on 2027-05-30 (March 1 plus 90 days). A request of type "cuti pengganti" for 1 day uses the compensatory bucket and leaves the annual bucket unchanged. | - | service test |
| AC18 | BR15 | Given a balance of 4 units, when Sinta adjusts by -6 units with a 12-character reason, then 422 and no entry. Adjusting by -4 gives balance 0. A reason of 5 characters gives 422. | `/cuti/saldo/$employeeId` | service test |
| AC19 | BR15 | Given Sinta's own employee id, when she adjusts it, then 403. Given Ardi, then 201. | - | service test |
| AC20 | BR16, BR17 | Given a CSV with 5 rows (3 valid, one unknown number, one duplicate number), when the preview runs, then 3 valid and 2 with issues. The run writes 3 `ADJUST` entries with the same reason. | `/cuti/penyesuaian/unggah` | service test |
| AC21 | BR17 | Given a row "10.3" days, then the issue `DAYS_STEP`. A row "0", then `DAYS_ZERO`. A cell that starts with `=`, then the preview lists `FORMULA_CHARACTER` for that row and the run keeps no row for execute (AB6). A file of 5 MiB plus 1 byte gives 413. | `/cuti/penyesuaian/unggah` | service test |
| AC22 | BR17 | Given Sinta's own number in the file, then the issue `SELF_ADJUST` and the row is skipped. | - | service test |
| AC23 | BR18 | Given a run of account A, when account B reads the status of that run, then 404. When B opens the history list, then 200 and the list holds no run of A. Both hold for an Admin B too. The history of A still shows `state` 7 days after a failed run. | `/cuti/penyesuaian/$importId` | service test |
| AC24 | BR19 | Given Reffy, then `me/balances` and `me/ledger` give only her rows, from the token, with no id in the request. Given no token, then 401. Given an employee without `leave:balance:read`, then `GET /balances/{id}` gives 403. Given HR of company Y, then a company X balance gives 404. | `/me/permohonan/saldo` | service test |
| AC25 | BR20 | Given an inactive employee, when a hold is asked, then 422 `EMPLOYEE_INACTIVE`. The ledger stays readable by HR. | - | service test |
| AC26 | BR1 | Given any ledger entry, when an update or delete runs through SQL as the app role, then it is refused (no `UPDATE` or `DELETE` grant, or a trigger). Replaying the ledger gives the shown balance. | - | DB test |
| AC27 | BR18, BR21 | Given 21 valid rows in one upload, then 21 adjustment operations are written, all applied, and one alert line exists. Given two parallel adjustments by one actor when the count is 19, then both apply and one alert exists. A negative adjustment over two lots counts once. Given a chunk that runs twice (a retry), then each row replays by `<import_id>:<row number>`, the balances and the counter stay the same, and two valid rows of different employees never conflict. | `/cuti/penyesuaian/unggah` | service test |
| AC28 | BR4, BR7 | Given a lot with `expires_on` 2027-09-10, when Reffy asks for a hold at 00:15 on 2027-09-10 before the job runs, then 422 `INSUFFICIENT_BALANCE`. Given a hold made on 2027-09-09, then its approval on 2027-09-10 may still use the lot. Given a cancellation that returns units to the lapsed lot, then a new hold cannot take them before the job. With carry-over quota left, the job expires all the returned units and carries none of them. | - | service test (fixed clock) |
| AC29 | BR3 | Given `leave.annual.days` is 0 on an anniversary, then no lot and no entry exist, a mark exists, and the next job run does not select the period again. The same holds for a not-eligible employee (AC3): the period is selected, the mark is written, and a second run writes nothing. | - | job test |
| AC30 | BR4, BR7 | Given lot A with 4 units and a hold of 4 on A, when a grant adds lot B with 4 units and A reaches `expires_on`, then A is not expired (its 4 units are protected) and the approval uses A and leaves B whole. Given the hold is released first, then A expires. | - | job test (fixed clock) |
| AC31 | BR3 | Given join date 2026-01-01, a period length of 6 months, and a change to 12 months that takes effect on 2026-09-01, then grants exist on 2026-07-01, 2027-01-01, and 2028-01-01 (three grants, none skipped, none doubled) and a second job run on each date writes nothing. | - | job test (fixed clock) |
| AC32 | BR5 | Given two lots L1 (`expires_on` 2027-09-10) and L2 (`expires_on` 2027-09-20) that carry into the same target period, the limit is 8 until 2027-09-14 and 2 from 2027-09-15. When L1 expires, then 4 units carry (limit 8 read on 2027-09-10, limit left 8). When L2 expires, then the limit read on 2027-09-20 is 2, the limit left is `max(0, 2 − 4) = 0`, L2 carries 0, no negative carry is written, and `EXPIRE` equals the units that can lapse. Given a second run for L1 after 2027-09-15 (after a hold release), then the limit is still read on L1's `expires_on` (8), so L1 carries up to the rest of its own limit and the lowered limit does not touch it. | - | job test (fixed clock) |
| AC33 | BR4, BR5 | Given a lapsed lot with 4 held units and a cancellation that returns 2 units on or after `expires_on` (`occurred_on >= expires_on`, also on the `expires_on` date itself before the job runs), with carry quota left, then the job expires 2, carries 0, and 4 stay held (`EXPIRE −2` in the ledger, `R = 2`, `E = 2`). Given the hold is then released, then the next run carries up to the limit left from the 4 free units, because `returned_left = max(0, R − E) = 0`. | - | job test (fixed clock) |
| AC34 | BR4, BR7 | Given lot A (expires first) with 4 units, all held, and lot B with 4 free units, when HR sends an adjustment of −4, then the entries take 4 from B, A keeps its 4 units, and the approval of the hold uses A. An adjustment of −5 gives 422 `INSUFFICIENT_BALANCE`. | - | service test |
| AC35 | BR3 | Case A: an employee active on the grant date 10 March, inactive on 11 March, active again on 12 March, with the job delayed to 12 March, then the 10 March period is granted. Case B: an employee inactive on the grant date and active again later, then the job before reactivation selects nothing, and after reactivation it writes skip marks (no lot, no entry) for the due dates on which the employee was inactive and the next grant on its own date. A second run on the same day writes nothing. Case C: an employee active on 10 March (grant due, the job missed that day), inactive on 11 March (a job run happens and skips them), active again on 12 March, then the run on 12 March writes exactly one grant for 10 March, because `grant_from` is the fixed go-live date and the progress is the employee's `next_due_on`. | - | job test (fixed clock) |

401 and 403 rows follow the endpoint list at design time. A 429 case is a QA black-box case.

QA scope: black box AC1 to AC35 plus endpoint rows; white box BR1 to BR21; every abuse case. A balance and a bulk write are involved: `QA report: n/a` is not allowed.

## Abuse cases

| ID | Case | Attack | Expected result | Rule | Test | Status |
|---|---|---|---|---|---|---|
| AB1 | Tampered units | The client sends `units` or `balance` in a body, or a `bucket` in a request-driven operation | 422; the server counts days and takes the bucket from the type. The manual adjustment takes `bucket` and `days` by design (AC18) | S10 | validator test | implemented |
| AB2 | Overdraw race | 20 parallel holds for the last day | One success; balance never negative | BR7 | AC8 | implemented |
| AB3 | Double use | The port is called twice for one approval, or a retry replays it | One effect | BR7 | AC9 | implemented |
| AB4 | Cross-scope read | An actor outside the company access list reads a balance | 404 | BR19; S09 | AC24 | implemented |
| AB5 | Self-adjust | HR adjusts own balance, alone or in a file | 403 or `SELF_ADJUST` | BR15, BR17 | AC19, AC22 | implemented |
| AB6 | Bulk abuse | A file with formulas, 10 million rows, a zip bomb in an XLSX renamed to CSV, or a huge number | A file over the size or row limit is refused as a whole at the reader (413). An XLSX named `.csv` is refused as a whole (400 `IMPORT_FILE_INVALID`); nothing is stored and nothing is written. A **formula** character is a **row** issue `FORMULA_CHARACTER` in the preview (the accepted decision of review tobl-r1 s29-F2, 2026-12-26): the preview stores a run record, but the run keeps **no row for execute**, not even a valid row of the same file, so the file cannot be executed. A huge number is also a **row** issue: the row gets `DAYS_INVALID`, it is not stored for execute, the valid rows of the same file are stored, and a preview writes no entry | BR17 | AC21; tests `TestAdjustImportXLSXNamedCSV_AB6`, `TestAdjustImportVeryLargeNumber_AB6`, and the formula case in `service_import_test.go` (lines 332 to 338: `FORMULA_CHARACTER` on rows 2, 3, and 5, and an empty stored row list) | implemented |
| AB7 | Ledger edit | A caller or an SQL user edits or deletes an entry | Refused; a correction is a new entry | BR1 | AC26 | implemented |
| AB8 | Import replay | The same run is executed twice | One effect (run record unique) | BR16 | run test | implemented |
| AB9 | Grant duplicate | The job runs twice or in two workers | One grant per employee and period | BR3 | AC1 | implemented |
| AB10 | Reason spam | An adjustment with a one-character reason, or a reason with markup | A reason under the minimum length gives 422. A reason with markup that meets the length limits is accepted as text: the API returns it unchanged and the UI shows it as plain text, never as markup | BR15 | AC18 | implemented |

## SOP decisions

| Rule | Decision | Reason |
|---|---|---|
| D11 | No delete. A leave type is deactivated, not deleted. | Requests keep the snapshot; history stays. |
| D12–D14 | One advisory lock per employee ("leave employee ledger") for hold, use, release, reverse, adjust, and credit. The available-balance check, the entry insert, and the head update run in one transaction under that lock. The head CHECKs are the second guard. | No overdraw race. |
| D10 | Backoffice lists are paged (page, take 25). The employee history is infinite scroll with a keyset cursor, max 100 rows loaded. | User decision 2026-12-24, Q1. |
| S13 | The ledger is append-only; a correction is a new entry. | Audit. |
| J01–J03 | Grant and expiry jobs are idempotent and run per employee in small batches. | Retry safety. |

## Coverage

| # | Category | Status | Source |
|---|---|---|---|
| C1 | Problem and outcome | Clear | user Q4 to Q8; this file |
| C2 | Actors, permissions, scope | Clear | table above; key names are proposals |
| C3 | Scope and non-goals | Clear | user Q1, Q7 |
| C4 | Rules and examples | Clear | BR1 to BR21, AC1 to AC26 |
| C5 | Data, lifecycle, delete strategy | Clear | BR1, D11; tables are a design item |
| C6 | States and transitions | Clear | ledger kinds; lot life BR3 to BR5 |
| C7 | UX flow and list mode | Clear | `ui.md`; list mode is user decision Q1 of design batch 1 (below), which replaces ASSUMPTION A12 of `permohonan` |
| C8 | Edge, failure, abuse | Clear | AB1 to AB10 |
| C9 | Integrations and background work | Clear | grant and expiry jobs, upload run, two ports |
| C10 | Non-functional, privacy, compliance | Clear | S02, S10, S13; leave data is personal data, no sensitive class |
| C11 | Impact on modules and contract | Clear | open items below |
| C12 | Terminology | Partial | new terms (Saldo cuti, Jenis Cuti/Izin, Cuti pengganti, Lot) go to `docs/product-context.md` in a plan task |
| C13 | Completion signal | Clear | each AC is a test or a QA case |

## Clarifications

### Session 2026-12-24

- Q4 (entitlement) → A: 12 days granted at once on each work anniversary. Days, period, expiry, and carry-over limit are Settings parameters. First values: 12 days, no carry-over, expiry 6 months after the period end. (user, option 1; recorded as a user decision)
- Q5 (types) → A: a Data Master list "Jenis Cuti/Izin" with per-type attributes. See `permohonan` Clarifications. (user)
- Q6 (documents and backdating) → A: see `permohonan` Clarifications. (user)
- Q7 (unit) → A: full day and half day for types that allow it; no hours; the balance is integer half-days. (user)
- Q8 (balance timing) → A: hold at submit, use at approval, release at reject or cancel; no negative balance; a cancel after approval only for days not yet passed through the same flow; past days only by an HR correction with a reason. (user)
### Session 2026-12-24, round 3

- Q10 (holiday work credit) → A: a daily job proposes the compensatory credit for valid attendance on a roster OFF day, or for a holiday overtime order of kind `COMP_LEAVE`. HR approves or refuses with a reason. The credit is 1 day or 0.5 day from effective minutes against the planned window; the threshold is in Settings. The credit expiry is a Settings parameter with the default 90 days, which the user accepted. No money compensation. (user, option 1)
- Q11 (XLSX) → A: CSV only, through `csvimport`. The text of PRD row 108 changes to CSV (done in this commit). XLSX needs a new library, an ADR, and zip-bomb limits, so it is out. (user, option 1)
- Q12 (Atasan scope) → A: the Atasan reads the whole subordinate tree and decides only for direct subordinates. See `permohonan` Clarifications and open item O8. (user, option 2)
- A5 (carry-over reading) → A: confirmed. A lot is usable until 6 months after its period ends, then the remaining days lapse except up to the carry-over limit (first value 0). Every number is a Settings parameter. (user)
- ASSUMPTION A6: A request stores a snapshot of its type attributes at submit (BR12). → default applies. [Guessing]
- ASSUMPTION A7: The seed day counts follow UU 13/2003 as read in secondary sources: annual 12 work days; haid day 1 and 2 (Pasal 81 ayat 1); melahirkan 1.5 months before and 1.5 months after (Pasal 82 ayat 1), miscarriage 1.5 months (Pasal 82 ayat 2); menikah 3 days; anak menikah, khitan, baptis 2 days each; istri melahirkan or keguguran 2 days; keluarga inti meninggal 2 days; anggota serumah meninggal 1 day (Pasal 93 ayat 4). The primary text was not read. HR confirms the seed before production. [Likely]
- ASSUMPTION A8: A calendar HALF day counts as a full requested day for leave. → default applies. [Guessing]
- ASSUMPTION A13: The Settings key `leave.adjust_import.max_rows` follows `employee.import.max_rows` (first value 2,000). → default applies. [Guessing]

## Ready

Ready: 2026-12-24, user (through the orchestrator) — the Definition of Ready holds (`feature-discovery` step 7). The remaining ASSUMPTION rows are accepted as written.

SA hand-off note: this module has screens (employee balance, HR balance and adjustment, upload, leave type list), so `SA` still writes the `ui.md` requirements before `ARC` starts. Open items for `ARC`: O1 to O5 below, and `permohonan` O2 and O8. The HR check of the seed values (A7) comes before production.

### Session 2026-12-24, design batch 1

- Q1 (list loading mode) → A: backoffice lists are paged (page, take 25, URL state). The employee mobile history is infinite scroll, no virtualization, max 100 rows. (user, option 1)
- Q3 (numbers per type) → A: a new Settings scope level "Jenis Cuti/Izin" with a composite FK to the item kind `leave_type`. Numbers stay versioned with maker-checker. Non-number attributes live in `leave_types` (1:1 with the item), owned by `leave`. (user, option 1)
- Q4 (entry) → A: a fifth bottom-nav item "Permohonan" with the tab "Saldo Cuti" at `/me/permohonan/saldo`. (user, option 1)
- ARC decisions (design, for the DESIGN review): O1 `leave_cursors.grant_from`, the fixed go-live date (it never moves; progress is the per-employee `next_due_on`); expiry skips held units and retries daily (O-L1); the leave type item is written through a new `platform/referencelist` writer (option A in [flow.md](flow.md) §7); `plannedwork` gets a batch `CountWorkDays` (O3). See [flow.md](flow.md).

## Open items (deltas to other modules; written in the design)

The design writes the deltas to `settings`, `attendance`, and `schedule` in their folders as `delta-time-off.md`. Rows O1 to O5 below are answered in [flow.md](flow.md) §2 to §8.

| ID | Item | Owner of the change |
|---|---|---|
| O1 | Resolved (ARC): the job does not grant anniversaries before the fixed go-live date `grant_from`. Progress is the per-employee `next_due_on`, not a moving cursor (flow.md §2). | `ARC` design |
| O2 | The list "Jenis Cuti/Izin" needs item attributes. The Data Master list engine has none today. | `ARC` design (`settings`) |
| O3 | `platform/plannedwork` or a new reader must count work days of a range for an employee (batch). | `ARC` design |
| O4 | `attendance` delta: read approved leave to excuse a day (A4 of attendance) and judge half days. | `ARC` |
| O5 | The recursive read of the subordinate tree (see `permohonan` O8) serves the approver balance view. | `ARC` design |

## Open questions

- Does long leave (istirahat panjang) apply to this deployment under its work agreement? — owner: user (HR), blocks: nothing now; a future row.
- None blocks Ready. The seed values of the leave types need an HR check before production (A7).
