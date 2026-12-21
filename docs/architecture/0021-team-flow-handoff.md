# 0021 Team flow hand-off

Status: Accepted (2026-11-29, T10; proposed 2026-11-29, branch `docs/team-flow-handoff`; plan
`docs/plans/2026-11-29-team-flow-handoff.md`, issue #545).
Module docs: none (platform change). Requirements: the plan → `## Discovery` (BR1–BR13,
AC1–AC19 with AC6b–AC6h, AC8b).

## Context

- Team mode is active on `staging` since PR #546. Holders: Mikael (every position), Epheyy
  (`SA`), Kujangga (`FE`), Ragel Listiyono (`QA`).
- A holder of several positions continues without a question (`docs/team.md:142`,
  `docs/ai-development-flow.md:323`, `feature-execute` SKILL.md:50).
- `ARC` writes every plan mini (`feature-plan` SKILL.md:19). A plan mini has one track
  (flow §5 → Executor rule). CI allows any position to commit `docs/plans/**`.
- `start-feature` step 4 asks the whole roster at the start, also for positions held by others.
- GitHub tracking starts at plan approval (`github-tracking` → Moments). `gh.ts` has no assign
  and no comment command. The SA phase has no issue.

## Decision

### 1. One owner per rule

`docs/team.md` §Position boundary owns the boundary question, the parallel choice, and the
per-position roster. `docs/ai-development-flow.md` §5 owns the Executor rule and the plan mini
track limit. Every skill cites these two sections and does not restate them.

### 2. Boundary question (BR1, BR2, BR13)

Team mode, Standard and Full. At the end of a position phase, the session checks the next
position in the hand-off order. It asks only when this session's holder holds that position.

```text
Tahap <POS> selesai (hand-off SHA <sha>). Anda juga memegang <NEXT>.
1 = Lanjutkan ke scope <NEXT>
2 = Berhenti: commit, push, hand-off ke <holder lain atau sesi lain>
```

After the contract lock, when this holder holds `BE` and `FE`:

```text
Contract lock selesai (<sha>). Anda memegang BE dan FE.
1 = Jalankan be dan fe paralel (worker per track, worktree per track)
2 = Lanjut be saja
3 = Lanjut fe saja
4 = Berhenti: commit, push, hand-off
```

When the next position has another holder too (for example `FE`: Kujangga, Mikael), the options
also name that holder: "Kujangga mengambil fe secara paralel". Answer 2 ("stop") or a hand-off to
another holder runs §5 hand-off steps, then the session ends. Solo mode, Fast, and Bug ask no
boundary question. Fast and Bug ask the holder choice at the Plan stop instead (§3).

### 3. Plan mini author and tracks (BR3, BR4)

| Case (team mode) | Plan mini author | Tracks |
| --- | --- | --- |
| Every touched path belongs to one holder | That holder | One |
| Paths of two holders, no Standard trigger | `ARC` | `be` and `fe` allowed, at most 3 tasks; one executor question per track |
| Any Standard trigger (contract, schema, permission, cross-module) | Escalate to Standard | — |

The Plan stop of a two-track plan mini asks the holder of each track when the position has
several holders. Both tracks start after the Plan stop; no contract lock exists on Fast.
Solo mode keeps one track per plan mini. L143 still classifies an escalated fix that touches
both apps as Full.

### 4. Per-position roster (BR9–BR12)

| Who | Asked when | Fields in `Execution Context` |
| --- | --- | --- |
| `start-feature` step 4 | Job start | `Positions`, `GitHub tracking`. Single-holder job: the whole roster, as today |
| `SA` holder | Phase start | `SA executor` (written in the SA hand-off note; `ARC` copies it) |
| `ARC` holder | Phase start | `Contract executor`, `Doc reviewer` (DESIGN, PLAN) |
| `BE` holder | Phase start | `be executor`, `be run shape` |
| `FE` holder | Phase start | `fe executor`, `fe run shape` |
| `QA` holder | Phase start | `Code reviewer (branch)`, `QA final reviewer` |

A field stays `PENDING` until its holder answers and commits it in the first commit of its
phase. A `PENDING` executor still blocks its track (flow §5 → Executor rule). The cross-track
`orchestrator` runs only when one holder holds every track of the job.

### 5. GitHub board (BR5–BR8)

`docs/prd/README.md` and `team:queue` stay the source of truth. Each hand-off commits the PRD
row first, then updates GitHub. A failed GitHub step is reported; the PRD row stays.

```mermaid
sequenceDiagram
    participant S as start-feature step 4
    participant GH as GitHub
    participant SA
    participant ARC
    participant T as BE / FE
    participant QA
    S->>GH: milestone <topic>, 5 phase issues, assignees from Positions
    SA->>SA: discovery, Ready stop, PRD ready / Next ARC, push
    SA->>GH: close "SA discovery", comment @ARC holder on "ARC design+plan"
    ARC->>ARC: design, plan, start bundle, contract lock, push
    ARC->>GH: tick checklist, comment @BE and @FE holders on track issues
    T->>T: track tasks, track PR
    T->>GH: close track issue, comment @ARC holder
    ARC->>GH: records, comment @QA holder on "QA review"
    QA->>GH: close "QA review" at sign-off, close milestone after merge
```

- Milestone title: the branch short name (`<topic>`). Phase issue title: `<topic> — <POS>
  <phase>`. Labels: `position:<POS>` and `job:<type>`.
- Fast and Bug: one issue without a milestone, only on `ya` to the tracking question at the
  Plan stop. Assignee: the plan mini author; a second track adds its holder.
- `gh.ts` gains `issue create --assignees a,b`, `issue assign --number <n> --logins a,b`, and
  `issue comment --number <n> --body-file <f>`. `labels ensure` adds the five `position:*`
  labels. The new commands follow the existing permission note: `issue comment` and
  `issue assign` change shared state.
- A hand-off comment names a real login with `@`. It never names a placeholder.

## Consequences

- Mikael can stop at any boundary on Standard and Full and let another session or holder
  continue. Up to four extra questions on a Full job that Mikael runs alone.
- Kujangga runs an FE-only Fast or Bug change alone, plan mini included.
- A Fast fix with BE and FE tasks stays Fast in team mode, so L143 and the solo plan mini rule
  now differ by mode.
- Two boards exist. The PRD wins; drift is reported, not repaired silently.
- Fixed with this change: `github-tracking` names the old origin `erp-flamboyan` and says
  `test:scripts` does not run its tests; root `package.json` runs `./.agents/skills` too.

## Affected files

`docs/team.md`, `docs/ai-development-flow.md` (§2.0, §5 Executor rule and Position boundary),
`AGENTS.md` (Team mode summary), skills `start-feature`, `feature-discovery`, `feature-design`,
`feature-plan` (with `templates/plan.md`, `templates/plan-mini.md`), `feature-execute`,
`branch-finish`, `bug-fix`, `orchestrator` (`references/roster.md`), `github-tracking`
(`scripts/gh.ts`, `scripts/gh.test.ts`, `templates/`).
