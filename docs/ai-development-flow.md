# AI Development Flow

This file is the authority for the lifecycle of every change that an AI agent makes in this
repo: tier choice, phases, execution mode, parallel work, reviews, and evidence. `AGENTS.md`
keeps the short form and the coding rules. If the two disagree on the lifecycle, this file
wins. Fix `AGENTS.md` in the same change.
Keep `AGENTS.md` at 32768 bytes or less (`AGENTS_MD_BUDGET`, `check:workflow`); Codex drops the rest.
Write its tables without alignment padding (L266).

This flow does not use the `superpowers` plugin. Each phase has one project skill (§4). The
layer skills (`backend-*`, `frontend-*`) carry the SOP. The process skills only route, gate,
and record. Do not load a `superpowers:*` skill as a replacement.

The block below is the routing contract. `bun run check:workflow` (`scripts/check-workflow.ts`)
compares it line by line and checks that each named skill exists. Change it only together with
that script.

<!-- workflow-contract:start -->
Phases: start-feature -> feature-discovery -> feature-design -> feature-plan -> feature-context-load -> feature-execute -> branch-finish
Bug: bug-fix
BE entry: feature-context-load -> backend-dev-flow
FE entry: feature-context-load -> frontend-dev-flow
Gates: backend-security-review, backend-code-review, frontend-security-review, frontend-code-review
Verify: backend-verify, frontend-verify
Modes: 1 = Full execution, 2 = Step-by-step
Team: solo | team; positions SA, ARC, BE, FE, QA; QA report docs/qa/<date>-<topic>.md
<!-- workflow-contract:end -->

## 1. Principles

1. **Every tier discovers, designs, then plans; the depth scales with risk** (§2). Fast and Bug
   write a plan mini. Standard and Full run `feature-discovery`, then write module docs and a
   full plan.
2. **Layer skills own the "how".** Every task names its `REQUIRED SKILL` and rule IDs. A process
   step never replaces a layer skill.
3. **Discover before asking.** Read the real code and research known practice with sources
   first (`docs/conventions/discovery.md`). Ask only what the findings cannot answer.
4. **The user decides the business rules.** The agent proposes a sourced default for each
   question; it never fixes a rule alone (`feature-discovery`). Questions go in rounds of at
   most 5. Each question is a choice of 2–4 options with the recommended option first. Use the
   CLI choice tool when it exists (Claude Code `AskUserQuestion`); otherwise number the options (L052).
5. **User stops** (§5). Standard and Full: Ready (requirements), the start bundle (design, plan,
   mode), and the end (report, merge). Fast and Bug: the Plan stop and the end. Between the
   stops, work stops only for a blocker of §5.
6. **Plans hold decisions, not code.** A task names files, skill, verification, and owner. The
   code comes from the layer skill templates.
7. **Review at the review points only** (§7): the design and plan, a settled track, the final
   branch. No review per task. The reviewer is another model family than the builder. Round 2
   and later check only the delta and the open findings.
8. **Verify in two steps.** Affected tests while you work. The full gate (`backend-verify`,
   `frontend-verify`) runs once on the final code: `branch-finish` §2, or O7 under the
   `orchestrator`. `branch-finish` reuses the O7 output when every later commit is a metadata
   commit (`POLICY.md` → Manual merge rule, item 3). A metadata commit adds or edits the QA
   report (`docs/qa/`). It can also add review records (`docs/reviews/`) or ledger rows. Any
   other change runs the gate again.
   Never run the same full gate twice on one commit.
9. **Parallel only with disjoint ownership.** On Standard and Full with a frontend track, parallel
   work starts only after the contract lock (§6). A two-track plan mini starts after the Plan stop.
10. **One position, one output** (team mode, `docs/team.md`). Each position self-reviews its
    output, hands it off, and stops (§5 → Position boundary). QA reviews all work last.

## 2. Choose the job type, then the tier

### 2.0 Job type

`docs/team.md` sets the team mode (`solo` | `team`) and the position holders: `SA` (System
Analyst), `ARC` (System Architect), `BE`, `FE`, and `QA` (QA Security). `start-feature` step 0
states the mode with the job type. Team mode assigns each phase output to a position and adds
the self-reviews, the hand-offs, and the QA final review (`docs/team.md` → Team mode, Rules that
change from `solo`). It does not change the phases below. The plan records the holders in
`Positions: SA=..; ARC=..; BE=..; FE=..; QA=..` and the report in
`QA report: docs/qa/<file>.md | n/a — <reason>`.

The job type decides the branch prefix, the entry skill, and which phases to skip. This table is
the single source; other files point here. `start-feature` step 0 detects it. Every job branch
starts from `staging` and opens its PR into `staging`, except `hotfix/` (§2.0.1).

| Job | Detect when the request or the repo shows | Branch | Entry | Tier | Skips | Code reviewer default |
|---|---|---|---|---|---|---|
| `feature` | New module, endpoint, screen, field, filter, or flow ("tambah", "bikin fitur", "kita butuh") | `feature/` | `start-feature` → `feature-discovery` (Standard, Full) or `feature-plan` plan mini (Fast) | Fast, Standard, or Full | Roster except `Main executor` (§5), doc review, Ready stop, and start bundle on Fast | Roster (`start-feature` step 4) |
| `bugfix` | Wrong behavior, an error, a failing test or CI job ("bug", "gagal", "kenapa 500", "data salah") | `bugfix/` | `bug-fix` (its plan mini holds the bug report) | Bug | Module docs, roster except `Main executor` (§5), doc review | Other model family, asked in the step 0 line |
| `hotfix` | Production bug: production is broken now and cannot wait ("prod down", "cuti tidak bisa disimpan"). Urgent change: the user marks a change that must reach production before the next `staging` release (§2.0.2) | `hotfix/`, always from `main`; PR into `main`, then a back-merge into `staging` (§2.0.1) | Production bug: `bug-fix`, smallest fix only. Urgent change: the entry of its own job type | Production bug: Bug. Urgent change: the tier of its own job type | Production bug: module docs, roster except `Main executor` (§5), doc review, refactors. Urgent change: as its tier | Production bug: other model family, review cap 2 (`bug-fix` §7). Urgent change: as its job type and tier |
| `refactor` | Same behavior, new structure or speed ("rapikan", "refactor", "pecah file", "lambat") | `refactor/` | The layer skill; the existing tests pass before and after | Fast; Standard when it touches the contract or more than one module; Full when it crosses modules with a contract change | As its tier | Roster (`start-feature` step 4) on Standard and Full |
| `chore` | Dependency, toolchain, config, CI, or script change | `chore/` | Plan mini, Plan stop (§5), then `backend-verify` / `frontend-verify`, plus `bun run check:audit` | Fast | Module docs, roster except `Main executor` (§5), doc review | `none` unless the user asks |
| `docs` | Docs, skills, or agent config only | `docs/` | Plan mini, Plan stop (§5), then edit | Fast | Build, app tests, roster except `Main executor` (§5) | Other model family when the change touches `.agents/`, `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `docs/ai-development-flow.md`, `docs/team.md`, `POLICY.md`, `.claude/`, `.gemini/`, or `scripts/` (these steer every later job); `none` otherwise |

Detection rules:

1. The current branch prefix wins. On `bugfix/x`, the job is `bugfix`; do not ask again.
2. Otherwise classify the request with the table. If two jobs fit, ask with both as options.
3. State one line before any edit, and let the user correct it:
   `Job: bugfix · Branch: bugfix/leave-balance-rounding · Entry: bug-fix · Reviewer: codex:<model>`.
4. The tier, not the job, decides the roster: every job on Standard or Full runs
   `start-feature` step 4. Escalation: a `bugfix` or `refactor` that hits a Standard or Full
   trigger changes its tier, not its branch. Before the next edit, run `start-feature` step 4
   (roster), then `feature-discovery`, `feature-design`, and `feature-plan`. Its plan mini
   becomes the discovery input. In team mode, step 4 asks only `Positions` and `GitHub tracking`;
   each holder asks its own roster at its phase start (`docs/team.md` → Position boundary).
5. "Urgent" alone does not make a `hotfix`. If production is not broken, ask the user: urgent
   change (§2.0.2) or a normal job into `staging`.
6. Check: `branch-finish` §1 runs `bun scripts/check-protected-branch.ts --branch <name> --base <pr-base>`.
   It refuses `main` and `staging`, a branch without a prefix from this table, a name that is
   not kebab-case, and a wrong PR base (§2.0.1). Use 2–4 lowercase words, with no personal names
   or dates. The repo uses no Git hooks (§8.2).
   The commit type follows the job:
   - `feature` → `feat`.
   - `bugfix`, and `hotfix` for a production bug → `fix`.
   - `hotfix` for an urgent change (§2.0.2) → the type of its own job.
   - `refactor` → `refactor` or `perf`.
   - `chore` → `build`, `ci`, or `chore`.
   - `docs` → `docs`.
7. A `chore` job that touches `.claude/`, `.gemini/`, `scripts/`, or `.github/workflows/` gets a
   reviewer from another model family, as a `docs` job does. These files enforce the workflow.

### 2.0.1 Branch model

Two long-lived branches exist. They change only through a pull request.

| Branch | Holds | Deploy target |
|---|---|---|
| `staging` | Merged work that waits for QA on the staging server | Staging server |
| `main` | Released work | Production |

1. Start every job branch from `staging`, except `hotfix/`. Open its PR into `staging`.
   Job PRs target `staging`; only the `staging` release PR and `hotfix/*` target `main` (L329).
2. Release: after QA on the staging server, open one PR from `staging` into `main`. Merge it
   with a merge commit, never squash, so the history of `staging` stays an ancestor of `main`.
3. Start a `hotfix/` branch from `main` and open its PR into `main`. After the merge, open a
   back-merge PR from `main` into `staging`. A `hotfix/` is a production bug or an urgent change (§2.0.2).
   When the back-merge ports code, commit its plan mini before the first port commit. Run `check:plan-gate` before the push (L570).
4. To remove work from `main` that `staging` still needs, revert it on `main`. Then absorb the
   revert into `staging`:
   1. On a `chore/` branch from `staging`, run `git merge -s ours <revert sha>`.
   2. Open the PR of that branch into `staging`.
   Without this step, the next back-merge removes the work from `staging`.
5. `bun scripts/base-branch.ts` prints the PR base of the current branch (`origin/staging` or
   `origin/main`). The repo scripts use it as their default base. Without `origin/staging`,
   the default mode prints `origin/main`.
   For a diff base, use the strict form: `base=$(bun scripts/base-branch.ts --fetch --require) &&
   git merge-base "$base" HEAD`. `--fetch` fetches `main` and the PR base with an explicit refspec.
   `--require` prints the full ref (`refs/remotes/origin/<base>`). A failed fetch or a missing ref
   exits 1. `verify-greps.ts` exits 2 and `backend-verify.ts` exits 1 on a missing base (L434).
6. Team policy (`docs/team.md`) comes from the PR base of the job branch: `origin/staging`, or
   `origin/main` for `hotfix/*`. The released state comes from `origin/main`. A change to
   `docs/team.md` takes effect when its PR merges into the base.
7. Check: `bun scripts/check-protected-branch.ts --branch <name> --base <pr-base>`
   (`branch-finish` §1, and the CI `positions` job on every PR). Only `staging` and `hotfix/*`
   may target `main`. A `hotfix/*` never targets `staging`.
8. A GitHub ruleset blocks only a delete and a non-fast-forward update of `main` and `staging` (`POLICY.md` →
   Repository settings). The GitHub default branch is `staging`, so a new PR targets `staging`. The
   manual merge rule is the binding control.

### 2.0.2 Urgent change

An urgent change is a feature, refactor, or bugfix that must reach production before the next
`staging` release. It is not a production bug. It uses the `hotfix/` path into `main`.

1. Only the user marks a change urgent. The agent never picks this path itself.
2. Write the line `Urgent: <reason> (user, <date>)` in the plan and in the PR body.
3. Use the `hotfix/` prefix and start the branch from `main`. Keep the entry skill, tier, and
   gates of the change's own job type (§2.0 table).
4. The branch holds no `staging`-only work. First run `git fetch origin
   +refs/heads/main:refs/remotes/origin/main +refs/heads/staging:refs/remotes/origin/staging`.
   It must exit 0. Then run `git rev-parse --verify refs/remotes/origin/main && git rev-parse
   --verify refs/remotes/origin/staging`; it must exit 0. Then run `set -o pipefail` (bash and zsh),
   so a failed git query fails the check.
   Both checks print `0` and exit 0:
   - same commits: `comm -12 <(git rev-list refs/remotes/origin/main..refs/remotes/origin/staging | sort) <(git rev-list refs/remotes/origin/main..HEAD | sort) | wc -l`
   - same patches (a cherry-pick): `git cherry HEAD refs/remotes/origin/staging refs/remotes/origin/main | awk '/^-/{n++} END{print n+0}'`
5. Work that started from `staging` moves its own commits onto `main` first. `<old base>` is the
   parent of the first commit of the change. Check that `git log --oneline <old base>..HEAD`
   lists only commits of the change. Then run `git rebase --onto origin/main <old base>`, rerun
   the checks of item 4, and rerun the verify skill of its tier.
6. The urgent change skips only the QA on the staging server. Every other gate of its tier applies.
7. After the merge, open the back-merge PR from `main` into `staging` on the same day.
8. Avoid a migration on this path. If one is needed, the plan names it. Rehearse the next release
   on a database clone, because the older `staging` migrations then run after it.
   On a production clone, start each API and worker with empty Google credentials, sheet sync off, and dummy S3 values (L575).

### Tier

State the tier in one line before you edit a file. The user can override it. If a change fits
two tiers, choose the higher one and say why.

| Tier | Use when | Discovery and design | Plan (`feature-plan`) | Doc review | Gates |
|---|---|---|---|---|---|
| **Fast** | Small, reversible change in one module or feature folder, with none of the triggers in `AGENTS.md` → Fast path | The `## Design` section of the plan mini, at most 10 lines, with its `Coverage:` line | Plan mini (`templates/plan-mini.md`): brief, design, 1–3 tasks | None | Fast security check when production source changes (§2.1); `backend-verify` / `frontend-verify`; the job's reviewer (§2.0) |
| **Standard** | One track (backend only or frontend only) and one module. Allowed triggers: goose migration, new endpoint, new route, form, or action, new permission key, a transaction or data-integrity change inside the module | `feature-discovery` to Ready, then the delta in the touched files of `docs/modules/<module>/` | Full plan (`templates/plan.md`) | One combined DESIGN+PLAN review | Security review of the track, one whole-branch CODE review (cap 2), then verify |
| **Full** | Both tracks, a new module, a new or changed `@hris/shared` contract used by both apps, cross-module behavior, a destructive data operation, an unclear business rule, a breaking contract change, or an open decision from `AGENTS.md` | `feature-discovery` to Ready, then the complete `docs/modules/<module>/` | Full plan | DESIGN review, then PLAN review | Contract lock when the plan has a frontend track and contract tasks (§3 phase 4), then security and code review per track, then verify |
| **Bug** | Unexpected behavior | The bug report in the plan mini: symptom, repro, expected result with its source (the user confirms it when no doc or test states it), root cause, fix | Plan mini with the failing test as T1 | None | Security and code review (`bug-fix` §7); escalate to Standard or Full when the fix hits their triggers |

A plan mini with a fourth task escalates the tier (§2.0 rule 4). In solo mode a second track
escalates it too. In team mode a plan mini may hold one `be` and one `fe` track, with at most 3
tasks and no Standard trigger (`docs/team.md` → Position boundary → Plan mini author). Every tier
renders its design and plan on the design board before work starts (`design-board`).
Documentation-only and skill-only changes use the Fast tier and run no build or app test.

The dev-flow skills say "Fast path" for the Fast tier and "Standard/Full path" for every tier
above it. "Full execution" is an execution mode (§5), not a tier.

### 2.1 Fast tier finish

A Fast change has a plan mini; its `## Ledger` holds the self-review rows. Commit it on the branch of its job type
(§2.0). `## Record` holds the task Verification output of the implementation tasks. Review and hand-off
tasks record their result in the ledger.

- With a reviewer: commit `## Record` before the first review round. After a `REVISE`, update the
  affected lines before the next round. After the final `APPROVED`, do not edit `## Record`
  (`POLICY.md` → Manual merge rule, item 3).
- Reviewer `none`: write `## Record` after the task checks. No approval applies.

The full verify output of `branch-finish` §2 goes in the PR and in a `verify` ledger row (§7). The row
names the checked SHA. A later commit that only adds ledger rows keeps that result (`branch-finish` §2).
`branch-finish` skips
the checks that `branch-finish` §1 lists as Fast exceptions. A Fast job with a reviewer still needs an `APPROVED`
review record that holds for HEAD (`branch-finish` §1).

A Fast change that edits production source under `apps/api/internal/` or `apps/web/src/` still needs
the security evidence file that CI checks (§7, `bun run check:security`). A `chore` branch needs it too. The scope of `check:security` also covers
`apps/api/migrations/*.sql` and module `queries.sql` files (L594). The **Fast security
check** produces it:

1. Run the checklist of `backend-security-review` or `frontend-security-review` on the diff of
   the touched track only, with the coverage block.
2. Write the evidence file (§7 format) with the findings and their dispositions.
3. No finding, or only low findings with a disposition: continue without a stop.
4. A high or medium finding: stop and report it to the user, as the full gate does. A finding
   that needs a Standard trigger (permission, contract, migration) changes the tier (§2.0 rule 4).

The Fast tier has no code review gate.

### 2.3 Platform bootstrap

This flow has no §2.2. Other documents cite §2.3, so the number stays.

Not applicable. The platform existed before this flow: `apps/api`, `apps/web`,
`packages/contract`, `packages/shared`, the root workspace, and CI (`.github/workflows/sop-gate.yml`) are in place.
The first plan under this flow starts at phase 0 (§3). The earlier plans, specs, and reviews
stay in `docs/superpowers/` as read-only history.

## 3. Phases and skills

| # | Phase | Skill | Output | Exit |
|---|---|---|---|---|
| 0 | Branch | `start-feature` | Branch or worktree | Branch active |
| 0.5 | Discovery (Standard, Full) | `feature-discovery` | Module README: problem, findings with sources, BR and AC rows, coverage, clarifications | The user answers the Ready stop (§5) |
| 1 | Design (every tier, depth per §2) | Standard, Full: `feature-design` + `module-documentation`. Fast, Bug: `feature-plan` → plan mini (`bug-fix` §2–§4 first for Bug) | Standard, Full: `docs/modules/<module>/`; with screens, `ui.md` first, then `api.md`, `data.md`, `flow.md`. Fast, Bug: the plan mini's `## Design` | Design written; doc review done (Standard, Full) |
| 2 | Plan (every tier) | `feature-plan` | `docs/plans/YYYY-MM-DD-<topic>.md` (plan mini for Fast and Bug) | Standard, Full: the user approves the start bundle (§5). Fast, Bug: the user answers the Plan stop (§5) |
| 3 | Context | `feature-context-load` | Context message per track | Contract found |
| 4 | Contract lock (Full with a frontend track and contract tasks; without contract tasks the plan commit is the Fork SHA, §6.1) | `backend-dev-flow` → layer skills | Contract commit SHA | goose migration applied when the data model changes (else the inspected tables are recorded, §6.2 step 3), `packages/contract` gate and the web type check pass |
| 5 | Build | `feature-execute` → `backend-dev-flow` / `frontend-dev-flow` | One commit per task | Each task's `Verification` passes |
| 6 | Gates | `backend-security-review`, `backend-code-review`, `frontend-security-review`, `frontend-code-review` | Findings with dispositions | Every finding has a disposition; CODE review `APPROVED` (§5: no user stop unless a blocker) |
| 6.5 | QA final review (team mode; solo when `docs/qa/README.md` requires it) | `QA` position, `docs/qa/README.md`; `orchestrator` O7b | `docs/qa/<YYYY-MM-DD>-<topic>.md`: black box and white box rows, findings, sign-off | Result PASS, no high or medium finding open. Solo: `PENDING (user black box sign-off)` is allowed until the end stop (`docs/qa/README.md`) |
| 7 | Verify | `backend-verify` / `frontend-verify` | Verification report | All steps green |
| 8 | Finish | `branch-finish` | Commit, PR, end report | Push and PR as `Finish` says; the user merges (the end stop) |
| — | Bug | `bug-fix` | Plan mini with the bug report → failing test → fix | Test passes, verify green |
| — | Multi-agent run | `orchestrator` | Pipeline report | User decides merge |
| — | GitHub tracking (optional, asked in phase 0) | `github-tracking` | Milestone, one issue per track, ticks per task | Issues and milestone closed at finish |

Documents:

| Path | Lifetime | Owner skill |
|---|---|---|
| `docs/prd/README.md` | Permanent; the product-level feature list with status | `feature-discovery`, `feature-design` |
| `docs/team.md` | Permanent; the team mode line and the position holders | the user |
| `docs/modules/<module>/` | Permanent; updated by every change to the module | `module-documentation` |
| `docs/plans/YYYY-MM-DD-<topic>.md` | One per change, every tier (plan mini for Fast and Bug) | `feature-plan` |
| `docs/qa/YYYY-MM-DD-<topic>.md` | One per branch when `docs/qa/README.md` requires it | `QA` position |
| `docs/reviews/YYYY-MM-DD-<topic>-<stage>-r<n>.md` | One per review round | `orchestrator`, `.agents/prompt-review.md` |
| `docs/reviews/YYYY-MM-DD-<topic>-<track>-security.md` | One per security gate; CI reads it (§7) | `backend-security-review`, `frontend-security-review` |

The first plan creates `docs/plans/`, and the first review creates `docs/reviews/`. Legacy
module docs stay in `apps/api/docs/application/<module>/`
(`docs/modules/README.md`). Legacy plans, specs, and reviews stay in `docs/superpowers/`.

Prompt templates: `.agents/prompt-brainstorming.md` (phases 0.5–2),
`.agents/prompt-execution.md` (phases 3–7), `.agents/prompt-review.md` (cross-agent review),
`.agents/prompt-pipeline.md` (multi-CLI run).

## 4. Phase skills

Every phase now has a project skill. Load it; it holds the steps and the checks.

| Phase | Skill | Core rule |
|---|---|---|
| Discovery | `feature-discovery` (Standard, Full); step 1 of `feature-design` and `feature-plan` | `docs/conventions/discovery.md`: CodeGraph, sourced research, memory as a hint. BR and AC rows, question rounds of at most 5, then the Ready stop |
| Design | `feature-design` | Module docs in one pass (with screens: `ui.md` first), doc review, then the start bundle |
| Plan | `feature-plan` | Task table with `REQUIRED SKILL`, rule IDs, `Verification`; ownership per track; no code |
| Visual check | `design-board` | One local HTML page: option cards per question, rendered module docs and wireframes, plan task graph; the user answers in the terminal |
| Execute | `feature-execute` | Gate → baseline → per task: skill, RED, GREEN, `Verification`, commit, ledger → security gate per track; code review gate per track (Full) or once per branch (Standard) |
| Bug | `bug-fix` | Plan mini with the bug report, failing test, one hypothesis at a time, fix the cause, stop after three failures |
| QA final review | `QA` position (`docs/qa/README.md`) | Black box per AC, white box per BR, final security review, QA report with sign-off |
| Finish | `branch-finish` | One full verify on the final commit, docs current, honest readiness level, push and PR only on the user's go-ahead |
| Multi-agent | `orchestrator` | Roster every run, verified transports, worktree per track, review loops, report |

## 5. User stops and execution mode

This section owns the user stops, the plan gate, the executor rule, the position boundary, and
the execution mode. Standard and Full have **three** user stops. Fast and Bug have **two** (the
Plan stop and the end):

1. **Ready** (Standard, Full), at the end of `feature-discovery`. The user confirms the problem,
   the rules, the examples, and the `ASSUMPTION` rows. The discovery question rounds come before
   it; they are part of this stop, not blockers.
2. **Start bundle** (Standard, Full), after the doc review is `APPROVED`, or right after the
   plan when the roster names `Doc reviewer: none` (inline only, §7). In one message, the
   user approves the design and the plan as one set, chooses the execution mode, and fills any
   `PENDING` roster field. The roster itself is asked earlier, in `start-feature` step 4.
   **Plan stop** (Fast, Bug), after the board of the plan mini. One message holds both answers.
   The user approves the plan mini (`ya` | `revisi <apa>`). The user also chooses one executor per
   track: `Main executor` for one track, `be executor` and `fe executor` for two (Executor rule). The plan mini
   runs in mode 1. A `hotfix` has this stop too: keep the message short. No doc review comes
   before this stop; the reviewer of a Fast or Bug job reviews the final commit (§7).
3. **End** (every tier): the finish report and the merge (`branch-finish`, `POLICY.md`). When a
   QA report exists, its sign-off is part of this stop (`docs/qa/README.md`).

**Plan gate** (every tier and job). Before the user approves the plan (start bundle or Plan
stop), write only these planning artifacts:

- `docs/plans/`, `docs/modules/`, `docs/reviews/` (the doc reviews), `docs/lessons/` (a lesson is
  written when its cause is known, also before the approval), the ADRs of the change in
  `docs/architecture/`, and the status row in `docs/prd/README.md`;
- `.design-board/` and scratch in `/tmp/<topic>/`, which is never committed.

A branch or a worktree for the plan is allowed. Every other path waits for the approval:
`apps/`, `packages/`, `scripts/`, `.agents/`, `AGENTS.md`, and config. Reading code, running
existing tests, and probes in a `/tmp/<topic>/` scratch worktree are allowed (`bug-fix`). An
explicit user instruction to skip the plan counts as the approval of the stated work; the
executor rule still applies.

**Executor rule.** No executor has a default. Ask one executor per track, once per plan.
`Main executor` runs the contract track, or the only track. Each other track (`be`, `fe`,
`be-<module>`) gets its own question. In solo mode one `Main executor` may run the contract and
the `be` track together. In team mode the contract track belongs to `ARC` and `be` to `BE`: ask
them as two questions, also when one holder holds both positions. Ask in `start-feature` step 4
(Standard, Full) or in the Plan stop (Fast, Bug). In team mode on Standard and Full, each holder
asks its own track at the start of its phase (`docs/team.md` → Position boundary → Roster per
position). A single-holder job asks every track at the start. A track the plan does not have
gets no question. In solo mode a plan mini has one track and no `Parallel executors` field,
and a second track escalates the tier (§2.0 rule 4). In team mode a plan mini may hold a `be`
and an `fe` track (§2.0). Each track gets its own question at the Plan stop.

- Ask each track as a choice (Claude Code: `AskUserQuestion`; else a numbered list). The options
  are the detected `agent:model` values. One option may be marked as the recommendation.
- A pre-filled answer is not allowed. Silence, a blanket "ok", an earlier plan, the main
  executor, or the transport fills nothing; the field stays `PENDING`. `inline` does not mean
  `Parallel executors: none`.
- Record each answer in the plan. On Standard and Full, a track executor that differs from the
  session makes the transport `cli` (`orchestrator`). A plan mini stays `inline`: hand it to the
  executor's session (`feature-plan/templates/plan-mini.md`).
- **Mandatory gate:** a `PENDING` track executor blocks the tasks of its track (`feature-execute` §1).
  On Standard and Full, a single-holder job asks the whole roster at the start. In team mode on
  Standard and Full, a field of a later phase stays `PENDING` until its holder answers it
  (`docs/team.md` → Roster per position). A plan mini asks every track executor at the Plan stop. A session whose `agent:model` is not the executor of the track it
  builds stops and asks.

**Position boundary** (team mode only; `docs/team.md` → Position boundary). A position stops
when its own work is done: self-review row, commit, and PR or hand-off. It never continues with
the work of another position. A session acts only for the positions of its git email
(`bun run team:whoami` reads them at the PR base of the branch; `docs/team.md` → Position guard). The
plan's `Positions:` line must also give them to its holder. It refuses other positions' work even when the user insists. A task whose `Owner` position the session does not hold is out of
scope: stop and report the hand-off (next position and its holder). On Standard and Full, if this holder also holds the next position, ask the boundary question at phase end.
The rule is in `docs/team.md` → Boundary question. The question,
the holder choice, and the parallel `be` and `fe` option are in `docs/team.md` → Position boundary.

Between the stops, the gates do not wait for the user. A security finding gets its disposition
and its fix. The CODE review loop runs until `APPROVED`
(`orchestrator/references/review-loop.md`). Work stops early only for a blocker:

- material ambiguity, or a change of scope, the module docs, or the plan. A Bug whose expected
  result no doc or test states is a material ambiguity (`bug-fix`);
- a failed baseline, three failed fixes for one problem (§8), or a missing tool or service;
- a destructive action, missing authority, or an open decision from `AGENTS.md`;
- a high or medium finding of the Fast security check (§2.1);
- a high security finding the fix cannot close, a review `BLOCKED`, or a reviewer failure twice;
- a review cap reached with high or medium findings open;
- a hand-off to a position this session does not hold (team mode).

The mode question: `Execution mode? 1 = Full execution, 2 = Step-by-step.`

- Ask it once, in the start bundle. Record it in the plan. Never infer the mode from the CLI,
  the executor, an earlier session, or silence.
- **1 = Full execution:** before each task, write `Invoking <skill> for <T#> <layer>.` Then
  continue without waiting.
- **2 = Step-by-step:** write the same line, then wait for the user's go-ahead before each task.
  One task is one layer (`feature-plan`), so this is also one stop per layer. Under the
  `orchestrator`, mode 2 launches one task per worker. Mode 2 adds these stops; the gates still
  do not wait.
- Subagents inherit the mode. They do not ask again and do not approve themselves.
- The same rules hold inline and under the `orchestrator`.

## 6. Parallel work

### 6.1 Where parallel work is allowed

| Case | Rule |
|---|---|
| Two features at the same time | One branch and one worktree per feature (`start-feature`). Never two agents in one checkout on different branches. Merge only into a branch with an open PR that no other worktree has checked out (`git worktree list`) (L588) |
| One feature, both tracks (Full) | Each track runs in its own worktree and branch (`<branch>-be`, `<branch>-fe`). A plan with contract tasks starts both tracks from the contract SHA, after the lock (§6.2). Without that SHA, `fe` does not start. A plan without contract tasks starts both tracks from the plan's Fork SHA (`docs/team.md` → Worktrees). In a solo pipeline the orchestrator merges the tracks after both pass their gates (O7). Solo inline subagent tracks merge per `feature-execute` §5. In team mode the `BE` and `FE` holders own the two tracks and review each other's track PR. `ARC` merges each track PR into `<branch>` (`docs/team.md` → Hand-offs) |
| Two-track plan mini (Fast, Bug) | No contract lock. The tracks start after the Plan stop (`docs/team.md` → Position boundary). Transport stays `inline` (§5). Parallel tracks use one worktree each, on `<branch>-be` and `<branch>-fe` from the approved plan commit (`docs/team.md` → Worktrees) |
| Two backend modules in one feature | Parallel only when they share no file from §6.3 |
| Review | A reviewer runs read-only and can run beside any writer |

### 6.2 Contract lock

The wire contract is the OpenAPI spec in `packages/contract/openapi/` (ADR 0032). The frontend
track types against `@hris/contract` (`apps/web/src/lib/contract-types.ts`). The BFF server
functions of a feature call the API through `apps/web/src/lib/api.server.ts` (ADR 0033). The
frontend track starts only after the contract exists. It needs no running API and no finished
Go handler to start.

The contract owner is the `ARC` position in team mode and the `Main executor` in solo mode.

1. The contract owner changes the spec: the path file under `packages/contract/openapi/paths/`
   and the schemas under `packages/contract/openapi/components/`. A new endpoint, a new field,
   and a new enum start here, never in a Go type or a TypeScript type.
2. A new permission key goes into `packages/contract/permissions.yaml` with its group, level,
   and prerequisites. Do not edit a `*.gen.*` file.
3. If the data model changes, the same owner writes the goose migration in
   `apps/api/migrations/` and applies it to the owner's own database (`backend-database`).
   If the schema already covers the need, record the inspected tables and the reason. Do not
   create an empty migration. A pipeline worker cannot apply a migration to a shared database:
   its migration task has two phases (`orchestrator` O4). After the migration, run
   `go tool sqlc generate` from `apps/api`.
4. Run `bun run --cwd packages/contract gate`. It lints the spec, bundles it, runs the
   generators, and fails on a diff in the generated files. The generated files are
   `packages/contract/openapi.bundled.yaml`, `packages/contract/src/api.gen.ts`,
   `packages/contract/src/permissions.gen.ts`, `apps/api/internal/contract/api.gen.go`, and
   `apps/api/internal/platform/rbac/permissions_gen.go`. Commit them with the spec.
5. Register no placeholder route. The lock writes no handler: the `be` track adds the handler,
   `queries.sql`, and the route after the lock. A handler that does not match the generated
   interface fails to compile (ADR 0032 §2).
6. Run, from the repo root: `bun run check:parity`, `bun run --cwd packages/shared gate`
   (form schemas `satisfies` the contract types), `bun run --cwd apps/api typecheck`, and
   `bun run --cwd apps/web typecheck`. Solo mode: all green. Team mode: `ARC`
   cannot fix callers in BE- or FE-owned paths. A type error is allowed only in a caller file
   that the hand-off lists, with its error. The owning track fixes it first.
7. Commit. The commit SHA is the contract SHA. Record it in the plan.

After the lock, a contract change goes through the contract owner only. The owner changes the
spec, the catalog, or the migration and records a new contract SHA. The frontend track pauses
until it rebases on the new SHA and its type check passes again.

### 6.3 Files with one writer

These files are shared across modules or features. One owner writes them at a time. The plan
names the owner.

| Area | Files |
|---|---|
| Workspace | root `package.json`, `bun.lock`, `turbo.json`, `tsconfig.base.json`, `apps/api/package.json`, `apps/api/go.mod`, `apps/api/go.sum`, `apps/web/package.json`, `packages/contract/package.json`, `packages/shared/package.json` |
| Backend wiring | `apps/api/internal/app/app.go` (module mounting and the global middleware chain), `apps/api/cmd/` (`api`, `worker`, `migrate`, `seed`), `apps/api/internal/platform/` (config, jobs, httpx, db, rbac), `apps/api/.env.example` |
| Backend data | `apps/api/migrations/` (contract lock owner), `apps/api/sqlc.yaml` (a new module entry, `be` track), `apps/api/internal/seed/` (permission and RBAC seed), the Redis slot list in the package comment of `apps/api/internal/platform/db/dbtest/dbtest.go` (`be` track) |
| Contract | `packages/contract/openapi/openapi.yaml`, `packages/contract/openapi/components/`, `packages/contract/permissions.yaml`, `packages/contract/openapi/paths/` of the module in the plan, and every generated file of §6.2 step 4 |
| Gates | `scripts/parity/allowlist.ts` (spec ↔ Go ↔ web parity), `apps/api/.golangci.yml`, `apps/api/internal/archtest/`, `apps/web/scripts/check-conventions.ts`, `packages/shared/scripts/` |
| Frontend wiring | `apps/web/src/router.tsx`, `apps/web/src/start.ts`, `apps/web/src/app/__root.tsx`, `apps/web/src/app/(application)/route.tsx`, `apps/web/src/lib/`, `apps/web/src/styles.css`, `apps/web/src/components/ui/`, `apps/web/src/components/layout/sidebar.config.ts`, `apps/web/src/shared/permissions.ts`, `apps/web/src/features/rbac/permission/permission-scopes.ts` (permission editor scopes), `apps/web/vite.config.ts`, `apps/web/src/routeTree.gen.ts` (generated) |
| Agent docs | `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `.agents/` |
| Product status | `docs/prd/README.md` (the inline session or the orchestrator only) |

Within one feature, the backend module folder (`apps/api/internal/modules/<module>/`)
and the frontend feature folder (`apps/web/src/features/<module>/` and
`apps/web/src/app/(application)/<module>/`) each have one owner.

### 6.4 Environment isolation

The API reads its settings from the process environment (`apps/api/internal/platform/config`).
The Go binaries load no env file: a shell sources `apps/api/.env` before a dev script runs. The test harness `dbtest`
(`apps/api/internal/platform/db/dbtest`) reads `apps/api/.env.test` (gitignored), found from the
test package directory up to `go.mod`. When the file is missing, `dbtest` reads the process
environment.

| Resource | Rule |
|---|---|
| Postgres | One development database (`.env`) and one test template database (`.env.test`) per worktree, and the two `DATABASE_URL` values differ. A track worktree never points `.env` at the developer's own development database (`orchestrator` O5). Migrations run only against these databases. The template name must contain `_test`: `dbtest.CloneName` refuses any other name. `dbtest` clones the template into `<template>_<package>` for each test package and drops the clone at exit. The main checkout uses `hris_test`; a track worktree uses its own, for example `hris_test_be`. Run `bun run --cwd apps/api test:setup` to migrate the template. Before any data step, name the target database (dev, test, or production) and confirm it (L023) |
| Migrations | `bun run --cwd apps/api migrate` uses the `DATABASE_URL` of the process, so it can hit the wrong database. `test:setup` sources `.env.test` first and then runs `cmd/migrate`. Check the target with `new URL()` (§8.1) before a migration |
| Redis | Each test package takes one slot: index `REDIS_DB` + slot, flushed at the start and the end of the test. The slot list is in the package comment of `dbtest` (0 to 30). The test Redis runs with `--databases 64`. `.env.test` must set `REDIS_DB` of 1 or more, so index 0 stays the development default, and `REDIS_DB` + 30 must stay below 64. The documented bases are 1, 2, and 32. Base 1 uses indexes 1 to 31, base 2 uses 2 to 32, and base 32 uses 32 to 62. Two runners that share one Redis server and one base use the same indexes and flush each other. A second parallel worktree runs its tests against its own Redis server (its own `REDIS_PORT`) and its own template database (L563). River keeps its queue in Postgres, so a job test needs no Redis queue (ADR 0034) |
| One runner per pair | One test runner at a time per template database and Redis server. Record the owner and the command in the plan ledger before the run starts. Stop the runner and its child processes before you start a new one |
| Ports | API `PORT` in `apps/api/.env` (default 3000, bound to `LISTEN_HOST` 127.0.0.1). Web `vite dev --port 3001` (`apps/web/package.json`). The web server reaches the API through `API_URL` in `apps/web/.env` and shares `BFF_SECRET` with it. Each worktree runs a browser check on its own API and Vite ports (L205). Follow `frontend-testing` → Browser and E2E gate step 4. A worktree on another API port sets `API_URL`, and sets `APP_ORIGIN` for its web port (the CSRF check compares `Origin`) |
| Heavy gates | Run memory-heavy gates (`go test -race ./...`, `bunx turbo run gate`, `typecheck`) one at a time on one machine. Continue edits or read-only reviews while a gate runs |

### 6.5 Dispatch prompt

Every subagent or worker prompt contains:

1. Plan path, task numbers, and track.
2. `REQUIRED SKILL` and rule IDs per task, copied from the plan.
3. Files it may write and files it must not write.
4. Base commit, contract SHA, and execution mode.
5. Its development database, test database, and Redis index (§6.4).
6. The `Verification` command per task.
7. Report format: changed files, commands with exit codes, RED → GREEN evidence, commit SHAs,
   ledger rows for the coordinator to copy (§7), active process IDs, and
   `Outcome: succeeded | failed | checkpoint`.

The coordinator never edits a worker's files. It sends a fix back to the owner. An empty tool
reply does not mean that a worker failed: check its status before you launch it again.

## 7. Reviews and evidence

- The gates run once per track and record their findings. They do not wait for the user (§5).
- A review starts only when its target is complete. DESIGN: every module doc file is written.
  PLAN: the whole plan is written. DESIGN+PLAN (Standard): both. CODE: the last task and the
  security gate of the track are closed. CODE branch: the tracks are merged. Never send a
  partial doc, a half plan, or one task.
- One round reviews one batch. Fix every accepted finding of a round, then send the next round.
- Round 1 reads the whole target. Round 2 and later read only the diff since the last reviewed
  SHA and the open findings (`orchestrator/references/review-loop.md`). A new finding outside
  that diff is valid only at high severity.
- The loop ends at the first `APPROVED`. Never send another round on an approved commit.
- **Standard tier:** one combined DESIGN+PLAN review of the module docs delta and the plan. One
  CODE review of `git diff <base>..HEAD` after the tracks merge, cap 2 rounds **in total**: round
  2 checks the fixes. Open high or medium findings after round 2 are a §5 blocker. Full keeps the
  cap of 5 and the fix-only round. No CODE review per track on Standard. In team mode, the peer
  position runs this whole-branch review with its agent reviewer.
- **Team mode** (`docs/team.md` → Review rules): every position self-reviews its own output
  before the hand-off (ledger stage `self-review <code>`). `BE` and `FE` run the peer CODE review
  of each other's track, with an agent reviewer of another model family under them. `QA` runs
  the final review of the integrated branch (§3 phase 6.5).
- The code review gate (per track on Full, once per branch on Standard) **is** the CODE review by another model family
  (`.agents/prompt-review.md`). The reviewer applies the `backend-code-review` and
  `frontend-code-review` checklists. The builder never runs the code review gate on its own
  code. The security gates (`*-security-review`) run in the building session before it.
- The security gate writes its record to
  `docs/reviews/YYYY-MM-DD-<topic>-<track>-security.md`. The CI job
  `SECURITY QUALITY` (`bun run check:security`) fails a change to production source under
  `apps/api/internal/` or `apps/web/src/` when no such file names `backend-security-review` or
  `frontend-security-review` for the changed scope.
- That CODE review is mandatory for every job with a code reviewer in §2.0: Standard, Full,
  and Bug. A Bug fix skips it only when its bug report records `Review: none (user decision)`.
- A `docs` job with a reviewer (§2.0: skills, agent docs, agent settings, the flow,
  `docs/team.md`, `POLICY.md`, `scripts/`) runs one review at the DESIGN stage on `git diff <base>..<head>`, scripts
  included, plus its plan mini, with no module docs. `.agents/prompt-review.md` → Workflow docs.
- DESIGN and PLAN reviews are mandatory under the `orchestrator`. Inline, they run when the
  roster names a doc reviewer; `none` is a valid answer. Fast and Bug plan minis get no doc
  review.
- Each finding gets a disposition: accepted (fixed) or rejected (evidence-based reason). Follow
  the "Author response contract" in `.agents/prompt-review.md`.
- Status edits (`docs/modules/<module>/` items to `implemented`, `docs/prd/README.md` rows) land
  before the last CODE review round, so the reviewer sees them. After the approved commit,
  only metadata commits may follow: review records in `docs/reviews/`, the QA report in
  `docs/qa/`, and new ledger rows (`POLICY.md` → Manual merge rule, item 3). A code fix from QA
  gets a CODE review round on its delta.
- Keep the ledger at the end of the plan, under `## Ledger`. When two track branches carry ledger
  rows, give each track its own ledger table (L479). Every task, launch, and review round adds one row:

  | Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
  |---|---|---|---|---|---|---|

  `Stage` is `task`, `launch`, `security`, `self-review <code>`, `review-<STAGE>`, `qa`,
  `verify`, or `cleanup`. A review row covers one round: the round number in `Task`, the
  verdict, the reviewed SHA, and the open high/medium count in `Exit`, and the review file in `Evidence`
  (`orchestrator/references/review-loop.md`). A `qa` row names the QA report and its result.
- Only the plan's owner writes the ledger: the agent that runs `feature-execute` inline, or the
  orchestrator. A worker or subagent reports its rows in its final report. The owner copies
  them in. In team mode each position writes its own rows while it is the only writer of the
  plan: `ARC` on `<branch>` (and the `self-review SA` row, `docs/team.md` → Review rules), `BE`
  and `FE` in their track PRs (append-only rows in the ledger table of their own track, L479), and
  `QA` on the integrated `<branch>`. Two tracks never append to one table, so the track merges do
  not conflict in the plan.

- Commit messages use Conventional Commits: `<type>(<scope>): <summary>`. Types: `feat`, `fix`,
  `docs`, `style`, `refactor`, `perf`, `test`, `build`, `ci`, `chore`, `revert`
  (`branch-finish` §1 runs `bun scripts/check-commit-msg.ts --range "$(bun scripts/base-branch.ts)"..HEAD`). The scope is the module or the area
  (`api`, `web`, `shared`, `workflow`). A plan task adds its ID: `feat(leave): T4 add cancel service`.
- A claim needs fresh output from this session. A subagent report is not proof; check its
  commit and rerun its `Verification` when in doubt. Before you edit from a subagent audit, check each claim against the code at HEAD (L433).
- A diff-only gate never fails old code; run a full-repo scan before an audit relies on it (L164).

## 8. Failures

| Failure | Response |
|---|---|
| Baseline fails before your change | Stop. Show the output. Do not attribute it to the change. Call a failure pre-existing only when it fails on `git merge-base <PR base> HEAD`, not the Fork SHA (L523) |
| Test fails during a task | `bug-fix` §1–§6 (root cause, failing test, fix). Inside `feature-execute`, skip `bug-fix` §7–§8: the task's `Verification` and the track gates cover the fix. Record the root cause in the ledger row. Do not stack guesses |
| Contract drift after the lock | Pause the frontend track. The contract owner (§6.2) changes the shared contract. New contract SHA |
| Two writers touched one file | Stop one writer. Compare both diffs. Merge in sequence |
| Toolchain or service missing | Report the step that cannot run. The work is not done |
| Test target is not the authorized database or Redis index | Stop before any write or migration. Fix the environment first |
| Three failed fixes for one problem | Stop and question the design with the user |

Every failure in this table, every accepted finding of another model's review, and every user
correction ends in a lesson (`lessons-learned`), written in the commit of its fix (L032). A lesson
is one rule in `docs/lessons/`, moved into the skill, rule, or check where the next agent meets it.
`branch-finish` §3 checks that each incident of the branch has one. Every execution ends with the
`Lessons:` close-out line. Past 15 active lessons, a separate `docs/` branch folds the rules into
their owner skills (`lessons-learned` → Fold). Lessons are repo files, so every agent and model
family reads them.

## 8.1 Scratch files and probes

Never create a probe, a fixture for a script test, or a temporary file under `apps/`,
`packages/`, `docs/`, or `.agents/`. Permanent test fixtures (for example
`apps/api/internal/platform/auth/testdata/`) follow the project test layout and are not scratch. Put
scratch in `/tmp/<topic>/` or `.design-board/`, and point the tool at it. Never run a recursive delete, a `git reset --hard`, a `git clean -f`, or
a whole-tree `git restore` on a product path. This rule applies to every CLI, also where no
permission rule refuses the command. A cleanup that needs a product-path delete is a sign the
probe was in the wrong place. Verify the target before any delete.

- Edit multi-line or quoted text with a Python script that asserts one exact match; never `sed` (L008).
- When the string repeats in the file, anchor the replace on a nearby symbol or heading and
  assert the match sits after that anchor. Never replace the first match blindly.
- In zsh, hold a file list in an array, not a string. zsh does not split an unquoted variable,
  so `git diff -- $FILES` gets one path.
- Never send a tool call as a placeholder or an example: it runs.
- Wait for a file or a process with one background `until` loop; never chain `sleep` calls (L011).
- Never pipe a check that guards a commit: a pipe returns its last exit code (L297). Chain the commit to each edit script or check with `&&`; zsh `set -e` misses a failed heredoc (L435).
- A script that imports a service closes its Redis client and database pool before exit; run it with a time limit (L043).
- Never print a line of an env file, also not through a mask regex. Print an env URL only through `new URL()`: host, port, and database. Print any other value as a fixed text or a hash (L372, L498).
- In a shell loop, run git only after `cd <dir>` succeeds and `pwd` equals the target (L386).
- Record the PID of each server you start (`echo $!`); stop only that PID, never a `pkill` pattern (L506).

## 8.2 No hooks

The repo uses no Git hooks (lefthook, pre-commit, pre-push, commit-msg) and no agent hooks
(Claude Code `PreToolUse` or similar). Hooks created loops that never stopped and blocked
ordinary work. The user removed them on 2026-10-19 (`lefthook.yml` and the `lefthook install`
step). Do not add, install, or require a hook. Each check runs as an explicit step:

| Check | Where it runs |
|---|---|
| Branch name, job-type prefix, and PR base | `branch-finish` §1: `bun scripts/check-protected-branch.ts --branch <name> --base <pr-base>`; CI `positions` job |
| Conventional Commits | `branch-finish` §1: `bun scripts/check-commit-msg.ts --range "$(bun scripts/base-branch.ts)"..HEAD` |
| Plan approved before work commits (flow §5 → Plan gate) | `branch-finish` §1: `bun run check:plan-gate` (`scripts/check-plan-gate.ts`, ADR 0018) |
| Golden fixture changes approved (rule T13) | `branch-finish` §1: `bun run check:golden` (`scripts/check-golden-fixtures.ts`, ADR 0019); CI `positions` job with the label `golden-fixture-approved` |
| Local Bun matches the `packageManager` pin | `branch-finish` §2: `bun run check:bun` (`scripts/check-bun-version.ts`); `backend-verify` step 1 also runs it |
| Conventions, architecture tests, types, tests, parity, workflow, security scan | `backend-verify`, `frontend-verify`, and CI (`docs/testing/ci.md`) |

Judge a plan gate on the plan state in each commit's parent, never on the first approval (L317, ADR 0018).

Decide a protected-path rule from the changed paths under the folder, not from parsed content (L320, ADR 0019).

## 9. Anti-patterns

- Module docs or a full plan for a Fast-tier change; a Fast or Bug change without its plan mini.
- An edit outside the planning paths before the plan is approved (§5 → Plan gate).
- A user stop at a gate with no blocker; a review round on an approved commit.
- A session that continues into the work of a position it does not hold (team mode).
- One question per message during design.
- Full code in the plan.
- A frontend task before the contract SHA exists.
- A local frontend wire schema that copies an `@hris/shared` schema.
- Two agents in one checkout on different branches.
- Two test runners on one Postgres database and Redis index pair.
- A coordinator that edits worker code.
- "Done" without fresh verification output.
- Loading a `superpowers:*` skill instead of the project skill or §4.
