---
name: feature-design
description: 'Standard and Full design after the Ready stop of feature-discovery: ask only open design choices, pick an approach, write the module docs (ui.md first when screens exist; full folder on Full, delta on Standard). Use for "rancang fitur", "desain modul", or before feature-plan.'
---

# Feature Design

**Team mode position:** `SA` (README, `ui.md`) and `ARC` (`api.md`, `data.md`, `flow.md`, ADRs). Run `bun run team:whoami` first. Another position's work gets
the refusal of `docs/team.md` → Position guard, even when the user insists.

Turn the Ready requirements into module docs. The output is the folder `docs/modules/<module>/`
(`module-documentation`), not a separate spec file. `feature-discovery` owns the **what** and
the **why** (problem, rules, examples, coverage). The design says **how the system meets
them**: screens, API, data, and flows, in that order when the change has screens (step 3). The
plan says **who does what, checked how**. This skill writes no tasks.

**Gate:** an active job-type branch (`start-feature`, `docs/ai-development-flow.md` §2.0) and
a `Ready:` line from `feature-discovery` step 7. Without it, run `feature-discovery` first. A
`bugfix/` or `refactor/` branch escalated to Standard or Full keeps its prefix. Run `start-feature` steps 0–4
before this skill, also when the user starts here (L318). In team mode on Standard and Full, each
holder asks the roster of its phase at the phase start (`docs/team.md` → Roster per position). In
solo mode, and for a single-holder job, the roster comes from step 4.

| Tier | Output of this skill |
|---|---|
| Full | The complete `docs/modules/<module>/` folder for the change |
| Standard | The delta: only the touched files and sections of `docs/modules/<module>/`, items marked `planned`. A platform change writes an ADR in `docs/architecture/` instead (a planning path, flow §5 → Plan gate) |
| Fast, Bug | Not used. The plan mini holds the design (`feature-plan`) |

**Owners in `team` mode** (`docs/team.md`): the System Analyst (`SA`) writes the requirement
parts: `README.md` (from discovery) and the `ui.md` requirements (Screen flow, Elements,
Permission matrix). The System Architect (`ARC`) writes the technical parts: `api.md`,
`data.md`, `flow.md`, `SOP decisions`, and an ADR when one is needed. Each position self-reviews
only its own files before its hand-off: `SA` runs step 6 part A, `ARC` runs step 6 part B. The
plan does not exist yet at the `SA` hand-off, so `SA` writes its self-review result in the
hand-off note, and `ARC` copies it into the plan ledger as the row `self-review SA` when
`feature-plan` creates the plan. In `solo` mode, one session writes all files and runs both
parts.

**SA hand-off (team mode).** After part A passes, `SA` writes the hand-off note in the README
`## Ready` section (self-review result, open questions for `ARC`). In the same commit, `SA`
sets the PRD row to `Next: ARC` (status stays `ready`). The note also holds the SA roster
(`SA executor`). Then `SA` asks the boundary question when it also holds `ARC`
(`docs/team.md` → Position boundary). `ARC` finds the module with
`bun run team:queue --position ARC`.

## Steps

### 1. Load context (no questions yet)

Read, in this order, and stop reading when the scope is clear:

1. The `Problem and impact`, `Business rules`, `Acceptance criteria`, `Abuse cases`,
   `Coverage`, and `Clarifications` sections from `feature-discovery`. They are fixed inputs:
   do not ask them again and do not change them silently.
2. `docs/product-context.md` — vocabulary and domain limits. If the work needs a `PENDING`
   section, put it in the question batch.
3. `docs/modules/README.md` and the docs of every module the change touches. When a module
   has no `docs/modules/<module>/` folder yet, read its legacy docs instead:
   `apps/api/docs/application/<module>/` (scope `README.md` and `frontend-integration.md`).
   These are history: read them, never edit them.
4. The rules of each touched track, once per session: `backend-dev-flow/references/rules.md`
   and `frontend-dev-flow/references/rules.md`. `docs/DESIGN.md` for UI scope; for a new or
   changed screen, also `frontend-design` (floorplan, dialog or page, actions, messages). Before a design changes a write dialog, read its `docs/DESIGN.md` Known Deviations rows; adopt each touched rule or ask (L510).
5. The open decisions in `AGENTS.md`. If the change depends on one, it goes in the batch.

`feature-discovery` wrote the `## Codebase findings` and the research. Add only the findings
that a design choice needs (`docs/conventions/discovery.md` §1): the closest tables in `apps/api/migrations/`,
`apps/api/internal/modules/<module>/`, `packages/contract/openapi/paths/<module>.yaml`,
`packages/contract/permissions.yaml`, `apps/web/src/features/<module>/`, and
`apps/web/src/app/(application)/<module>/`. Do not ask what the findings already answer. End
the findings with a recommendation and its reason. Lead the question batch with that
recommendation.
An integration contract names a record by its business code, and locks that code while a client uses it (L048).

State the session scope in one line: `product` (several modules of one area, designed together
so their contracts agree) or `module` (one module). `docs/prd/README.md` → Design session
scope. A `product` scope writes one module folder per module in one pass. It asks one batch for
all modules, grouped by module, with at most 5 questions per module.

Before a design adds a database invariant, grep its columns in `scripts/`, seeds, and test fixtures (L137).
Before a design loosens or moves a validation rule, grep the goose files in `apps/api/migrations/` for CHECK constraints on its columns.
Do the same before a design adds a value to a text column. The OpenAPI enum does not show CHECK constraints (L261, L546).
Before a design moves rows into existing tables, list every CHECK and trigger of each target table (L574).
Before a design adds a Restrict FK to an existing table, grep test and script deletes of that table (L290).
Before a design adds a balance kept per period (for example a leave balance per year), name what writes its balance row in each new period. Every balance read uses the rows of its exact period (L238).
Before moving static registry keys to data, grep every helper import and key parser; name each in the design (L202).
Before you copy a timeout or limit from a neighbor, compare its input bound with this module's bound (L380).

### 2. Ask the design choices

The business questions are closed at Ready. Ask only the **design choices** that the
requirements leave open, in the format of `feature-discovery/references/coverage.md` §3. At most
5 per message (per module for a `product` scope). With no open choice, skip this step and say
so. Each question has a recommended default with its source. The user can answer "default".
Ask each question as a choice of 2–4 options, recommended first, with the CLI choice tool when
it exists (Claude Code `AskUserQuestion`); otherwise number the options (L052). Record each
answer in `Clarifications`.
When an answer names where a feature lives, apply it to the module, routes, menu, and permission keys (L237).

A design choice that changes a rule or an example reopens it. Go back to `feature-discovery`
step 6 for that item, and ask the Ready stop again.

Ask only what changes the design. Pick from these topics, in order of impact:

| Topic | Example |
|---|---|
| Screen flow (C7) | "Approve from the list row, or only from the detail? Default: detail, one confirm dialog." — one flowchart card per option |
| Actors, permissions, scope (S05) | "Can a division head see employees of other divisions? Default: no." |
| Data and delete strategy (D11) | "Restore deleted employees? Default: soft delete with `deleted_at`." |
| States and transitions (D12) | "Can an approved leave request go back to draft? Default: no." |
| Background work (J01–J03) | "Import as a River job? Default: queue job with progress." |
| List loading mode | "Mode daftar untuk <screen>? 1 = paginasi (default), 2 = infinite scroll, 3 = infinite + virtualisasi" — one line per list screen (`AGENTS.md` → Open decisions) |
| Contract compatibility (H06) | "Can the list response change shape? Default: additive only." |

If the answers open a new material choice, ask one more batch. Never more than two batches
without showing a draft.

When a question has a visual trade-off (screen flow, state machine, ERD, screen layout, list
mode), load the `design-board` skill, write the option cards, and run its render script with
`--board`. Send the output path with the batch. The chat message still holds every question;
the board mirrors it.

Before a rule sums two balance sources, ask where each change is booked and how it moves (L026).

### 3. Find the elements (a change with screens)

Skip this step when the change has no screen (a job, a platform change, an API-only change).

Load `frontend-design` for the floorplan of each screen. Write `ui.md` first
(`module-documentation/templates/ui.md`), before any endpoint or table:

1. **Screen flow:** one Mermaid flowchart of places (screens, dialogs) and connection lines
   (the action that moves the user). Mark the entry point per role. Keep it under 12 nodes;
   split it by role when it is bigger.
2. **Elements per screen:** the floorplan, one wireframe, and one `Elements` table. Each row
   names the data shown, the action, its endpoint (method and path), its permission key, and
   its `ACn`.
3. **Permission matrix:** role × action, every cell `allow` or `deny`. Join two actions in one row only when one scope rule covers both actions (L585).
4. **Screen per AC:** add the `Screen` of each acceptance criterion in `README.md`.

Then derive, in this order:

- `api.md`: the union of the endpoint cells. The Consumer rule (`module-documentation` rule 2)
  applies. A read may serve one screen; a write stays on the resource that owns the invariant
  (D12–D14, S10, S11).
- `data.md`: the fields the screens show, plus the invariants and the delete strategy (D11).
  Normalize as `backend-database` says; a screen does not dictate a table.
- `flow.md`: the state machine behind the actions, the jobs, and the cross-module calls.

The reason: a contract derived from the screens is stable before the contract lock (flow
§6.2). A contract derived from the ERD changes when the frontend starts.

### 4. Choose the approach

- One clear approach: state it and the reason in one or two lines.
- A real trade-off: show 2 approaches in a small table (cost, risk, reversibility) with one
  recommendation. Do not invent a third option to fill a table.

### 5. Write the module docs

Load `module-documentation`. Create or update only the module docs that the change needs.
With screens, follow the order of step 3. Mark new items `planned (<plan path>)`; write the
plan path when `feature-plan` creates it. Add the module to `docs/modules/README.md` if it is
new. The PRD row (`docs/prd/README.md`) belongs to the session that talks to the user: the
inline session or the orchestrator writes it, a docs worker never does.

A change that touches two modules updates both folders. Cross-module calls go in `flow.md` of
the calling module.

Before the plan approval, write a new domain term in the module docs. Change `docs/product-context.md` only in a plan task (L366, L549).

### 6. Check before you show it

Part A — requirement files (`SA` in team mode; `README.md` and the `ui.md` requirements):

- [ ] Every user answer appears in the docs, and every `Clarifications` entry still holds.
- [ ] No business rule or term is invented. Each assumption is an `ASSUMPTION` row in
      `Clarifications`.
- [ ] Each acceptance criterion can be tested or checked as a QA black-box case.
- [ ] With screens: every screen has its Screen flow entry and `Elements` table, every
      `Elements` row names the data it shows or sends, and no permission matrix cell is empty.
- [ ] With screens: `ui.md` has the Screen design decisions table from `frontend-design`
      before any `Elements` table (L326).
- [ ] With screens: a `BRn` that names a UI column lists its screens; a UI test asserts that
      header (L525).

Part B — technical files and the whole folder (`ARC` in team mode; after part A):

- [ ] Permission keys, delete strategy, and contract compatibility are decided. A renamed endpoint lists every old response field as kept or dropped (L516).
- [ ] `data.md` names the database constraint of each new invariant; a flag column scopes it for old rows (L223).
      Bound each input of a stored snapshot. Its CHECK must accept every result that the read
      can show (L458).
- [ ] Give every designed cancel or reversal a scope, key, and `request_hash` column in `data.md`
      before the contract lock (S11, L452).
- [ ] Before the design calls a resend safe, name where the identity and result of the first
      attempt are stored (L455).
- [ ] Grep each permission key and status name in the module folder; every hit agrees (L224).
- [ ] With screens: the Consumer rule (`module-documentation` rule 2) holds. Every
      `Elements` data name has a source in `data.md` or `api.md`.
- [ ] `SOP decisions` lists every choice with its rule ID.
- [ ] Build a content fingerprint from the screen's own row scope and every field it shows, as JSON tuples. A text delimiter on free text cannot tell `null` from the text "null" (L267).
- [ ] For each rule ID the docs cite, read its rule row; the docs cover each of its clauses (L226).
- [ ] State the lock of each check before a side effect; without a lock, name the cleanup and plan its test (L233).
- [ ] When the design restates a rule or names a deviation, read the rule row and its machine check.
      Quote both by path:line (L360, L505). Check the polarity of each condition (L360).
- [ ] Before the design reads "the previous run" from a result table, list what overwrites or deletes its rows (L368).
- [ ] The design part of the `module-documentation` checklist passes.

### 7. Commit and review

Commit the docs (`docs(<module>): design <topic>`). Then:

- **Full:** run the DESIGN review now. In a pipeline, the orchestrator runs the loop. Inline,
  run `.agents/prompt-review.md` stage DESIGN when the roster names a doc reviewer.
- **Standard:** no review here. `feature-plan` sends the design delta and the plan as one
  DESIGN+PLAN review.

Before the user sees the design, load the `design-board` skill and run its render script with
`--open`, so the user sees the diagrams and wireframes, not the Mermaid source. Add
`--module docs/modules/<module>` only when that folder exists. A platform change has no module
folder: pass `--doc <ADR path>` instead.

Do not ask the user to approve the design alone. The user approves the design and the plan
together, in the start bundle (`docs/ai-development-flow.md` §5, `feature-plan`). An answer from
the question batch that changes the design is folded in before the review. Commit the docs. On Full,
close the DESIGN review first. Then set the module's row in `docs/prd/README.md` to `designed`
with `Next: ARC`. The inline session or the orchestrator writes it. The docs are written and committed, and
on Full the DESIGN review is closed. The plan is still open, and `ARC` writes it.
`feature-plan` sets `Next: USER` when it asks the start bundle. `feature-discovery` added the
row; add it now only if it is missing. Then continue with `feature-plan`.

## Anti-patterns

| Do not | Do instead |
|---|---|
| One question per message | One batch, at most 5, with defaults |
| Ask a business rule again, or change one silently | Use the Ready sections; reopen `feature-discovery` for a change |
| Ask what the code answers | Put it in `## Codebase findings` |
| Approve section by section, or the design apart from the plan | One start bundle: design and plan together |
| Write tasks, file lists, or code | Those belong to `feature-plan` |
| Copy schema fields or column types | Name them; the OpenAPI spec and the goose files are the source |
| Fill every template "for completeness" | Only the files the change needs |
| Describe a state machine or layout choice in prose | One card per option on the `design-board` |
| Write `data.md` or `api.md` before `ui.md` on a change with screens | Step 3: elements first, then the endpoints, then the tables |
| One `GET /<screen>-page` per screen for writes too | Reads may be per screen; writes stay on the owning resource (D12–D14) |
| Write a separate spec file | The module docs are the design |
| Error tables, per-AC test lists, or lock steps in module docs | Put them in the plan; module docs name rules and contracts (L062) |
