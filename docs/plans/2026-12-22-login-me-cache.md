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
- Finish: stop before push
- Team mode: solo
- Positions: SA=n/a; ARC=Mikael; BE=n/a; FE=Mikael; QA=Mikael

## Ledger

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|

## Record

QA report: n/a until the fix is done

Lessons: pending
