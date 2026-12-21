# Review: division name unique — DESIGN+PLAN r1

Stage: DESIGN+PLAN (Standard) · Reviewer: codex:gpt-6-luna medium, read-only (`codex exec -s read-only`) · Reviewed commit: 7abfeaa · Date: 2026-12-21

## Reviewer reply

```text
Verdict: REVISE  
Summary: [Certain] The index expression matches the sibling check’s root grouping, case folding, hidden-row behavior, and update exclusion through the service check. The plan’s migration probe P1 cannot run as written because `cmd/migrate` has no `up-to` command; the AC10 race setup also does not reliably test a write blocked by the index.

Findings:
- id: F1
  severity: medium
  rule: D11
  path: docs/plans/2026-12-21-division-name-unique.md
  evidence: N1 P1 says to migrate with “goose `up-to 1` through a copy of the file set, or apply `00001` first.” `cmd/migrate/main.go` accepts only `up`, `down`, and `status`; `up` applies all migrations. Applying `00001` first cannot be done with this command once `00002` is embedded.
  fix: Specify a supported way to create the baseline-only database, such as using a temporary migration file set containing only `00001`, and state how the probe will verify that failed `00002` leaves no index or migration record applied.
- id: F2
  severity: medium
  rule: D13, D14
  path: docs/plans/2026-12-21-division-name-unique.md
  evidence: N2 AC10 says the test transaction inserts a sibling without the advisory lock and holds it, while the API takes the service advisory lock and waits on the index. A normal unique-index conflict waits on an uncommitted conflicting row only if the API reaches its `INSERT` or `UPDATE`; the service’s sibling-name check can detect that row only after it commits, and the API’s advisory lock does not serialize with the test transaction. If that check reports a conflict, the API returns 409 before an index wait, so the specified wait condition is not assured.
  fix: Define a deterministic synchronization that proves the API reached the unique-index write while the conflicting row remains uncommitted, or revise AC10’s test to verify the relevant concurrent-writer outcome without requiring an index wait.
- id: F3
  severity: low
  rule: -
  path: docs/modules/rbac/README.md
  evidence: BR8 says the name is unique among Divisions with the same parent, case-insensitive; the index expression `(COALESCE(parent_id, ''), lower(name))` enforces that rule for roots and non-roots. AC8/AC9 cover case variants, AC9 and BR8 include hidden rows, and the update service excludes only the current row in its precheck. The index itself needs no excluded ID because it checks the resulting table state.
  fix: None required.

Coverage: Read the full plan and README. Read `service_division.go`, `queries.sql` lines 1–120, the initial migration, the requested `division_test.go` ranges, and `cmd/migrate/main.go`. Checked the specified migration/index behavior, AC8–AC11, AB2, D11/D13/D14, and plan task ownership, skills, verification, and dependencies.  
Limitations: The requested rule catalog and AGENTS sections were read, but command output was truncated; I could not verify the exact text of every requested rule row or AGENTS subsection.```

## Dispositions

| ID | Severity | Disposition | Evidence |
|---|---|---|---|
| F1 | medium | accepted | `cmd/migrate/main.go` accepts only up, down, status. N1 P1 now uses `go tool goose ... up-to 1` (`apps/api/go.mod:8` lists the goose CLI as a tool) and checks that the failed `00002` leaves no index and no version 2 row. Lesson: no lesson — a one-step slip in a probe command, fixed before any execution |
| F2 | medium | rejected | The test row is uncommitted, so under READ COMMITTED `DivisionSiblingNameTaken` cannot see it and the service check passes; the API write then waits on the unique index for the test transaction. The test commits only after `pg_stat_activity` shows the API backend waiting on a lock, so the 409 cannot come from the service check. The same mechanism reproduced `bugfix/address-default-race` deterministically (RED 500, GREEN 404). N2 now states this sequence and the query prefix it waits on |
| F3 | low | no change | The reviewer confirms the index matches BR8; no fix required |
