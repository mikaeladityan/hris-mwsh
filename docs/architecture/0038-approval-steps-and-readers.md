# 0038 Approval steps and shared readers for calendar and privacy-notice

Status: Proposed (2026-12-22, branch `feature/calendar-privacy`; the start bundle accepts it). The number is the next free one at the time of writing; `ARC` renumbers it in the plan if another branch took it first. Module docs: `docs/modules/calendar/`, `docs/modules/privacy-notice/`.

## Context

Two new modules need a multi-step approval that a deployment can configure: `calendar` (change requests, issue #33) and `privacy-notice`
(review chain before publication, issue #19). The workflow definitions are Settings data (`workflow_processes`, `workflow_versions`,
`workflow_steps`; `docs/modules/settings/data.md:76-78`). The step-running engine is private to `modules/settings`
and runs only the pending changes of Settings (`docs/modules/settings/README.md` BR14, BR21–BR23). A module never imports another
module, and `platform/` never imports `modules/` (A02, A08).

Attendance, schedule, leave, and overtime (later pipelines) must read the calendar day of a location, and attendance must read the
privacy notice status of an employee, with no import of the owner module. The holiday source is an external HTTP service
(`docs/modules/calendar/README.md` BR23–BR33): the API process must not call it (J01), and no request may wait for it (S22, S23).

## Decision

1. **Definitions stay in Settings. Instances stay in the owner module.** `calendar` and `privacy-notice` each own their step
   instance tables (`calendar_change_steps`, `privacy_notice_steps`) and their queries. Settings code is not refactored (the user chose
   this in design round 1 and in discovery Q2).
2. **One small platform package `platform/approval`** holds what two modules would copy:
   - resolve the effective workflow version for a process key, a company, and a date, and return its steps (the same order as
     Settings BR22: the company version, else the all-companies version);
   - list the active accounts that hold a permission key inside the company scope of a set of companies (the approver and escalation
     holders; a system position and `company:access:all` count as Settings does);
   - a pure function that moves a list of steps forward after one decision (waiting, approved, rejected, skipped) and returns the
     next state and the step that becomes current (A09; no I/O and no clock).
   Its queries live in `platform/db/store` (sqlc), as the Settings reader queries do. The caller passes `store.DBTX`. It holds no
   table. It never decides a permission: the service of the owner module does, as `RequirePerm` and the step key check.
3. **Readers live in `platform/`:**
   - `platform/calendar`: `Resolve(db, location, employee type, date)` and a range read, over the tables of `calendar`.
   - `platform/privacynotice`: `Status(db, employee, business date)` and the acknowledgement service that the self-service route in
     `modules/me` calls (design round 1, Q4 = 1). S01 stays as written: the only routes without `RequirePerm` are in `modules/me`.
   - `platform/holidaysource`: the outbound client and the source adapter. Only `cmd/worker` calls it.
4. **No outbound call from a request.** The calendar and the attendance read the database only. The weekly sync job and the manual
   "Sinkronkan" action are River jobs in `cmd/worker`; the API inserts the job (J01, J02). A source host that is not set or not
   allowed makes the sync skip, never fall back to a code default.
5. **No new lock registry rule.** Each new advisory lock gets its own namespace in the registry in the plan (`backend-database`
   registry). The docs name each lock without a number.

## Consequences

- Two modules repeat the step instance queries (they cannot parametrize a table name; D04). The duplication is small and each module
  keeps its own lock order and tests. A later job may move both into one shared table if a third module needs steps.
- `platform/approval` and the two readers are tested once in `platform/` and used by the module tests.
- The Settings catalog gets two workflow processes, two reference list kinds, templates, and parameters (data only;
  `docs/modules/settings/README.md` → Delta).
- A source API that is down or stale never blocks attendance: the last snapshot in the database stays in use.

## Revisit when

- A third module needs approval steps: move the step instances to one platform table.
- The holiday source changes host or shape: only the adapter changes (`platform/holidaysource`).
- The employee shell (ADR 0037) arrives: the acknowledgement screen can move into it with no API change.
