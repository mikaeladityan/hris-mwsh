# Pipeline Prompt

Use this template to run a Standard or Full tier change end to end with several agents. The
session where you paste it becomes the orchestrator. The `orchestrator` skill owns the
procedure; `docs/ai-development-flow.md` owns the phases and rules.

## When to use

| Situation | Use |
|---|---|
| Change in `apps/api` and `apps/web`; design and plan with you, then unattended execution with cross-agent review | this prompt |
| One agent is enough | `.agents/prompt-brainstorming.md`, then `.agents/prompt-execution.md` |
| Fast-tier change | no pipeline: `start-feature`, then the plan mini (`feature-plan`) and its Plan stop, then inline execution (flow §5 → Plan gate) |

## Where to open the orchestrator

| Terminal | Transports |
|---|---|
| Orca terminal (`ORCA_TERMINAL_HANDLE` is set) or Orca chat (parent `orca-provider-exec`; `roster.md` §1) | `orca` (proposed; L277) or `cli` |
| Plain terminal | `cli` only |

The orchestrator is the CLI and model you open this prompt in. Choose it before you paste.

## Prompt

```text
Run the orchestrator for this change.

Change:
- [one-sentence goal, or the path of existing module docs or a plan]

Notes for the roster (optional; you still ask me every line):
- [for example: "FE on AGY gemini-4-argon-high", "finish: stop before push"]

Required:
1. Load the `orchestrator` skill and its references. Read AGENTS.md,
   docs/ai-development-flow.md, and docs/product-context.md.
2. Phase O0: run start-feature. Detect the transport, the installed agent CLIs, and their
   models. Ask me the full roster in ONE message (references/roster.md). Reject a reviewer
   from the same model family as the author.
3. Phases O1–O2: feature-discovery to the Ready stop, then feature-design and feature-plan,
   each with its review loop. Before the start bundle, write only planning paths (flow §5 →
   Plan gate). In the start bundle I approve the module docs and the plan as one set and
   choose the execution mode.
4. Phase O3: smoke-test every roster row that has no passing probe for this CLI version.
5. Phases O4–O8 as the skill says: contract lock, one worktree per track, security
   checkpoints, CODE review loops, integration with backend-verify and frontend-verify, then
   the finish I chose.
6. Stop and come to me only for the skill's stop rules.
7. End with the session-2 report.

Start with: current branch and status, the detected transport, the CLIs with versions, and the
roster question.
```

## Orchestrator response contract

- Every roster line is asked every run. Detection proposes; I decide.
- The orchestrator never edits worker code and never reviews its own documents.
- The frontend track never starts before the contract SHA exists.
- The gates do not wait for me. They fix and loop until `APPROVED`
  (`orchestrator/references/review-loop.md`) and stop only for a blocker of flow §5. My stops
  are Ready, the start bundle (docs, plan, mode), and the end.
- Team mode: every worker acts only for the positions of its holder in the plan's `Positions:`
  line, and stops at a hand-off (`docs/team.md` → Position boundary).
- The report names, per launch and per review round: the agent and model, the commit, the
  command, the exit code, and the evidence path. An unverified transport or a check that could
  not run is reported as such, never as success.
