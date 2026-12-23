# Security review: go-subpackages (be)

Branch: `chore/go-subpackages`. Decision record: `docs/architecture/0038-module-subpackages.md`. Reviewed range: `9d1f272..HEAD`.
Reviewer: claude:sonnet (the worker that built the change; self-review). The CODE gate is a separate review by another model family.

Scope: apps/api/internal/archtest
Skill: backend-security-review

The change adds two rules to the archtest package (`archtest.go`) and their tests (`archtest_test.go`). The archtest package is test tooling. No production code imports it. The rest of the diff is one ADR, skill text, and `AGENTS.md`. It has no route, no handler, no SQL, no migration, no config variable, and no production code path.

Routes reviewed: 0. Workers reviewed: 0. Abuse-case walk: n/a (no endpoint).

## What changed

1. Rule `subpackage-imports-core-and-store-only`: a sub-package of a module never imports the module root or a sibling sub-package. `core` and `store` are allowed.
2. Rule `subpackage-is-private-to-module`: no package outside `modules/<module>/` imports `modules/<module>/<sub>/`, except `store`.
3. Tests with a positive control for each rule. The real module still passes `TestRealModuleKeepsTheLayerRules`.

## Findings

No must-fix finding. No should-fix finding. No nit.

## Checklist coverage

### 1. Authorization (S01, S05)
- No route, no middleware, no permission key changed. The new rules tighten the import direction only.

### 2. SQL (D04, D05, D09)
- No SQL changed. No `queries.sql` or `store/` file is in the diff.

### 3. Input (H02, H03, S06)
- No request input. The check reads the output of `go list` from the repo itself.

### 4. Data exposure (H04, E04, S03)
- No response, log call, or activity row changed.

### 5. Configuration (S04, S07, S08)
- No secret, no new environment variable, no new dependency. `vulncheck` and `check:audit` do not apply.

### 6. Jobs and integrations (J04, J06, C04)
- No job, worker, or outbound call changed.

### 7. Organization scope (S09)
- No tenant or organization boundary added.

### 8. Fraud and integrity (S10 to S19, D12 to D14)
- No balance, money, or document path.

### 9. Identity, outbound calls, cost, surface (S20 to S26)
- No credential group, no outbound request, no served route.

## Coverage (owasp.md)

- Idempotency, race conditions, N+1: n/a, no endpoint and no query.
- OWASP Top 10:2025 and API Top 10:2023: n/a, no production code path changed.

## Checked, no issue
- Authorization, SQL, configuration, fraud and integrity: no change.
- Both rules fail closed: a new violation fails `TestRealModuleKeepsTheLayerRules`.

## Not run
- Full test suite and other gates (user decision 2026-12-23: CI is the evidence for this chore, temporary deviation). `go test -race -count=1 ./internal/archtest/...` and `go vet ./...` ran green.

Findings: none must-fix, none should-fix, no nit.

Remediation: none needed.

Re-review: pending CI

Status: PASS
