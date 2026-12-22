# Plan: remove the Service desk (ticket) from the product records

Date: 2026-12-22 · Branch: `docs/remove-service-desk` (flow §2.0) · Tier: Fast · Job: docs
Modules: `-`

## Brief

- Goal: HRIS needs no IT ticket service desk (user, 2026-12-22: "untuk ticket hapus saja karena sudah ada app sendiri"). The deployment already uses a separate app. The PRD still lists five `ticket` rows as ideas.
- Expected result: the PRD has no Service desk row. `docs/product-context.md` records the Service desk as out of scope. No current-state doc lists `ticket` as a planned module.
- Non-goals: approved historical records (`docs/reviews/`, closed plan ledgers, lessons), any code, any other PRD row.

## Design

Pattern: [2026-12-22-remove-integration-sso](2026-12-22-remove-integration-sso.md).

1. `docs/prd/README.md`: delete the five `ticket` rows (lines 108–112, issues #44–#48). No other row changes, so parallel PRD edits merge clean.
2. `docs/product-context.md` → Target domains: add one out-of-scope line for the Service desk (IT tickets). The file stays in Indonesian.
3. `docs/modules/settings/README.md:44`: remove `ticket` from the future readers list. It is the current-state module doc.
4. `docs/plans/2026-12-22-hris-feature-backlog.md:21`: this plan is closed. Keep its text and ledger. Add one note after the Areas line that says the Service desk rows were removed by this plan.
5. Left as history: `docs/reviews/2026-12-21-be-golang-bff-code-fe-r1.md` (the word "ticket" there means a request ticket in code, not the service desk).

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | docs | SA | docs | `docs/prd/README.md`, `docs/product-context.md` | `module-documentation` | `rg -c -e "Service desk" -e "`ticket`" docs/prd/README.md` exits 1 (no match); positive control: before the edit it prints 5. `rg -c -F "Service desk" docs/product-context.md` prints 1. `git diff --check` exits 0 | – |
| T2 | docs | ARC | docs | `docs/modules/settings/README.md`, `docs/plans/2026-12-22-hris-feature-backlog.md` | `module-documentation` | `rg -n -F "payroll, ticket" docs/modules/settings/README.md` exits 1; positive control: before the edit it prints 1 line. `rg -c -F "removed by" docs/plans/2026-12-22-hris-feature-backlog.md` prints 1. Every link in the changed files resolves. `git diff --check` exits 0. Hand-off: commit stays local, the orchestrator pushes | T1 |

## Execution Context

- Plan approved: user, 2026-12-22 (Plan stop, flow §5)
- Execution mode: 1 (after the Plan stop; flow §5)
- Transport: inline. When the Main executor is not this session, hand the plan mini to that
  executor's session; it runs inline there. A plan mini never goes to the `orchestrator`
- Main executor: claude:sonnet (the dispatched worker)
- Code reviewer: none (docs job outside the agent docs)
- Review cap: n/a
- Finish: stop before push (the orchestrator pushes and opens the PR)
- Team mode: solo
- Positions: SA=Mikael; ARC=Mikael; BE=n/a; FE=n/a; QA=n/a

## Ledger

Format: `docs/ai-development-flow.md` §7. Each position adds a `self-review <code>` row before
its hand-off.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| execute | T1 | claude:sonnet | c17f8bf → (this commit) | `rg -c -e "Service desk" -e "`ticket`" docs/prd/README.md`; `rg -c -F "Service desk" docs/product-context.md`; `git diff --check` | 1; 0; 0 | Control before: 5. PRD: no match. product-context printed 1. Diff check clean |
| execute | T2 | claude:sonnet | c17f8bf → (this commit) | `rg -n -F "payroll, ticket" docs/modules/settings/README.md`; `rg -c -F "removed by" docs/plans/2026-12-22-hris-feature-backlog.md`; `git diff --check` | 1; 0; 0 | Control before: 1 line. Settings: no match. Backlog printed 1. Diff check clean |

## Record

Fast: T1 and T2 Verification ran green (see Ledger). The plan is approved by the user, 2026-12-22 (Plan stop).

QA report: n/a — docs-only change, no endpoint, screen, or form.

Lessons: none — routine docs change
