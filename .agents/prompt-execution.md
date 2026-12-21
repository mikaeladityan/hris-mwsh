# Execution Prompt

Use this template with any agent CLI (Claude Code, Codex CLI, OpenCode, AGY CLI) after an
approved plan exists (the start bundle, or the Plan stop for a plan mini). Replace the bracketed values. Execution must not start with
missing context or a missing mode.

```text
I want to execute this implementation plan.

Module docs:
- [docs/modules/<module>/, or "-" for a Standard-tier change]

Plan:
- [absolute or repository-relative path]

Executor (agent and model; recorded as `Main executor` in the plan):
- [Claude Code / Codex CLI / OpenCode / AGY CLI / other]

Follow the repository execution workflow. Required:

1. Read `AGENTS.md`, `CLAUDE.md`, and `docs/product-context.md`. Load `backend-dev-flow` for
   backend tasks and `frontend-dev-flow` for frontend tasks. For UI tasks, read
   `docs/DESIGN.md`. Follow `docs/conventions/testing-policy.md`.
2. Read the module docs and the full plan before you touch an implementation file. Run
   `feature-context-load` once per track.
3. Load `feature-execute` and run its §1 gate before the first task. It checks the plan, the
   mode, the roster, and the transport. `Transport`:
   - `cli` or `orca`: a multi-agent run. Stop and tell me to use `.agents/prompt-pipeline.md`.
   - `inline`: this session builds; continue.
   - empty or `PENDING`: STOP and ask the run-shape question (`start-feature` step 4). Do not
     choose `inline` yourself.
4. The mode belongs to the start bundle (flow §5): I approve the docs and the plan and choose
   the mode in one message. If `Execution mode` is empty or `PENDING`, STOP and ask it as part
   of the start bundle:

   Execution mode?
   1 = Full execution — run to the end. Stop only for a blocker of flow §5.
   2 = Step-by-step — stop before every layer.

   Do not infer the mode from the CLI, the model, the executor, an earlier session, or
   silence. Record my choice in the plan's `Execution Context`.
   If a roster field (`Main executor`, `Parallel executors`, `Doc reviewer`, `Code reviewer`,
   `Review cap`, `Finish`, `GitHub tracking`, `Positions`, `QA report`) is `PENDING`, ask it in the same
   message (`start-feature` step 4). A plan mini runs in mode 1 after its Plan stop and has only
   the fields of `feature-plan/templates/plan-mini.md`; do not ask the others. Ask each track executor as a choice with no default; a
   `PENDING` executor blocks every task (flow §5 → Executor rule). If this session's
   `agent:model` is not the executor of the track it builds, stop and ask.
5. Every task row must have `REQUIRED SKILL` and `Verification`. If one is missing, STOP, fix the plan, and do not infer the skill from
   file names or from this conversation.
6. Mode and executor are different. The mode sets the checkpoints. The executor sets how the
   work is orchestrated. Team mode: act only for the positions this session's holder has in the
   `Positions:` line. A task whose `Owner` position you do not hold is out of scope: stop and
   report the hand-off (next position and its holder; `docs/team.md` → Position boundary).
7. Load the skill that the plan requires before you start its task.
8. Do not change the scope, the module docs, or the plan to cover a gap. If a gap is material, stop
   and ask.
9. Work on the plan's job-type branch (`docs/ai-development-flow.md` §2.0). Never on `main`.
10. Scratch and probe files go to `/tmp/<topic>/`, never under `apps/`, `docs/`, or `.agents/`.
    Never run a recursive delete on a product path (flow §8.1).
11. Follow test-first rules: backend services and endpoints (`backend-testing`); frontend API
    functions, loaders, mutations, schemas, and helpers (`frontend-testing`). Presentation-only UI
    needs visual evidence (`docs/testing/browser-ui.md`). Ask before any browser or E2E run (FQ06).
12. After each task, run its `Verification` and show the output.
13. The gates do not wait for me (flow §5). The security gates (`backend-security-review`,
    `frontend-security-review`) run in this session. The code review gate is the CODE review by
    the plan's `Code reviewer` (`.agents/prompt-review.md`) with the `backend-code-review` /
    `frontend-code-review` checklists; never review your own code. Fix the accepted findings and
    loop until `APPROVED`. Stop only for a blocker of flow §5. Team mode: record your
    `self-review <code>` ledger row before the hand-off.
14. Full execution: continue without routine approval after each task passes its verification.
15. Step-by-step: before each task, write `Invoking <skill> for <T#> <layer>.` and wait. After the
    task, report the scope done, the commands and results, review findings, open issues,
    and manual checks. Wait for my explicit approval.
16. Then run `branch-finish`. It runs `backend-verify` and/or `frontend-verify` once in full on
    the final commit. Report each step as it came out.

Start with:
- current branch and `git status`
- the module docs path and plan path you read
- the recorded execution mode
- the executor
- prerequisites and gates already met (for example: contract SHA recorded, Postgres and
  Redis running, `apps/api/.env.test` points to a `_test` database and a `REDIS_DB` of 1 or more)
- the first task you will do
```

## Agent response contract

- Missing plan (or missing module docs for Full tier): stop. Ask for the path, or suggest `.agents/prompt-brainstorming.md`.
- Missing mode: stop. Ask for the mode.
- Failed baseline or failed test: diagnose with `bug-fix`. Never skip
  a gate, `.skip` a test, or relax a convention rule.
- Toolchain or service missing (Bun or Go version, Postgres, Redis, `apps/api/.env.test`): report which step cannot run
  and why. Do not call the work done.
- Step-by-step: never continue without approval.
- Full execution: still stop for a blocker of flow §5 (material ambiguity, a destructive
  action, missing authority, an open decision from `AGENTS.md`, an external blocker, or a
  hand-off to a position this session does not hold).
- Never claim the work is done without fresh command output from this session.
