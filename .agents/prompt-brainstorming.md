# Design and Planning Prompt

Use this template to design and plan a Standard or Full tier change with one agent, in any CLI
(Claude Code, Codex CLI, OpenCode, AGY CLI). Replace the bracketed values. Delete reference lines
you do not use.

For several agents, use `.agents/prompt-pipeline.md` instead. For a Fast-tier change, write the
plan mini and get the Plan stop (`AGENTS.md` → Workflow → Fast path).

```text
I want to design [feature / module / change] with this scope: [short scope].

Goal:
- [problem to solve]
- [result the user or the system must see]

Initial scope:
- Backend (apps/api): [yes / no / unknown]
- Shared contract (packages/shared, Prisma schema): [yes / no / unknown]
- Frontend (apps/web): [yes / no / unknown]
- Data, API contract, jobs, integrations: [describe or "unknown"]
- Non-goals: [what is out of scope]

References:
- Existing module docs: [docs/modules/<module>/ or empty]
- Legacy module docs: [docs/App/<module>/, apps/api/docs/application/<module>/, or empty]
- Domain notes, PRD, or tickets: [path or empty]
- Existing code: [path or empty]

Follow docs/ai-development-flow.md. Required:

1. Read AGENTS.md and docs/product-context.md. Then run discovery (docs/conventions/discovery.md).
   Lead with the recommendation that the findings support.
2. State the tier (Fast, Standard, Full) and the reason in one line. If Fast, run
   `start-feature` steps 0–3 for the branch, write the plan mini (`feature-plan`), and ask the
   Plan stop. Otherwise run `start-feature`: step 0 states the job type, branch, and team mode,
   and step 4 asks the run shape, the roster, the executor per track, and the positions.
3. Run `feature-discovery`: sourced research, BR and AC rows, question rounds of at most 5
   with a recommended default each, then the Ready stop.
4. Run `feature-design`. Write the module docs in docs/modules/<module>/ with
   `module-documentation` (`ui.md` first when the change has screens; the delta on Standard).
   Commit. The doc reviewer reviews them (Standard: together with the plan).
5. Run `feature-plan`. Write docs/plans/YYYY-MM-DD-<topic>.md with the task table
   (owner position, REQUIRED SKILL, rule IDs, Verification, depends-on), the ownership table,
   and `## Execution Context`. Copy the roster answers from `start-feature` step 4; keep
   `PENDING` only for what is not decided yet (always `Execution mode`). No pasted code. Commit.
6. Start bundle: in one message I approve the module docs and the plan as one set and answer:

   Execution mode?
   1 = Full execution — run to the end. Stop only for a blocker of flow §5.
   2 = Step-by-step — stop before every layer.

   Record my answer in the plan. Then continue with .agents/prompt-execution.md.
```

## Agent response contract

- Start with what the code and docs already answer ("Known").
- Ask questions in one batch, each with a default. Never one question per message.
- Ask each question as a choice of 2–4 options, recommended first. Use the CLI choice tool when
  it exists (Claude Code `AskUserQuestion`); otherwise number the options (L052).
- Do not invent requirements. Mark each assumption as an `ASSUMPTION` row in `Clarifications`.
- If the scope touches an open decision in `AGENTS.md` → Open decisions (organization or tenant
  isolation, list loading mode, dark mode), put it in the batch; do not choose silently.
- No edit outside the planning paths before the start bundle (flow §5 → Plan gate).
