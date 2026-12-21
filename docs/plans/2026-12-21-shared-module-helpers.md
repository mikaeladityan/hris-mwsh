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

## Record

QA report: n/a — a refactor with no behavior change; the existing tests are the proof.

Lessons: PENDING
