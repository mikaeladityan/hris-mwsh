# Plan: <topic>

Date: YYYY-MM-DD · Branch: `<prefix>/<name>` (flow §2.0) · Tier: Fast | Bug · Job: <job type>
Modules: [<module>](../modules/<module>/README.md), or `-`

## Brief

- Goal: <one sentence: the problem>
- Expected result: <what the user or the system sees when it is done>
- Non-goals: <what stays out>

## Design

<At most 10 lines. Fast: the approach, the files, and the reason. Bug: the symptom, the trigger,
the expected result with its source (doc, test, or the user's confirmation), the root cause with
`path:line`, and the fix. Link the module doc section the change follows.>

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | be | BE | <layer> | `<path>` | `<skill>` | `<scoped test command>` (fails first) | – |

## Execution Context

- Plan approved: <PENDING | user, YYYY-MM-DD (Plan stop, flow §5)>
- Execution mode: 1 (after the Plan stop; flow §5)
- Transport: inline. When the Main executor is not this session, hand the plan mini to that
  executor's session; it runs inline there. A plan mini never goes to the `orchestrator`
- Main executor: <PENDING | agent:model, chosen by the user at the Plan stop>
- Team mode, `be` and `fe` track: use `be executor: <PENDING | agent:model>` and `fe executor: <PENDING | agent:model>` instead of `Main executor`
- Code reviewer: <agent:model effort | none>
- Review cap: <from the roster rule; Bug: 5, hotfix: 2>
- Finish: <stop before push (default) | push + draft PR + CI check, when the user said so>
- Team mode: <solo | team, from `docs/team.md`>
- Positions: <SA=<holder|n/a>; ARC=<holder>; BE=<holder|n/a>; FE=<holder|n/a>; QA=<holder|n/a>>

A plan mini has no `Parallel executors`, `Doc reviewer`, `Base commit`, or `Environment per
track` field. Its `GitHub tracking` line appears only when the user answers `ya` at the Plan
stop (`github-tracking`). `feature-execute` §1 checks only the fields above.

## Record

Bug: the `bug-fix` §8 report, committed before the first CODE round. Fast: the task Verification
output, written before the final review round. The full verify of `branch-finish` §2 goes in a
`verify` ledger row and the PR, not here. After the final `APPROVED`, do not edit this section.

QA report: <`docs/qa/<date>-<topic>.md` + sign-off | n/a — <reason>>

Lessons: <L0NN | none — reason>

## Ledger

Format: `docs/ai-development-flow.md` §7. Each position adds a `self-review <code>` row before
its hand-off.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
