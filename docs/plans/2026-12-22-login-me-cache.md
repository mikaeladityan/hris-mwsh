# Plan: Login shows an error page before the Dashboard

Date: 2026-12-22 · Branch: `bugfix/login-me-cache` (flow §2.0) · Tier: Bug · Job: bugfix
Modules: [auth](../modules/auth/README.md)

## Brief

- Goal: a sign-in from a server-rendered `/login` shows an error page for about 3 seconds.
- Expected result: a correct sign-in opens the Dashboard directly and reads `/me` once.
- Non-goals: no change to the session, the cookie, the API, the permissions, or the retry policy.

## Design

- Symptom: "Gagal Memuat Halaman", `Missing queryFn: '["auth.me",null]'`, in 3 of 3 browser runs. The Dashboard opens after 3.5 s.
- Trigger: load `/login` without a session, then sign in with a correct password.
- Expected result, source: the `resolveShell` comment in `apps/web/src/features/auth/auth.shell.ts` says a login removes the `AUTH_ME_KEY` entry (`removeQueries`).
- Root cause: `apps/web/src/features/auth/use.auth.ts`, `useFormAuth` → `onSuccess`, calls `invalidateQueries` with `type: "all"`. The server render of `/login` leaves a failed `/me` entry (401), and a hydrated entry has no `queryFn`. The refetch fails and retries for 3 s. `resolveShell` joins that fetch and gets its error.
- Fix: call `removeQueries({ queryKey: [AUTH_ME_KEY] })`, as logout does. The guard then reads `/me` with its own `queryFn`.
- Probe in a scratch worktree: 0 of 3 runs show the error, and the Dashboard opens in 0.4 to 0.7 s.
- Tier check: this changes a cache call only. It changes no auth rule, so it hits no Standard trigger.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | fe | FE | hook | `apps/web/src/features/auth/use.auth.ts`, `apps/web/src/test/auth/use.auth.login-cache.test.tsx` | `frontend-testing` | `bun run --cwd apps/web test src/test/auth` (fails first) | – |

## Execution Context

- Plan approved: user, 2026-12-22 (Plan stop, flow §5)
- Execution mode: 1 (after the Plan stop; flow §5)
- Transport: inline
- Main executor: claude:opus-5.6
- Code reviewer: codex:gpt-6.3-astra high
- Review cap: 5
- GitHub tracking: ya (issue #82)
- Finish: push + PR to `staging` when the final checks pass (user, 2026-12-23)
- Team mode: solo
- Positions: SA=n/a; ARC=Mikael; BE=n/a; FE=Mikael; QA=Mikael

## Ledger

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| build | T1 | claude:opus-5.6 | 4857b95 → 47b1204 | `bun run --cwd apps/web test src/test/auth` | 0 | RED before the fix: 2 failed. After: 22 files, 149 tests passed |
| build | T1 | claude:opus-5.6 | 47b1204 | `bun run --cwd apps/web typecheck` | 0 | no output |
| browser | T1 | claude:opus-5.6 | 47b1204 | sign-in in headless Chrome, 3 runs | 0 | no error page; Dashboard after 0.4 to 0.6 s (before: 3 of 3 with the error, 3.5 s) |
| verify | T1 | claude:opus-5.6 | ba1bee8 | `bun run --cwd apps/web gate` | 0 | 0 convention errors, arch 15 passed, typecheck clean, logic 1251 passed |
| verify | T1 | claude:opus-5.6 | ba1bee8 | `bun run --cwd apps/web test:ui` | 0 | 755 passed |
| review-CODE | r1 | codex:gpt-6.3-astra high | ba1bee8 → 37b7564 | `codex exec -s read-only` | REVISE, ba1bee8, 3 open high/medium | 4 findings, all accepted: `docs/reviews/2026-12-22-login-me-cache-code-branch-r1.md` |
| verify | T1 | claude:opus-5.6 | 37b7564 | `bun run --cwd apps/web test src/test/auth`; `typecheck`; `verify-greps.ts` | 0 | 149 passed; typecheck clean; no hit |
| review-CODE | r2 | codex:gpt-6.3-astra high | 37b7564 | `codex exec -s read-only` | REVISE, 37b7564, 1 open high/medium | 3 findings, all accepted: `docs/reviews/2026-12-22-login-me-cache-code-branch-r2.md` |
| review-CODE | r3 | codex:gpt-6.3-astra high | 004d6dd | `codex exec -s read-only` | APPROVED, 004d6dd, 0 open high/medium | `docs/reviews/2026-12-22-login-me-cache-code-branch-r3.md` |
| verify | T1 | claude:opus-5.6 | 004d6dd | `bun run --cwd apps/web gate`; `test:ui` | 0 | logic 1251 passed; UI 755 passed |
| self-review FE | T1 | claude:opus-5.6 | 004d6dd | `frontend-security-review` checklist | – | `docs/reviews/2026-12-22-login-me-cache-fe-security.md`, no finding |
| verify | merge | claude:opus-5.6 | 62f8f628 | web gate steps, `test:ui`, `build`, `verify-greps.ts` | 0 | conventions 0 error, arch 15, logic 1730, UI 1383 passed; build and greps clean |
| verify | merge | claude:opus-5.6 | 62f8f628 | `check:security`, parity, `check:bun`, `check:plan-gate`, `check:golden`, `test:scripts` | 0 | security PASS (16 files, 1 scope); parity 0 error; scripts 363 passed with Git 2.50 (Git 2.34 fails one `merge-tree` test) |
| verify | merge | claude:opus-5.6 | 62f8f628 | `bun run --cwd apps/api test` | 1 | no single full run was green. Run 1: `announcement` and `calendar` failed, Redis with 16 databases. Run 2 (64 databases, as CI): `me` and `employee` hit the 10-minute limit on a loaded host. Both passed alone. Each of the 46 packages passed at least once. No lesson: L592 covers the Redis slots |
| review-CODE | r4 | codex:gpt-6.3-astra high | 62f8f628 | `codex exec -s read-only` | 1 | PENDING: the Codex usage limit blocks the run until 2026-12-27. The merge changed only the lesson id in the reviewed diff |

## Record

Bug: a sign-in shows "Gagal Memuat Halaman" with `Missing queryFn` for about 3 s before the Dashboard.
Root cause: `useFormAuth` refetched the hydrated `/me` entry, which has no `queryFn` — evidence: `apps/web/src/features/auth/use.auth.ts` `onSuccess`, the failing test, and 3 browser runs.
Fix: `removeQueries` instead of `invalidateQueries` for `AUTH_ME_KEY` (47b1204)
Test: `use.auth.login-cache.test.tsx` — 2 tests failed before, pass after
Verification: `test src/test/auth` 149 passed; `typecheck` exit 0; browser 3 of 3 clean. The web gate and `test:ui` ran on 004d6dd (ledger). The full gate on the final commit waits for `branch-finish`.
Security: none — checked: `docs/reviews/2026-12-22-login-me-cache-fe-security.md`; scan: `security-quality: PASS (15 changed files, 1 security scope(s))`
Review: r1 REVISE, fixed; r3 APPROVED (`docs/reviews/2026-12-22-login-me-cache-code-branch-r3.md`)
Related risks: 4 modules also call `invalidateQueries` with `type: "all"`: `rbac/rbac-keys.ts`, `user/use.user.ts`, `user/act-as-grant/use.act-as-grant.ts`, and `me/notification/` (`use.push.ts`, `use.notification.ts`). A hydrated entry with no observer can fail there in the same way. No symptom was reproduced, so this job does not change them.
QA report: n/a — Bug tier (`docs/qa/README.md` → When a report is required)
Lessons: L600 (L589 in the review records, before the merges of staging)
