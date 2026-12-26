# Plan: session persistence retro defects

Date: 2026-12-26 · Branch: `bugfix/session-persistence-retro-defects` (flow §2.0) · Tier: Full (escalated bugfix) · Job: bugfix
Modules: [auth](../modules/auth/README.md), [me](../modules/me/README.md), [settings](../modules/settings/README.md)

Status: discovery (O1). Sections below the roster are written in O1 and O2.

## Execution Context (roster, O0)

- Run shape: pipeline (`orchestrator`), transport `orca` (`worker-start`); user answers 2026-12-26
- Orchestrator and doc author: claude:opus-5.5 (this session)
- Doc reviewer: codex (CLI, `CODEX_HOME=~/.codex`, default model) effort high
- Main executor (contract lock): claude:opus-5.5, Orca worker
- Parallel executors: be = claude:sonnet-5.5, Orca worker; fe = claude:sonnet-5.5, Orca worker
- Code reviewer: codex (CLI, `CODEX_HOME=~/.codex`, default model) effort high; fallback agy:gemini-4-neon-high (smoke test in O3)
- Review cap: 5 per stage (Full)
- Finish: push + draft PR + CI check
- GitHub tracking: no
- Team mode: solo · Positions: SA=Mikael; ARC=Mikael; BE=Mikael; FE=Mikael; QA=Mikael
- Execution mode: PENDING (start bundle)

## Scope input

The deferred items of [`2026-12-24-session-persistence-review-fixes`](2026-12-24-session-persistence-review-fixes.md) → Disposition and
Follow-up rows, checked at `staging` `f88b809e` in the QA run of 2026-12-26 (`.design-board/qa/session-persistence/deferred.md`):
H3 (high), M2, M4, M6, M7, M17, M19, M22, M24, M31, M34, M35 (medium), and the QA finding "two act-as toasts on the first `/account` load".
Out of scope: M13 (deferred by the user, Q2), F8 (real-Redis Lua test), the six low white box findings of the QA run.
