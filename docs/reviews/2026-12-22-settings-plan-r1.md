# Review: settings — PLAN r1

Stage: PLAN · Reviewer: codex:gpt-6-luna medium, `cli` row (`codex exec -s read-only`, Codex 0.179.0) · Reviewed commit: fab4741 · Date: 2026-12-22

Three slices (P1 plan lines 1–56, P2 57–83, P3 84–180).

## Slice P1 reply

```text
Verdict: REVISE  
Summary: [Certain] T1–T13 include one medium gap: the verification for the config change cannot exercise the migration command’s configuration loading path. The other listed task fields, dependencies, and cited rules I checked did not reveal an open issue.

Findings:
- id: F1
  severity: medium
  rule: L007
  path: docs/plans/2026-12-22-settings.md:8
  evidence: T8 changes `config.go` and `.env.example`, but verifies the timezone default and invalid zone only with `config.Load`. The migration command calls `config.Load` before its command switch, so `migrate status` also requires the timezone setting to be valid. The T8 verification does not check that behavior.
  fix: Add a `migrate status` check with the timezone unset and with an invalid timezone; confirm the default succeeds and the invalid value fails.

Coverage: `docs/plans/2026-12-22-settings.md` 1–40, 41–56; `docs/modules/settings/api.md` 1–40, 41–80; `docs/modules/settings/data.md` 60–100; `apps/api/cmd/migrate/main.go` 29–40, 41–80; `apps/api/internal/platform/config/config.go` 1–40; `.agents/skills/feature-plan/SKILL.md` Task rules and Ownership rules.  
Limitations: The supplied plan slice ends at T13. I could not assess later tasks or their verifications.
```

## Slice P2 reply

```text
Verdict: REVISE  
Summary: T14–T35 contain two open plan issues. T20 runs before the contract lock, and T16 includes shared worker files that conflict with ownership rules.

Findings:
- id: F1
  severity: high
  rule: Contract first; Ownership rules
  path: docs/plans/2026-12-22-settings.md:20
  evidence: T20 depends on T7, but T6 is the contract lock and does not precede T20. T20 consumes settings API types, so its frontend work can start before the required contract lock.
  fix: Make T20 depend on T6 and ensure it starts only after the contract lock exists.
- id: F2
  severity: high
  rule: Ownership rules
  path: docs/plans/2026-12-22-settings.md:16
  evidence: T16 assigns `apps/api/internal/platform/jobs/jobs.go` and `apps/api/cmd/worker/jobs.go` to BE. The ownership rules assign backend wiring such as `cmd/worker` to ARC in team mode, and `platform/jobs` is outside the module-owned backend paths.
  fix: Assign worker wiring to ARC, or narrow T16 to module-owned job code and create an ARC task for shared wiring.

Coverage: docs/plans/2026-12-22-settings.md:57-83; docs/modules/settings/ui.md:94-120, 460-475; docs/modules/settings/flow.md:40-70, 130-150; apps/api/cmd/worker/jobs.go; apps/api/internal/platform/jobs/jobs.go:1-30; .agents/skills/feature-plan/SKILL.md:123-162, 215-250.

Limitations: I could not verify rule citations individually because the requested backend/frontend rule catalog grep was not completed.
```

## Slice P3 reply

```text
Verdict: REVISE  
Summary: **[Certain]** The coverage table includes every BR and AC, and each track has a single listed owner. The contract task’s ownership conflicts with the dependency note: contract work includes migration files, while T8 and T9 also own the settings database migration sequence.

Findings:
- id: F1
  severity: medium
  rule: -
  path: docs/plans/2026-12-22-settings.md:135
  evidence: Ownership assigns `apps/api/migrations/` to the contract track. N2 says T6 creates `00003_settings.sql`, while N6 assigns `apps/api/internal/platform/db/queries.sql` and `store/` to T8 and T9 in sequence. If T8 or T9 also creates or updates the migration, the plan does not identify one exclusive owner for that file.
  fix: Assign the migration file to one task and remove it from the other track’s write set, or state explicitly that T8 and T9 do not write migration files.

Coverage: `docs/plans/2026-12-22-settings.md` lines 84–180; `apps/web/src/features/rbac/permission/permission-scopes.ts` lines 1–40; `scripts/parity/allowlist.ts` (full file); `apps/api/internal/platform/httpx/middleware/guard_test.go` lines 265–280; `docs/modules/settings/README.md` lines 200–260.  
Limitations: The requested feature-plan Task rules and Ownership rules sections, and backend/frontend rule catalogs were not provided as read access in this review context, so I could not check task requirements or validate cited rule IDs.
```

## Dispositions

- P1 F1 accepted. T8 Verification now runs `migrate status` with the zone unset (exit 0) and with an unknown zone (exit 1). The rule cited (L007) is a lesson, not the reason; the reason is that `cmd/migrate` calls `config.Load` (`apps/api/cmd/migrate/main.go:34`).
- P2 F1 rejected. T20 depends on T7, and T7 depends on T6, the contract lock. T20 cannot start before the lock.
- P2 F2 rejected. The rule quoted is the team-mode rule. This job runs in solo mode (`Execution Context` → Team mode), where the `be` track owns backend wiring (`feature-plan` → Ownership rules: "`be` owns … the wiring in `apps/api/internal/app/app.go`"). `cmd/worker/jobs.go` is that wiring for jobs (`apps/api/cmd/worker/jobs.go:16-17`).
- P3 F1 accepted (clarity). N6 now says no `be` task writes `apps/api/migrations/`; a later table change is a contract change through the `be` owner.
