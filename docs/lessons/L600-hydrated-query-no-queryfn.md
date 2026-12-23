# L600 — A hydrated query has no queryFn, so a refetch of it fails

Date: 2026-12-22 · Area: frontend · Source: browser · Status: active
Keywords: invalidateQueries, removeQueries, hydrate, queryFn, login

## Symptom

After a correct sign-in, the error page showed `Missing queryFn: '["auth.me",null]'` for about 3 seconds, in 3 of 3 browser runs.

## Cause

The server render of `/login` left a failed `/me` entry. A hydrated entry has no `queryFn` until an observer or a fetch gives it one. `invalidateQueries` with `type: "all"` refetched it, and `resolveShell` joined that failing fetch.

## Rule

Remove a server-hydrated query with no observer; do not refetch it with invalidateQueries type all.

## Guard

`apps/web/src/test/auth/use.auth.login-cache.test.tsx`. It uses `MakeQueryClient`, because a client with `retry: false` hides the bug. The FD05 exception and `frontend-auth` → Login and logout hold the rule.

## Evidence

Commit `47b1204`; plan `docs/plans/2026-12-22-login-me-cache.md`.
