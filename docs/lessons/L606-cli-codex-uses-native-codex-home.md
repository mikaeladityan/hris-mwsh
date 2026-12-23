# L606 — cli codex uses native CODEX_HOME

Date: 2026-12-24 · Area: tooling · Source: user · Status: active
Keywords: codex, cli, CODEX_HOME, orca, worker-start, usage-limit, account, reviewer

## Symptom

The DESIGN review r1 slices started with `orca orchestration worker-start --agent codex` stopped on a usage limit. A probe of `codex exec` inside the Orca session then also reported the limit. The agent wrongly told the user that the Pro Max account was limited.

## Cause

Orca exports `CODEX_HOME` to its own managed Codex account (plus plan) in every terminal it starts. An Orca Codex worker and a bare `codex exec` in an Orca session both use that account. The native account of the user lives in `$HOME/.codex` (plan `promax`). The agent assumed that `codex exec` always uses the native account.

## Rule

When the user says cli codex, run codex exec with CODEX_HOME=$HOME/.codex, never an Orca codex worker.

## Guard

The plan `docs/plans/2026-12-24-employee-import-platform.md` → `Execution Context` records the reviewer as `codex:gpt-6.2-sol medium (cli, CODEX_HOME=~/.codex)`. Every `codex exec` review call in this branch starts with `CODEX_HOME=$HOME/.codex`. Skill line: none yet. Follow-up: add the prefix to the Codex row of `.agents/skills/orchestrator/references/transports.md` → Reviewers on a `docs/` branch with its cross-model review.

## Evidence

User correction relayed by the coordinator on 2026-12-24 (branch `refactor/employee-import-platform`). With `CODEX_HOME=$HOME/.codex`, `codex exec` answered `OK`. Review record: `docs/reviews/2026-12-24-employee-import-platform-design-r1.md`.
