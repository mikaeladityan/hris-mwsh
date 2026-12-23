# Review: module docs stale code paths — DESIGN round 1

- Reviewed commit: `946eac0b` (diff `de9272c2..946eac0b` on `docs/modules`)
- Reviewer: Codex CLI 0.179.0, model `gpt-6.1-sol`, effort `high`, `codex exec -s read-only` (optional review, chosen by the user)
- Author: claude:sonnet (executor), claude:opus-5-5 (coordinator)
- Stage: DESIGN (module docs pointer fix), one slice of 201 excerpt lines pasted inline (L597)
- Verdict: REVISE (3 medium, 1 low)

The reviewer replied in Indonesian. The findings are summarized in English; the dispositions follow each one.

## Findings

### F1 — medium — `docs/modules/auth/ui.md:6`

Evidence: the claim that `AccountHubPage` has no sessions card is wrong. `apps/web/src/features/me/components/account-hub.tsx:79` renders `<MeProfilePage compact />`, and `MeProfilePage` renders `<SessionsCard />` (`apps/web/src/features/me/components/index.tsx:210`).

Disposition: **accepted.** The coordinator wrote that claim in `946eac0b` from a grep cut by `head`. `auth/ui.md` now says both `/account` and `/me` show `SessionsCard`. Lesson L601.

### F2 — medium — `docs/modules/organization/README.md:131` (also `:63`, `employee/README.md:54`)

Evidence: User (`apps/api/internal/modules/user/service.go:527`) and the Organization job (`apps/api/internal/modules/organization/jabatan_job.go:155`) call `accountadmin.AssertRoleAssignable` (`apps/api/internal/platform/accountadmin/accountadmin.go:245`), not `rbac/service_account.go:179`.

Disposition: **accepted.** All three pointers name `accountadmin.go:245` (`AssertRoleAssignable`). The plan Design named the `rbac` copy; the ledger records the deviation.

### F3 — medium — `docs/modules/organization/README.md:131` (also `:63`)

Evidence: `RevokeSessions` (`accountadmin.go:75`) ends sessions of an inactive account. A Jabatan change calls `StampSessions` (`accountadmin.go:95`; callers `user/service.go:539`, `organization/jabatan_job.go:179`), which keeps the sessions and voids old access tokens.

Disposition: **accepted.** BR13 cites `StampSessions`. The dated line 63 keeps "A Jabatan change revokes sessions" and adds that SP-BR12 replaced it with `StampSessions`. The BR13 rule text does not name a revoke, so its meaning stays.

### F4 — low — `docs/modules/act-as/api.md:12`

Evidence: `me/routes.go:89-91` covers the status, the targets, and a comment; the session start, resume, and end routes are on lines 92–94.

Disposition: **accepted.** The pointer is `me/routes.go:89-94`.

Coverage (reviewer): every new path and `path:line` of the diff, opened at the reviewed commit; routes against the Go route files; migrations `00001`, `00011`, `00012`; ADRs 0031–0034; scope of T1 and T2.

Limitations (reviewer): the move history in `aa917c2a`, `cf82d21e`, and `6148d258` was not checked; no tests or gates.

Candidate lessons: L601 (absence concluded from a grep cut by `head`).
