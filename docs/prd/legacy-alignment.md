# Legacy alignment decisions

Decision record of the gap review between this product and the legacy HRIS (user decisions of
2026-12-23). The policy is in `docs/product-context.md` → Legacy HRIS Reference. The backlog is
`docs/prd/README.md`.

Every current repo rule stays in force (`AGENTS.md`, the security invariants, the flow, RBAC).
The user decides each conflict per module. The legacy gives business input only.

Terms in the tables:

- **Followed**: the module follows the legacy rule.
- **Kept new**: the module keeps the current idea or design against the legacy rule, or adds a rule the legacy does not have.

Module design records live in the feature branches, not here. Do not read this file as a spec.

| Module | Branch with the design |
|---|---|
| Employee import | `feature/employee-import` |
| Schedule | `feature/schedule` |
| Announcement | `feature/announcement` |
| Calendar and privacy notice | `feature/calendar-privacy` |
| UI copywriting rules | `docs/ui-copywriting` |

## Platform

| Decision | Legacy rule | Result | Date |
|---|---|---|---|
| The legacy HRIS is the reference for business rules; repo rules stay in force | Legacy HRIS PRD (whole) | Kept new: a policy, not a copy | 2026-12-23 |
| Versioned Settings with scoped values and maker–checker stays | Legacy PRD §17 (versioned config only for a few items); legacy decision ID-04 | Kept new, because the product has no hardcoded business value. Reason: `docs/product-context.md` | 2026-12-23 |
| A Settings revision per built module comes later; new module parameters go in the module's own category | None | Kept new: many current parameters are ambiguous. Backlog row in `docs/prd/README.md` | 2026-12-23 |
| Web Push stays | Legacy decision ID-12 (device push dropped); PRD §15.2 | Kept new | 2026-12-23 |
| Quiet hours for Web Push stay as a row; the legacy had no push | Legacy decision ID-12 | Kept new, nothing to combine | 2026-12-23 |
| Act-as stays | Legacy decision ID-04 (delegation dropped) | Kept new | 2026-12-23 |
| Employee pages are mobile-only in a separate employee shell; a PWA manifest now, the service worker with attendance | Legacy PRD §17 (phone width for employee flows) | Followed in part: mobile-first. The separate shell is ADR 0039 | 2026-12-23 |
| UI copywriting rules DS-W06 to DS-W11; existing screens are fixed later in `refactor/ui-copywriting`; a word-list check comes later as a chore | Legacy PRD §17 (error messages state the cause and the next step) | Followed in part. Rows added to the backlog | 2026-12-23 |
| Company access scope is unchanged by the review | None (the legacy has one company) | Kept new (ADR 0035). D02 fix: the scoped activity-log list runs one statement per company in one `pgx.Batch` with `force_custom_plan`, merged in Go. Accepted residual: about 376 ms for a no-match filter in a dense company at 5,000,000 rows | 2026-12-23 |

## Account and authentication

| Decision | Legacy rule | Result | Date |
|---|---|---|---|
| Activation by invite link; login by employee number or email | Legacy PRD §4.1; legacy decisions LIF-02, ID-05 | Followed. The one-time code row was removed | 2026-12-23 |
| No MFA, step-up, or break-glass | Legacy decisions ID-08, ID-09, ID-10, ID-11 | Followed. Rows removed (see Removed rows) | 2026-12-23 |
| Random initial password and an initial-password lock for form accounts | None | Kept new. Backlog row. Residual risk until built | 2026-12-23 |

## Employee import

Design: branch `feature/employee-import`.

| Decision | Legacy rule | Result | Date |
|---|---|---|---|
| The Talenta employee ID is the employee number; the system generates one when empty | Legacy PRD §16, §18.2 | Followed in part: the legacy skips an existing number | 2026-12-23 |
| Email is optional, with a placeholder; login by email or employee number (`login_identifiers`) | Legacy PRD §4.1; legacy decision ID-05 | Followed | 2026-12-23 |
| Import all legacy personal columns including NIK, with masking and an audited reveal (`employee:sensitive:read`) | Legacy PRD §3.2, §18.2 | Kept new: masking and the reveal audit are repo security rules | 2026-12-23 |
| Auto-detect the 35-column Talenta layout; 1,000 rows and 5 MiB through River | Legacy PRD §16, §18.1 | Followed in part: the transport is River (ADR 0034) | 2026-12-23 |
| The import may create a Position and a Jabatan with zero permission keys | Legacy PRD §16 (a department is created when missing) | Followed in part | 2026-12-23 |
| Staged rows are deleted at every final state, with a 7-day expiry | None | Kept new | 2026-12-23 |
| Rows with resign status are imported as INACTIVE | Legacy PRD §3.3 | Followed | 2026-12-23 |
| Name tidy-up; a phone number may start with `+` | Legacy PRD §17 | Followed | 2026-12-23 |
| A unique random initial password per imported account, one-time encrypted download; every API except change-password is locked while the password is held | None (the legacy uses invite links) | Kept new. Legal review of the sensitive set comes before production | 2026-12-23 |
| Two-step RBAC approval stays | Legacy decision ID-03 (HR Manager approval dropped) | Kept new, against the legacy | 2026-12-23 |

## Calendar and privacy notice

Design: branch `feature/calendar-privacy`.

| Decision | Legacy rule | Result | Date |
|---|---|---|---|
| Calendar approval flow stays | Legacy PRD §5.5 (HR edits directly) | Kept new, against the legacy | 2026-12-23 |
| A date that has begun stays locked | Legacy PRD §17 (versioned config does not change history) | Followed | 2026-12-23 |
| The calendar is per location | Legacy decision ATT-04 (local holiday in the normal calendar) | Followed in part | 2026-12-23 |
| National holiday sync stays | None | Kept new | 2026-12-23 |
| Privacy notice module stays | Legacy decision PRV-01 (a mandatory-read announcement instead) | Kept new, against the legacy | 2026-12-23 |

## Schedule

Design: branch `feature/schedule`.

| Decision | Legacy rule | Result | Date |
|---|---|---|---|
| Cross-midnight shifts stay | Legacy decision ATT-04 (no shift crosses midnight) | Kept new, against the legacy | 2026-12-23 |
| Roster approval stays | Legacy decision ATT-04 (the store head publishes directly) | Kept new, against the legacy | 2026-12-23 |
| Roster quality rules are warnings; a hard conflict is refused; EMPTY_SHIFT is a warning | Legacy PRD §5.3; legacy decision ATT-02 | Followed in part | 2026-12-23 |
| Notify only on roster lock, revision, and correction | Legacy dropped item "notify on roster change" (UAT item 5) | Followed in part | 2026-12-23 |
| A roster date with attendance cannot change | Legacy PRD §5.3 (▶ Keputusan 2026-11-03) | Followed | 2026-12-23 |
| A pattern version that has not begun is editable; a begun one is locked | Legacy PRD §5.2 | Followed | 2026-12-23 |
| Bulk fill up to 13 weeks, one DRAFT per week; the cell value "Ikut pola" | Legacy PRD §5.3 (bulk fill of a future roster) | Followed in part | 2026-12-23 |
| Shift hours are not versioned and are locked once used | Legacy PRD §17 | Followed | 2026-12-23 |
| The exit date lies inside the employment period | Legacy PRD §3.3 | Followed. Backlog row for the column | 2026-12-23 |

## Announcement

Design: branch `feature/announcement`.

| Decision | Legacy rule | Result | Date |
|---|---|---|---|
| Scheduled and expired states, all audiences, and a snapshot stay | Legacy PRD §14; legacy decision COM-01 (publish directly, manual archive) | Kept new, against the legacy | 2026-12-23 |
| A Markdown subset, never HTML | Legacy PRD §14 (plain text with fixed rendering rules) | Kept new | 2026-12-23 |
| An unread required announcement shows as a card on `/me/schedule` | Legacy PRD §14 (the home page shows it) | Followed in part | 2026-12-23 |
| Limits are announcement Settings parameters | None | Kept new (no hardcoded value) | 2026-12-23 |

## Attendance and HR rules in the backlog

| Decision | Legacy rule | Result | Date |
|---|---|---|---|
| Geofence per work location, plus a per-employee exception (for example a temporary flexible mode) | Legacy PRD §6.1, §6.2 | Followed in part: the axis stays the work location. Backlog row #20 | 2026-12-23 |
| HR corrects attendance directly with a mandatory reason; the Atasan decides an employee request | Legacy PRD §8.1 to §8.3; legacy decisions CAS-05, CAS-06, CAS-07 | Followed. Backlog row #26. The maker–checker wording was removed | 2026-12-23 |
| Break tracking with a general allowance | Legacy PRD §7.4 | Followed. New backlog row | 2026-12-23 |
| Bulk accounts by invite link; leave balance adjustment upload; migration from Talenta | Legacy PRD §18.3, §18.4, §16 | Followed. New backlog rows | 2026-12-23 |
| Business travel, onboarding, and discipline rows stay; each combines the legacy simplification | Legacy decisions HR-10, LIF-01, DIS-01, DIS-02 | Kept new, combined with the legacy input. Notes are in each row | 2026-12-23 |
| The history view, name tidy-up, selfie and GPS retention, and data pull rows stay | Legacy PRD §7.7, §17, §15.3, §11.5 | Followed. New backlog rows | 2026-12-23 |

## Payroll

| Decision | Legacy rule | Result | Date |
|---|---|---|---|
| Keep the full payroll target (calculation, tax, BPJS, payslip, payment export) | Legacy PRD §1 (the legacy computes no money; ADR-0007) | Kept new, against the legacy. The legacy attendance period and recap sections are input only | 2026-12-23 |

## Removed rows

The backlog rows removed by the review, with the legacy decision ID and the replacement rule, are in
[`README.md` → Removed rows](README.md#removed-rows). Do not copy that list here.
