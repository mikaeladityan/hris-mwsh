# Security review: remove-erp-residue (Fast security check)

Branch: `feature/settings-erp-cleanup`. Reviewed diff: `origin/staging` (`460cf03`)`..HEAD`.
Reviewer: claude:claude-opus-5-5 (the building session).

Scope: apps/api (`internal/platform/auth/user.go`, `internal/platform/rbac/rbac.go`, tests), apps/web (`src/components`, `src/features/rbac/permission`, `src/features/me/act-as`, `src/hooks`, `src/lib`, `src/styles.css`, `src/types/env.d.ts`, tests)

Skills: backend-security-review and frontend-security-review (Fast security check, `docs/ai-development-flow.md` §2.1)

Section result: no finding.

## What changed in production source

- apps/api: two comment lines (`auth/user.go:25`, `rbac/rbac.go:2`). No code change.
- apps/web comments: `can.tsx`, `use.act-as-session.ts`, `use-command-outcome.ts`, `use-command-attempt-slot.ts`,
  `print-host.ts`, `list-report-toolbar.tsx`.
- `use.permission.ts`: the `inventory` sub-group label (`INVENTORY_SUB`, `moduleLabel`) is removed. The group label is
  `permission.group ?? permission.module`. Display grouping only; the key set that the editor sends is the same.
- `print-report.ts` and `print-report.tsx`: static signature labels "( PPIC )" → "( Staf HR )" and
  "( Direktur / CSCO )" → "( Direktur )". The prepared-by name still goes through `escapeHtml`.
- `menu-search.tsx`: one Indonesian hint text.
- `styles.css`: the unused `--highlight` tokens are removed. No reader is left (`rg` in `apps/web/src`).
- `env.d.ts`: the unused `VITE_PO_PRINT_*` types are removed. No reader is left; `.env.example` drops them too.
- `clean-trash-message.ts`: deleted, with its test. No importer is left.

## Checklist coverage

- S01, S05 (authorization): no route, guard, `RequirePerm`, or `<Can>` logic change. The `<Can>` change is a doc comment.
- FS02, FS03 (XSS): the print HTML builder keeps `escapeHtml` on every interpolated value. The new labels are constants.
- FS05 (client env): two fewer `VITE_` variables; none held a secret.
- D04, D05 (SQL): no query, migration, or `queries.sql` change.
- E04, S03 (errors and logs): no error text or log change.
- S08 (dependencies): no `go.mod`, `package.json`, or lockfile change.
- Tests: fixture names change to HRIS terms. No assertion is removed, skipped, or weakened.

## OWASP coverage

- Integrity classes: idempotency n/a (no write path change); races n/a (no write path change); N+1 n/a (no query or API call added).
- A01: not found, no access control change. A02: not found, two unused client env types removed. A03: n/a, no dependency.
  A04: n/a, no crypto. A05: not found, print output stays escaped. A06: n/a, no design change. A07: n/a, no auth flow
  change. A08: n/a, no integrity path change. A09: n/a, no log change. A10: n/a, no error handling change.
- API1–API10: n/a, no endpoint, response field, limit, or flow change.

Findings: none

Remediation: none needed.

Re-review: `bun run check:security -- --base "$(git merge-base origin/staging HEAD)" --head HEAD` on the final commit.

Status: PASS
