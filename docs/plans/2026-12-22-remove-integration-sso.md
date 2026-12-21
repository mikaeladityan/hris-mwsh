# Plan: remove integration API and SSO from the product records

Date: 2026-12-22 · Branch: `docs/remove-integration-sso` (flow §2.0) · Tier: Fast · Job: docs
Modules: [rbac](../modules/rbac/README.md)

## Brief

- Goal: HRIS needs no integration API and no SSO (user, 2026-12-22). The code on `staging` has neither, but the indexes still list them as implemented.
- Expected result: the PRD, the module index, the ADR index, and the rbac change tables have no integration API or SSO row. `docs/product-context.md` records both as out of scope.
- Non-goals: other stale ERP rows (warehouse, forecast, purchase, outlet, and others), the body text of ADRs and of the act-as and auth module docs (history), and any code.

## Design

Evidence: `git grep` on `origin/staging` finds no integration or SSO code under `apps/`, `packages/`, or `scripts/`. `docs/product-context.md:19-20` already says the integration API and the OIDC/SSO provider were removed. The files that the index rows link (`docs/modules/sso/`, `docs/modules/integration/`, `docs/integration/`, ADR 0006, and the SSO and integration plans) do not exist.

1. `docs/prd/README.md`: delete rows 59–63, 65, 66, and 97. In row 52, remove "SSO session end on expiry" and the module `sso`.
2. `docs/product-context.md` → Target domains: add one out-of-scope line for the integration API and SSO (as provider and as client). The file stays in Indonesian.
3. `docs/modules/README.md`: delete the rows `sso`, `integration`, and `integration-client`.
4. `docs/modules/rbac/ui.md`: delete the two satellite-app scope rows (7, 8). `docs/modules/rbac/api.md`: delete row 8; in row 7 keep `level` and `depends_on`, and remove the satellite items.
5. `docs/architecture/README.md`: row 0006 gets the status "Withdrawn (2026-12-22)" and plain text instead of the broken link.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| verify | T1 | claude:sonnet | 8f71946 → fbff092 | `rg -c -e SSO -e "Integration API" -e "integration clients" -e "Integration clients" docs/prd/README.md`; `rg -c -F "Integration API server-to-server" docs/product-context.md`; `bun run team:queue`; `git diff --check` | 1; 0; 0; 0 | Positive control printed 9 before the edit. PRD rg: no match. product-context rg printed 1 |
| verify | T2 | claude:sonnet | fbff092 → 9c8f187 | `rg -n -e SSO -e satellite -e "Integration API" -e "integration-client" -e "sso/" docs/modules/README.md docs/modules/rbac/ui.md docs/modules/rbac/api.md`; `rg -c -F "0006-erp-oidc-provider.md" docs/architecture/README.md`; `git diff --check` | 1; 1; 0 | Positive controls printed 7 lines and 1 before the edit. Both rg: no match |
| T1 | docs | SA | docs | `docs/prd/README.md`, `docs/product-context.md` | `module-documentation` | `rg -c -e SSO -e "Integration API" -e "integration clients" -e "Integration clients" docs/prd/README.md` exits 1 (no match); positive control: before the edit it prints 9. `rg -c -F "Integration API server-to-server" docs/product-context.md` prints 1. `bun run team:queue` exits 0. `git diff --check` exits 0 | – |
| T2 | docs | ARC | docs | `docs/modules/README.md`, `docs/modules/rbac/ui.md`, `docs/modules/rbac/api.md`, `docs/architecture/README.md` | `module-documentation` | `rg -n -e SSO -e satellite -e "Integration API" -e "integration-client" -e "sso/" docs/modules/README.md docs/modules/rbac/ui.md docs/modules/rbac/api.md` exits 1; positive control: before the edit it prints 7 lines. `rg -c -F "0006-erp-oidc-provider.md" docs/architecture/README.md` exits 1; positive control: before the edit it prints 1. `git diff --check` exits 0. Hand-off: draft PR to `staging`, end stop to the user | T1 |

## Execution Context

- Plan approved: user, 2026-12-22 (Plan stop, flow §5)
- Execution mode: 1 (after the Plan stop; flow §5)
- Transport: inline. When the Main executor is not this session, hand the plan mini to that
  executor's session; it runs inline there. A plan mini never goes to the `orchestrator`
- Main executor: claude:sonnet, chosen by the user
- Code reviewer: none (docs job outside the agent docs)
- Review cap: n/a
- Finish: push + ready PR + CI check, chosen by the user
- Team mode: solo
- Positions: SA=Mikael; ARC=Mikael; BE=n/a; FE=n/a; QA=n/a
- GitHub tracking: tidak (user, Plan stop)

## Ledger

Format: `docs/ai-development-flow.md` §7. Each position adds a `self-review <code>` row before
its hand-off.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|

## Record

Fast: T1 and T2 Verification ran green (see Ledger). T1: the PRD rg found no match (control 9), the product-context rg printed 1, `team:queue` and `git diff --check` exited 0. T2: both rg found no match (controls 7 lines and 1), `git diff --check` exited 0.

QA report: n/a — docs-only change, no endpoint, screen, or form.

Lessons: none — routine docs change
