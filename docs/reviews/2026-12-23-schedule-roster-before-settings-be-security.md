# Security review: schedule roster before Settings effective date (be)

Branch: `bugfix/schedule-roster-before-settings`. Plan: `docs/plans/2026-12-23-schedule-roster-before-settings.md` (T1).
Reviewer: claude:sonnet-5-5 (the builder; self-review). The CODE gate is a separate review.

Scope: apps/api/internal/modules/schedule
Skill: backend-security-review

## Findings

none. Checked:
- The change adds one error mapping in `rosterPeriod`. The route chain (Authenticate, RequireActive, RequirePerm, Validate) and the location scope check (`authorizeLocation`, 404 outside scope) run before it and stay unchanged.
- The 422 message is fixed text with no input echo and no Settings value. No stack, no internal key name reaches the client.
- No SQL change, no new query, no new write, no new secret.
- The error moves from 500 to 422 only for a date that no Settings version covers. Other errors keep their kind.

Remediation: none needed.

Re-review: not needed; no finding.

Status: PASS
