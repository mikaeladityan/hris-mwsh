# Plan: shared module helpers

Date: 2026-12-21 · Branch: `refactor/shared-module-helpers` (flow §2.0) · Tier: Fast (user override, 2026-12-21; the rule gives Standard for more than one module) · Job: refactor
Modules: `rbac`, `user`, `master`, `me`, `auth`, `activitylog` (Go API only)

## Brief

- Goal: remove the helper copies that the 2026-12-21 backend audit found. AGENTS.md → Coding guidelines 3:
  a pattern that appears a second time moves into the shared place.
- Expected result: one definition per helper in `apps/api/internal/platform/`; every module calls it.
  Behavior, status codes, and messages stay the same; the existing tests pass unchanged.
- Non-goals: no contract, query, or migration change. `decodeBody` stays per module: its two copies answer
  different messages. `assertRoleAssignable` stays per module: its rules differ by design.

## Design

Copies found at 6845a55 (`grep` of `^func` names and bodies):
1. `*string → pgtype.Text`, nil is invalid: `rbac/helpers.go:186` `narg`, `user/service.go:33` `textParam`, `me/service.go:106` `pgText`.
2. `pgtype.Text → *string`: `rbac/helpers.go:169` and `user/service.go:26` `textPtr`, `me/service.go:72` `optString`.
3. `string → pgtype.Text`, "" is invalid: `auth/service.go:129` `nullableText`, `activitylog/service.go:35` `text`.
4. ILIKE substring: `likeEscaper` at `user/service.go:41`, `master/service.go:15`, `activitylog/service.go:38`;
   `searchParam` at `user/service.go:43` and `master/service.go:17`; `contains` at `activitylog/service.go:40`.
5. `pgCode`: `rbac/service.go:38`, `user/errors.go:41`.
6. `requestUser`: `rbac/handler.go:119`, `user/handler.go:69`, `me/routes.go:22` (`auth.UserFrom` plus a 401).
7. `roleDisplayName`: `rbac/helpers.go:88` (`roleSeparator` " · "), `user/service.go:24`.

Groups 1–5 go to `internal/platform/db` (the package already owns pgx; one new file). Group 6 goes to the
platform package that already joins `auth.UserFrom` and `httpx` errors without an import cycle; group 7 goes
to `internal/platform/rbac`. Names follow the domain, not the old local names. `platform/` never imports
`modules/` (A08); the archtest proves it. Each module keeps a local name only when it adds behavior
(`rbac` `nargNonEmpty` stays).

Coverage: the existing module and route tests cover every caller. New unit tests cover each new platform function.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | be | BE | platform | `apps/api/internal/platform/db/` (one new file and its `_test.go`); callers in `apps/api/internal/modules/{rbac,user,master,me,auth,activitylog}/` | `backend-dev-flow`, `backend-testing` | new platform tests fail first (RED), then pass; the grep G1 of note N1 prints nothing (positive control: 16 lines at 6845a55); `bun run --cwd apps/api gate`; `bun run --cwd apps/api test` | – |
| T2 | be | BE | platform | the platform package for `requestUser` and `apps/api/internal/platform/rbac/` (with tests); callers in `apps/api/internal/modules/{rbac,user,me}/` | `backend-dev-flow`, `backend-auth`, `backend-testing` | new platform tests fail first, then pass; the grep G2 of note N1 prints nothing (positive control: 5 lines at 6845a55); `bun run --cwd apps/api gate`; `bun run --cwd apps/api test`; Fast security check evidence `docs/reviews/2026-12-21-shared-module-helpers-security.md` and `check:security` PASS; hand-off: `branch-finish`, end stop to the user | T1 |

N1 — greps, run from the repo root:

```bash
rg -n -e '^func (narg|textParam|pgText|textPtr|optString|nullableText|text|searchParam|contains|pgCode)\(' -e '^var likeEscaper' apps/api/internal/modules   # G1
rg -n -e '^func (requestUser|roleDisplayName)\(' apps/api/internal/modules                                                                       # G2
```

## Execution Context

- Plan approved: user, 2026-12-21 (Plan stop, flow §5); GitHub tracking: no
- Execution mode: 1 (after the Plan stop; flow §5)
- Transport: inline. When the Main executor is not this session, hand the plan mini to that
  executor's session; it runs inline there. A plan mini never goes to the `orchestrator`
- Main executor: claude:sonnet (Orca worker in worktree `ref-helpers`), chosen by the user 2026-12-21
- Code reviewer: codex:gpt-6-luna medium
- Review cap: 2 (user, 2026-12-21)
- Finish: push + draft PR + CI check (user, 2026-12-21)
- Team mode: solo
- Positions: SA=n/a; ARC=n/a; BE=Mikael Aditya N; FE=n/a; QA=n/a

## Ledger

Format: `docs/ai-development-flow.md` §7. Each position adds a `self-review <code>` row before
its hand-off.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| launch | T1–T2 | claude:sonnet (Orca `ctx_ed66adecc0a5`) | c6a7b2c | `orca orchestration worker-start --run run_1418f4797da8 --spec-file /tmp/hris-audit/spec-helpers.md` | 0 | T1 done; T2 stopped before any edit: `rbac/unit_test.go` `TestRoleDisplayName` calls the local copy |
| T1 | T1 | claude:sonnet | c6a7b2c → f2e7922 | platform/db tests RED then GREEN; G1; `bun run --cwd apps/api gate`; `bun run --cwd apps/api test` | 0 | `platform/db/pgvalue.go` + tests; G1 prints nothing |
| decision | T2 | claude:opus | f2e7922 | `orca orchestration send` (follow-up `ctx_04185aba419e`) | 0 | Move `TestRoleDisplayName` verbatim to `platform/rbac`; same input and expected value. No lesson: `feature-plan/references/plan-checks.md` (L055) already says to grep tests for each removed symbol; the plan author skipped that grep |
| T2 | T2 | claude:sonnet | f2e7922 → d051619 | platform tests RED then GREEN; G2; `bun run --cwd apps/api gate`; `bun run --cwd apps/api test` | 0 | `middleware.UserFromRequest`, `rbac.RoleDisplayName`; G2 prints nothing; rbac's old helper ignored `ok`, the new one answers 401 (every rbac route runs Authenticate first) |
| security | – | claude:sonnet | d051619 → 2ec4c6b | backend-security-review on the branch diff | 0 | `docs/reviews/2026-12-21-shared-module-helpers-security.md`: 0 findings, Status PASS |
| self-review BE | – | claude:sonnet | 2ec4c6b | backend-security-review checklist | 0 | see security |
| verify (orchestrator) | – | claude:opus | 2ec4c6b | `check-commit-msg`, `check:plan-gate`, `check:golden`, `check:positions`, `check:bun`, `apps/api gate`, `apps/api test`, `vulncheck`, `check-parity --strict`, `check:security` | 0 | every command exit 0; `security-quality: PASS (33 changed files, 1 security scope(s))`; G1 and G2 print nothing |
| review CODE r1 | – | codex:gpt-6-luna medium | 2ec4c6b | two halves (L101): `/tmp/hris-audit/helpers-code-t1.txt`, `helpers-code-t2.txt` | 0 | both APPROVED, no finding; `docs/reviews/2026-12-21-shared-module-helpers-code-branch-r1-t1.md`, `-t2.md` |

## Record

Verify (final code commit 2ec4c6b): `check-commit-msg`, `check:plan-gate`, `check:golden`, `check:positions`, `check:bun`,
`bun run --cwd apps/api gate`, `bun run --cwd apps/api test` (`go test -race`, every package ok), `vulncheck`,
`check-parity --strict`: all exit 0. `check:security`: `security-quality: PASS (33 changed files, 1 security scope(s))`.
G1 and G2 of note N1 print nothing (positive controls 16 and 5 lines at 6845a55).
Review: CODE r1 APPROVED at 2ec4c6b (two halves).

QA report: n/a — a refactor with no behavior change; the existing tests are the proof.

Lessons: none — the one incident (T2 stop) is covered by `plan-checks.md` L055; no failed command or accepted finding
Fold due: 18 active lessons
