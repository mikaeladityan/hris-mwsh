# <Module name>

Status: planned (<plan path>) | implemented
Owner modules: backend `apps/api/internal/modules/<module>/`, contract `packages/contract/openapi/paths/<module>.yaml`, form schemas `packages/shared/src/<module>/`, frontend `apps/web/src/features/<module>/`
Base path: `/api/app/<base-path>`
Plans: [YYYY-MM-DD-<topic>](../../plans/YYYY-MM-DD-<topic>.md)

## Purpose

<2–4 sentences: the problem this module solves and for whom. Use the terms from
docs/product-context.md.>

## Problem and impact

<From `feature-discovery` step 1: the problem, who has it, the outcome, the success signal,
the non-goals, and the affected modules and data.>

## Codebase findings

<From discovery (`docs/conventions/discovery.md` §5): exists, reuse, affected, not found,
practice with sources, recommendation. Evidence as `path:line`.>

## Actors and permissions

| Actor | Can | Permission key | Scope (S05) | Status |
|---|---|---|---|---|
| <role> | <action> | `<module>:<feature>:<action>` | own division / all | planned |

A system position passes every permission check. Do not use it to show a 403 or a hidden
control.

## Scope

In scope:
- <capability>

Out of scope:
- <capability and why>

## Business rules

From `feature-discovery` step 4 (Example Mapping). One rule per row, with its source.

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| BR1 | <rule, one sentence> | <user answer, doc, or URL> | service / DB constraint / form | planned |

## Acceptance criteria

One Given/When/Then example per rule, plus a negative example for each rule that rejects
something. QA runs each row as a black-box case; the automated test covers it as well when
one exists.

| ID | Rule | Given / when / then | Screen | Covered by |
|---|---|---|---|---|
| AC1 | BR1 | Given <state>, when <action>, then <result> | `/<module>/<feature>` or `-` | <test name, "visual", or "QA black box"> |
| AC2 | BR1 | Given <state>, when <invalid action>, then <rejection and message> | `/<module>/<feature>` or `-` | <test name> |

QA scope: <report needed: black box AC1–ACn, white box BR1–BRn | `QA report: n/a — <reason>` where
`docs/qa/README.md` allows it>. `feature-plan` copies this line into `Execution Context`.

## Abuse cases

Required when the module touches money, balances, permissions, imports, exports, or scoped data
(AB4 is then mandatory). Delete this section otherwise. Each row becomes one test (T11).

| ID | Case | Attack | Expected result | Rule | Test | Status |
|---|---|---|---|---|---|---|
| AB1 | Tampered amount | Client sends `days` used or a `total` salary in the body | 422 `VALIDATION_ERROR`; server computes the value | S10 | <test name> | planned |
| AB2 | Double submit | The same create request sent twice, or in parallel | One effect; the second gets 409 `CONFLICT` or the same record | S11 | <test name> | planned |
| AB3 | Overdraw race | 20 parallel requests for the last leave day | One success, others 409; balance never negative | D12–D14 | <test name> | planned |
| AB4 | Cross-scope read | An actor without the division scope requests a record id | 404 `NOT_FOUND`; not in the list | S09 | <test name> | planned |

## SOP decisions

Only rules where the design makes a choice.

| Rule | Decision | Reason |
|---|---|---|
| D11 | Soft delete with `deleted_at` | Records must stay restorable |

## Coverage

From `feature-discovery` step 5 (`feature-discovery/references/coverage.md` §1).

| # | Category | Status | Source |
|---|---|---|---|
| C1 | Problem and outcome | Clear / Partial / Missing / N/A | <user, `path:line`, URL, or the N/A reason> |

## Clarifications

### Session YYYY-MM-DD

- Q: <question> → A: <answer> (user | default)
- ASSUMPTION: <open item> → <default that applies>; the start bundle shows it

## Ready

Ready: <YYYY-MM-DD, user or SA> — the Definition of Ready holds (`feature-discovery` step 7).

## Open questions

- <question> — owner: <user | agent>, blocks: <what>
