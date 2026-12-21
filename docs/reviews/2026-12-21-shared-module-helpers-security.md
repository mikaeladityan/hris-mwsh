# Security review: shared-module-helpers (Fast security check)

Branch: `refactor/shared-module-helpers`. Reviewed diff: `c6a7b2c..HEAD` (commits f2e7922 T1, d051619 T2).
Reviewer: claude:sonnet-5-5 (the building session).

Scope: apps/api (`internal/platform/db`, `internal/platform/httpx/middleware`, `internal/platform/rbac`, `internal/modules/{rbac,user,master,me,auth,activitylog}`)

Skill: backend-security-review (Fast security check, `docs/ai-development-flow.md` §2.1)

Section result: no finding.

## What changed

- T1: new `platform/db/pgvalue.go`: `TextFromPtr`, `PtrFromText`, `TextOrNull`, `SubstringPattern`, `SubstringSearchText`, `ErrorCode`. The module copies are deleted. Bodies are identical to the copies.
- T2: new `middleware.UserFromRequest` (returns the 401 `httpx.Unauthorized("", "")` when the context has no user) and `rbac.RoleDisplayName`. The module copies are deleted.

## Checklist coverage

- S01 (authorization): no route chain changes. `rbac/routes.go:39`, `user/routes.go:21`, `me/routes.go:37` still run `Authenticate` and `RequireActive` first; `RequirePerm` is unchanged (`me` keeps the S01 exception). No route is added or removed.
- S01 behavior change, one place: the rbac copy of `requestUser` ignored the `ok` flag. The shared function returns 401 when the user is missing. Every rbac route runs `Authenticate` first, so the 401 cannot occur on a real route. A missing user now fails closed instead of running with a zero `auth.User`. This is a hardening, not a regression. Test: `TestUserFromRequestWithoutUserIs401`.
- `rbac/handler_division.go`: the `visibility != active` branch now reads the user with the error form and keeps the `HasPerm(SystemDivisionManage)` check and the same 403 message. The user is read only inside that branch, as before.
- S05, S10: the actor still comes from `auth.UserFrom(ctx)` through `UserFromRequest`; no body or path value is used.
- D04, D05 (SQL): no query or `queries.sql` change. `SubstringPattern` escapes `\`, `%`, `_` with the same replacer as the three copies. Test: `TestSubstringPattern`.
- `SubstringSearchText("")` is NULL (no filter), the same as `searchParam` and `contains`. `TextOrNull` keeps the `""` is NULL rule of `nullableText`.
- E04, S03: no error text, log, or response field changes. `ErrorCode` reads the SQLSTATE only, as `pgCode` did.
- A08 (layer rule): `platform/` imports no `modules/`. `bun run --cwd apps/api gate` runs archtest: exit 0.
- S08 (dependencies): no `go.mod` or lockfile change.

## OWASP coverage

- Integrity classes: idempotency n/a (no new effect or POST); races n/a (no write path change); N+1 not found (no query added; `git diff` shows no query inside a loop).
- A01: not found, route chains unchanged (above). A02: n/a, no config. A03: n/a, no dependency. A04: n/a, no crypto. A05: not found, no SQL or log change; the ILIKE escaper is unchanged. A06: n/a, no design change. A07: n/a, no auth flow change. A08: not found (no activity-log or history change). A09: n/a, no log change. A10: not found, the error type of the missing user is the same `*httpx.AppError` 401.
- API1–API10: API1/API5 not found (routes and scope checks unchanged); API2 not found (authentication chain unchanged); API3, API4, API6–API10 n/a (no response field, limit, flow, SSRF, inventory, or third-party change).

Findings: none

Remediation: none needed.

## Verification

| Command | Exit | Last output |
| --- | --- | --- |
| `bun run --cwd apps/api gate` (T1) | 0 | `0 issues.` archtest ok |
| `bun run --cwd apps/api test` (T1) | 0 | 27 packages ok |
| `bun run --cwd apps/api gate` (T2) | 0 | `0 issues.` archtest ok |
| `bun run --cwd apps/api test` (T2) | 0 | 27 packages ok |

Re-review: the orchestrator runs `bun run check:security -- --base <merge-base> --head HEAD` at O7 and records its output here if it differs.

Status: PASS
