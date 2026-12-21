# Roster

The roster names the agent and model for each role. Ask it at the start of **every** run, in
**one** message, with the detected options. Never fill a role from an earlier run, from
detection alone, or from silence.

## 1. Detect (before the question)

Run these and keep the output for the question:

```bash
# Transport
printf '%s\n' "${ORCA_TERMINAL_HANDLE:-<unset>}"     # set = this session is an Orca terminal
ps -o command= -p $PPID                               # orca-provider-exec = an Orca chat (L277)
orca status --json                                    # when the handle is set or the parent is orca-provider-exec

# Installed agent CLIs and versions
for c in claude codex agy opencode; do command -v "$c" >/dev/null && "$c" --version; done

# Models each CLI offers
codex debug models        # JSON; use entries with "visibility": "list"
agy models
opencode models
```

Claude Code takes the aliases `fable`, `opus`, `sonnet`, `haiku`, or a full model ID.

Transport proposal:
- An Orca session → propose `orca` and launch every worker and reviewer with `worker-start` (L274, L277).
  It is an Orca session when the handle is set, or when the parent chain shows `orca-provider-exec`
  (an Orca chat) and `orca status --json` shows `app.running: true`. Check the chain with
  `ps -o command= -p $PPID`. An unset handle alone is not a reason for `cli`.
- Not an Orca session → `cli`.

## 2. Ask (one message)

Ask the roster as choices, recommended option first (L052). In Claude Code, use
`AskUserQuestion`: at most 4 questions per call, so group the lines below into two calls. Other
CLIs send the text block below with numbered options per line.

```text
Pipeline roster for <topic> — answer each line, or "ok" to accept the proposal on that line.

Detected: transport <orca|cli>; CLIs <claude x.y, codex x.y, agy x.y, opencode x.y>

0. Orchestrator (this session): <cli>:<model> — fixed for this run. To change it, open that
   CLI with .agents/prompt-pipeline.md instead.
1. Transport: <proposal> (orca | cli)
2. Doc author (module docs + plan): <proposal: the orchestrator>
3. Doc reviewer (DESIGN, PLAN): <agent:model> effort high — family must differ from line 2
4. Main executor (contract lock, or the only track; solo: may also run the backend track): <agent:model>
5. Parallel executors: be = <agent:model> (team mode, or solo when line 4 does not run it);
   fe = <agent:model>[, be-<module> = <agent:model>]
6. Code reviewer (CODE; Full: per track and whole branch; Standard: whole branch only): <agent:model> — family must differ from
   lines 4 and 5
7. Review cap per stage: 5 (Full); Standard: one combined DESIGN+PLAN review 2, whole-branch CODE 2, no per-track CODE review (flow §7)
7b. Cost cap per Claude worker launch (USD, `--max-budget-usd`; `cli` transport only): <proposal>
8. Finish: stop before push | push + draft PR + CI check
9. GitHub tracking: perlu buat issue dan milestone di GitHub, lalu update otomatis saat task
   selesai? ya / tidak (`github-tracking`)
```

Lines 4 and 5 have no default (flow §5 → Executor rule). Ask them as choices, one per track,
with the agent's choice tool when it has one. Show a proposal only as a recommendation. Each
needs its own answer; a blanket "ok" leaves them `PENDING`, and a `PENDING` one blocks O4.

On Full, ask a fallback code reviewer whose family differs from line 6 and every executor; probe it in O3 (L262).
The only cross-family reviewer once hit its quota in the middle of a review.

The cross-track orchestrator runs only when one holder holds every track of the job. Example: one
person holds `be` and `fe`. In another team mode job, a holder may start workers for its own
tasks only (`docs/team.md` → Position boundary).

In `team` mode (`docs/team.md`), add line 10 and name the holder first on lines 2, 4, and 5,
then the agent under them:

```text
10. Positions: SA = <holder>; ARC = <holder>; BE = <holder>; FE = <holder>; QA = <holder>
    (holder or n/a; default from docs/team.md → Positions; a needed PENDING blocks O1)
```

- Line 2 (doc author): `SA` writes discovery, README, and `ui.md`; `ARC` writes `api.md`,
  `data.md`, `flow.md`, and the plan. Example: `SA = <name> (claude:opus)`,
  `ARC = <name> (claude:opus)`.
- Line 4 (main executor): with a contract track, the contract lock only,
  `contract = <ARC holder> (agent:model)`. Without a contract track (Standard, one track), the
  executor of the only track, owned by its position (flow §5 → Executor rule).
- Line 5: `be = <BE holder> (agent:model)` and `fe = <FE holder> (agent:model)`, only for the
  tracks the plan has. With a contract track, ask `be` as its own question, also when one holder
  holds `ARC` and `BE`.
- Line 6 (code reviewer): the peer developer (`BE` ↔ `FE`) with an agent of another model family
  under them. When the peer position is `n/a`, or its holder built the track, the agent
  reviewer is the code reviewer alone (`docs/team.md` → Review rules). `QA` runs the final
  review in O7b.
- Position boundary: `orchestrator` → Rules. A worker that reaches a task of another position
  stops with `Outcome: checkpoint`.

Show the model list per CLI under the question, shortened to the listed models.

Model fit. Say it under the question when the user proposes the same model. The runs behind
each line are in `docs/testing/agent-transport-probes.md` → Model fit.
- Propose a Claude model (`claude-opus-5-5`) for an executor. Haiku only for presentation-only UI,
  with the orchestrator reading every test file it writes.
- A Codex worker needs the sandbox bypass to commit in a linked worktree (L092, L093).
- Propose `codex:gpt-6.1-sol` as the doc reviewer (L083).
- Propose effort `high` for the doc reviewer (line 3). Record the effort in `Execution Context` (§6).

## 3. Validate the answers

| Check | Fails when | Action |
|---|---|---|
| Installed | The agent CLI is missing | Ask again for that line |
| Model exists | The model is not in that CLI's list | Ask again for that line |
| Reviewer independence | Doc reviewer family = doc author family; code reviewer family = any executor family whose code it reviews. A track with two executor families needs a reviewer of a third family (L401) | Ask again; explain the clash |
| Smoke test | The row fails the pass rule of `transports.md` §4 | Run the probe in O3 |
| Orca agent id | Transport `orca` and the agent has no Orca id | Use `cli` for that row; record it |
| Reviewer agent | OpenCode as a reviewer (its plan agent still writes files) | Ask again; offer Codex, Claude, or AGY |
| Probe failed | The latest run for this combination in `docs/testing/agent-transport-probes.md` is `fail` | Ask again, or fix per `transports.md` §5 first |

## 4. Model families

The family comes from the **model**, not from the CLI. AGY and OpenCode can run Claude and GPT
models.

| Family | Model patterns |
|---|---|
| anthropic | `claude-*`, `opus`, `sonnet`, `haiku`, `fable`, `9router/cc/*`, `9router/ag/claude-*`, `agentrouter/claude-*` |
| openai | `gpt-*`, `o<n>*`, `9router/cx/*`, `agentrouter/gpt-*` |
| google | `gemini-*`, `9router/ag/gemini-*` |
| deepseek | `*deepseek*` |
| other | anything else: record the family the user names |

Example: doc author `claude:opus` and doc reviewer `agy:claude-opus-5-5-high` share the
family `anthropic`. That review is not independent.

## 5. Agent ids per transport

| Agent | `cli` binary | Orca `--agent` id |
|---|---|---|
| Claude Code | `claude` | `claude` |
| Codex | `codex` | `codex` |
| Antigravity | `agy` | `antigravity` |
| OpenCode | `opencode` | `opencode` (needs an existing worktree and a verified host CLI) |

## 6. Record

Write the answers into the plan's `## Execution Context`, one line per role, as
`<agent>:<model>` plus the effort if the user named one. Team mode also writes
`Positions: SA=<holder>; ARC=<holder>; BE=<holder>; FE=<holder>; QA=<holder>`. Record the transport and the CLI
versions in the first ledger row.
