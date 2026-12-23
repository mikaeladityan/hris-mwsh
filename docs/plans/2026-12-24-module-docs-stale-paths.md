# Plan: module docs — stale code paths

Date: 2026-12-24 · Branch: `docs/module-docs-stale-paths` (flow §2.0) · Tier: Fast · Job: docs
Modules: [act-as](../modules/act-as/README.md), [auth](../modules/auth/README.md), [activity-log](../modules/activity-log/README.md), [rbac](../modules/rbac/README.md), [organization](../modules/organization/README.md), [employee](../modules/employee/README.md), [settings](../modules/settings/README.md)

## Brief

- Goal: module docs name code paths that no longer exist. A scan of backticked `apps/`, `packages/`, and `scripts/` paths in `docs/modules/` finds 55 hits in 9 modules (one hit, `notification/README.md:89`, is a correct "Not found" line).
- Expected result: every line that points to the current code names a real path. Dated records keep their text, with a note that says so.
- Non-goals: no rewrite of module behavior, rules, or dated records. No full refresh of the act-as, auth, and activity-log docs: the next change to each module does that.

## Design

Cause: commit `40f88c54` (2026-12-21) imported act-as, auth, and activity-log docs written for the TypeScript stack (Prisma, BullMQ, SPA token). ADRs 0031 (Go API), 0032 (OpenAPI contract), 0033 (BFF session), and 0034 (River jobs) replaced it. Later Go refactors moved two more places (`aa917c2a` account administration, `6148d258` Data Master routes).

1. Current pointers: update to verified paths.
   - act-as: README `Owner modules` → `apps/api/internal/modules/me/actas.go`, `apps/api/internal/modules/user/grant.go`, `apps/api/internal/platform/rbac/actas.go`, `apps/api/internal/platform/httpx/middleware/guard.go`, `packages/contract/openapi/paths/me.yaml` and `user.yaml`, `apps/web/src/features/me/act-as/`. `api.md` and `data.md` header lines → the same routes (`me/routes.go:89-91`, `user/routes.go:42-44`), the OpenAPI spec, and goose migrations with `queries.sql`.
   - auth: README `Owner modules` → `apps/api/internal/modules/auth/` (cleanup `cleanup.go`, `jobs.go`), `packages/contract/openapi/paths/auth.yaml`. `data.md` source line → goose migrations and `queries.sql`; `data.md:54` → `apps/api/internal/platform/config/config.go:77` and `:204`, and drop the comparison with a variable that HRIS does not have. `ui.md:4` → `apps/web/src/app/(application)/account/` (the `/me` page moved; verify the file).
   - activity-log: README `Owner modules`, `api.md` route and contract lines, `data.md` schema line → `apps/api/internal/modules/activitylog/`, `apps/api/internal/platform/activity/`, `packages/contract/openapi/paths/activity-log.yaml`, `apps/web/src/features/activity-log/`, goose migrations.
   - organization BR13 (`README.md:131`): `user/assign.go` → `apps/api/internal/modules/rbac/service_account.go:179` (`assertRoleAssignable`) and `apps/api/internal/platform/accountadmin/accountadmin.go:75` (`RevokeSessions`).
   - rbac `README.md:10`: mark `#111` and `#114` as issues of the earlier repository.
2. Dated records stay as written, with one note each:
   - act-as, auth, activity-log READMEs: extend the import note. Dated sections keep the paths and issue numbers of their date; issue numbers before 2026-12-21 belong to the earlier repository.
   - act-as `ui.md` → "Session behavior in the web app", and the `flow.md` of act-as, auth, and activity-log: a note under the heading. It names the superseded parts (SPA token, Prisma, BullMQ), the ADRs, and the current code (`apps/web/src/lib/session.server.ts` `ActAsState`).
   - Go-era Codebase findings that moved (`employee/README.md:54`, `organization/README.md:63`, `settings/README.md:51` and `:536`): append "(moved to `<path>`, `<commit>`)" after the old path.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | docs | ARC | docs | `docs/modules/act-as/` (README, `api.md`, `data.md`), `docs/modules/auth/` (README, `data.md`, `ui.md`), `docs/modules/activity-log/` (README, `api.md`, `data.md`), `docs/modules/organization/README.md`, `docs/modules/rbac/README.md` | `module-documentation` | Each changed path exists (`ls`); each cited route or symbol matches `rg` in the code; the stale-path scan shows no hit in a changed pointer line | – |
| T2 | docs | ARC | docs | the three READMEs of T1 (notes), `docs/modules/act-as/ui.md`, `docs/modules/act-as/flow.md`, `docs/modules/auth/flow.md`, `docs/modules/activity-log/flow.md`, `docs/modules/employee/README.md`, `docs/modules/organization/README.md`, `docs/modules/settings/README.md` | `module-documentation` | Each remaining scan hit sits in a dated section with a note, or carries a "moved to" pointer; the ledger lists every remaining hit with its reason | T1 |
| T3 | docs | ARC | hand-off | – | none (hand-off) | Ledger row `self-review ARC`; review per `Code reviewer`; `branch-finish` with `stop before push`; end stop to the user | T1, T2 |

## Execution Context

- Plan approved: user, 2026-12-24 (Plan stop, flow §5; pointers fixed, dated records noted, no full rewrite)
- Execution mode: 1 (after the Plan stop; flow §5)
- Transport: inline
- Main executor: claude:sonnet (chosen by the user at the Plan stop; Agent subagent of this session)
- Code reviewer: codex CLI, model gpt-6.1-sol, effort high (optional for `docs/modules/`, chosen by the user)
- Review cap: 2
- Finish: stop before push
- GitHub tracking: no
- Team mode: solo
- Positions: SA=n/a; ARC=Mikael; BE=n/a; FE=n/a; QA=n/a

## Ledger

Format: `docs/ai-development-flow.md` §7. Each position adds a `self-review <code>` row before
its hand-off.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| docs | T1 | claude:sonnet (Agent subagent) | `de9272c2` → `6cfa89e6` | `ls` of each new path; `bash /tmp/stale-paths/scan.sh` | 0 | Pointers of act-as, auth, activity-log, organization BR13, and rbac issues updated |
| docs | T2 | claude:sonnet (Agent subagent) | `6cfa89e6` → `042b22cf` | `bash /tmp/stale-paths/scan.sh` | 0 | Notes in 3 READMEs, `act-as/ui.md`, 3 `flow.md`; "moved to" on 4 lines; hits 55 → 35, each remaining hit dated with a note, moved-to, or the correct `notification` "Not found" line |
| fix self-review | T1 | claude:opus-5-5 | `042b22cf` → `946eac0b` | `rg MeProfilePage` (cut by `head`) | 0 | Replaced the executor claim on `/me` with a wrong claim of its own; see r1 F1 and L601 |
| review DESIGN r1 | T1, T2 | codex:gpt-6.1-sol high (cli, read-only) | `946eac0b` | `codex exec -s read-only`, one inline slice of 201 lines | 0 | REVISE: F1–F3 medium, F4 low, all accepted; `docs/reviews/2026-12-24-module-docs-stale-paths-design-r1.md` |
| fix r1 | T1, T2 | claude:opus-5-5 | `946eac0b` → `8fbfd78e` | `lessons.ts check` | 0 | `/me` shows `SessionsCard` via `MeProfilePage compact`; `AssertRoleAssignable` and `StampSessions` in `accountadmin`; act-as routes 89-94; lesson L601. Deviation from the plan Design: it named `rbac/service_account.go:179` and `RevokeSessions`, both wrong (r1 F2, F3) |
| review DESIGN r2 | T1, T2 | codex:gpt-6.1-sol high (cli, read-only) | `8fbfd78e` | `codex exec -s read-only`, delta of 47 lines | 0 | APPROVED with F5 low (L601 index date, UTC vs WIB), accepted; `docs/reviews/2026-12-24-module-docs-stale-paths-design-r2.md` |
| review DESIGN r3 | T1, T2 | codex:gpt-6.1-sol high (cli, read-only) | `f27dbb78` | scope-limited round on the F5 fix (review-loop step 7) | 0 | APPROVED, no finding; `docs/reviews/2026-12-24-module-docs-stale-paths-design-r3.md` |
| self-review ARC | T3 | claude:opus-5-5 | `f27dbb78` → this commit | each new pointer opened at its line; scope against the plan | 0 | No rule meaning changed; dated text kept. Follow-up: `lessons.ts new` writes the UTC date (`.agents/skills/lessons-learned/scripts/lessons.ts:66`). Lessons: L601 |

## Record

QA report: n/a — documentation change, no endpoint, screen, or form

Lessons: PENDING
