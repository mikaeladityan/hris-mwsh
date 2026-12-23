---
name: feature-discovery
description: 'Discovery before a Standard or Full design: frame the problem, research practice with sources, challenge the idea, map BRn rules to ACn examples, ask in rounds until coverage is Clear, then the Ready stop. Use after start-feature, for "bahas fitur", "brainstorm", or an unclear business rule.'
---

# Feature Discovery

**Team mode position:** `SA`. Run `bun run team:whoami` first. Another position's work gets
the refusal of `docs/team.md` → Position guard, even when the user insists.

The user owns the **what** and the **why**. The agent finds facts, proposes defaults with
sources, and asks. It never decides a business rule alone. The output is the requirement that
`feature-design` turns into a design, and that QA later tests as black-box cases
(`docs/team.md` → Positions, `QA`).

**Gate:** an active job-type branch and `start-feature` steps 0–4. Run `start-feature` steps 0–4
before this skill, also when the user starts here (L318). In team mode on Standard and Full, the
`SA` holder asks the SA roster at the start of this phase (`docs/team.md` → Roster per position).
In solo mode, and for a single-holder job, the roster comes from step 4.

**Owner:** in `team` mode, the System Analyst (`SA`) runs this skill and signs the Ready stop.
In `solo` mode, the session that talks to the user runs it (`docs/team.md`).

| Tier | Discovery |
|---|---|
| Standard, Full | This skill, every step. It ends with the Ready stop |
| Fast, `chore`, `docs` | The `Coverage:` line of the plan mini (`feature-plan`). Ask one round only for a `Missing` category |
| Bug | `bug-fix`: the user confirms the expected result when no doc or test states it |

## Where it writes

The module `README.md` (`module-documentation/templates/README.md`): `Problem and impact`,
`Codebase findings`, `Business rules`, `Acceptance criteria`, `Abuse cases`, `Coverage`,
`Clarifications`, and `Ready`. Create the folder and the `docs/prd/README.md` row (`idea`)
now. A platform change has no module folder. Create its plan file now,
`docs/plans/YYYY-MM-DD-<topic>.md`, with only a `## Discovery` section that holds these
sections. `feature-plan` later fills the rest of the same file.

Keep impact maps and task-order drafts in `docs/modules/<module>/` or `/tmp/<topic>/`, never `docs/plans/` (L328).

Discovery writes requirements only. It writes no table, endpoint, or screen layout.

## Steps

### 1. Frame the problem

From the request, write `Problem and impact`: the problem, who has it, the outcome, the success
signal, the non-goals, and the affected modules and data. Mark a gap `Missing`; do not fill it
with a guess. Use the terms of `docs/product-context.md` → Domain Vocabulary.

### 2. Discover and research

Run `docs/conventions/discovery.md` §1 (codebase) and §2 (research). Research is required here.
Find the business norm, the regulation, the known abuse cases, and the library guidance for the
feature. Use the source order in `references/sources.md`. Write each fact as a `Practice:` line
with its source in `Codebase findings`. A default without a source is `[Guessing]`, and the
question says so.

A rule can read rows that another screen hides or locks. Then find how a user creates those rows.
Write that path, or its absence, in `Codebase findings` (L260).
Search a UI term rename case-insensitively; lowercase uses inside sentences count too (L259).
Before a design changes a print, read the DS-P rules of `docs/DESIGN.md`.
Also read the existing print colors (L439).
Also list each existing signature box of that print and name its new role (L272).
Before a design sets a format rule on a stored column, query its value shapes in a dev database clone (L322). Before a rule targets holders of a permission key, count the active accounts that hold it in the development data (L552). Before you propose a default, ask the user what each unexplained stored form means (L413).
When a module replaces old modules, list each old behavior from code as a BR or a non-goal (L327).
Before design, read the legacy HRIS sections that the backlog row names (`Input: legacy HRIS PRD §N`). See `docs/product-context.md` → Legacy HRIS Reference (L591).
Check each copied old screen behavior against the rule catalogs. A violation becomes a non-goal or a fix (L353). Before you mark an existing screen state compliant, check every condition of the rule on that screen (L503).

### 3. Challenge the idea

Before the first question, list the weak points of the request. Look for risky assumptions,
conflicts with `docs/product-context.md` or a module, and cheaper ways to the same outcome.
Give each weak point its evidence. Say "no weak point found" when there is none. Never invent
an objection.

A request that adds an organization boundary, data ownership per deployment, or isolation
between deployments hits an open decision (`AGENTS.md` → Open decisions, S09). Say so as the
first weak point, and stop the rule mapping for that part until the user decides.

### 4. Map rules and examples

Write the example map (Example Mapping):

- **Rule:** one business rule → one `BRn` row, with its source.
- **Example:** one concrete case per rule in Given/When/Then → one `ACn` row that names its
  `BRn`. Add a negative example for each rule that rejects something. QA runs these rows as
  black-box cases. Before Ready, compute every number in an example against its rule; a wrong
  example becomes a wrong test. Plan a 429 acceptance case as QA black box; `middleware.RateLimit` is off under NODE_ENV=test (L190).
  Before an AC names a status code for an existing field, read the status that the route's request validator answers for it
  (`apps/api/internal/platform/httpx/middleware/validator.go`, L292).
  Check each example setup against the unique keys of its table (L313).
  Check each example setup against the state guards of the code before Ready (L528).
  Check a float sum example in every addition order (L313).
  Trace each example input from its source through every rounding step before you claim a float bug (L315).
  For a queued action, an AC names 202 and the job status, never the service HTTP status (L358).
- **Question:** each fact that nobody can answer yet → the question list.

A rule with many examples is too big: split it. Many rules mean a big feature: propose a split.
Check each rule with the qualities in `references/coverage.md` §2.

### 5. Mark the coverage

Fill the `Coverage` table with the 13 categories of `references/coverage.md` §1. Each category
is `Clear` (with its source: user, `path:line`, or a URL), `Partial`, `Missing`, or `N/A` with a
reason. `Partial` and `Missing` categories add questions.

### 6. Ask in rounds

Use the question format in `references/coverage.md` §3. Per round:

1. Send at most 5 questions in one message. Pick them by impact times uncertainty. Use the CLI
   choice tool when it exists (Claude Code `AskUserQuestion`); otherwise number the options.
2. Each question says why it matters and gives 2–4 options. The first option is the
   recommended default, with its source. Before an option cites a neighbor's behavior, read that
   code path and cite its path:line (L170). Before a default on concurrency, locking, or deletion,
   check its `backend-dev-flow/references/rules.md` row (D11–D14). Before an option names a run or
   item type, cite its source and trace its planning path (L367). Before an option says a field or
   step is removed, check the goose files in `apps/api/migrations/` and the precedent slice code (L564).
3. Record each answer in `Clarifications` as `Q → A` under `### Session YYYY-MM-DD`.
4. Apply each answer to its section at once. Replace text that the answer makes wrong.
   After a rule change, grep the module README for its term and fix every AC with the old behavior (L178).
5. Update `Coverage` and the question list. A new conflict between answers is a question.

Repeat until every category is `Clear` or `N/A`, or until the user says "cukup". On "cukup",
each open item becomes an `ASSUMPTION` row in `Clarifications`, with the default that applies.
Use `design-board` option cards for a question with a visual trade-off.

### 7. Ready stop

Check the Definition of Ready (`references/coverage.md` §4). Then ask in one message:

```text
Ready untuk masuk design? Ringkasan: <problem>, <n> rules, <n> examples, <n> ASSUMPTION.
ya / ubah <apa>
```

This is the first user stop on Standard and Full (`docs/ai-development-flow.md` §5). On `ya`,
write `Ready: YYYY-MM-DD, <user | SA name>` in the `Ready` section. Set the PRD row to `ready`
(`docs/prd/README.md` → Status values), and commit (`docs(<module>): discovery <topic>`).

- With screens: set `Next: SA`. `SA` still writes the `ui.md` requirements (`feature-design`
  step 6 part A). The SA hand-off comes after that.
- Without screens: write the SA hand-off note now (self-review result, open questions for
  `ARC`), and set `Next: ARC`.
- Team mode: the SA roster goes in the SA hand-off note (`SA executor`). The `SA` holder asks
  it at the start of this phase. `ARC` copies it into the plan.
- Team mode, Standard and Full: at the SA → `ARC` boundary, ask the boundary question
  (`docs/team.md` → Position boundary). It applies only when this holder also holds `ARC`.

Then load `feature-design`. On `ubah`, go back
to the step that the change touches.

## Anti-patterns

| Do not | Do instead |
|---|---|
| Choose a business rule and write it as a fact | Ask it with a sourced default; record the answer |
| Give a default from memory | Research it (`references/sources.md`), or mark it `[Guessing]` |
| Ask what the code or a source answers | Write it in `Codebase findings` and mark the category `Clear` |
| Ask one question per message, or 15 at once | Rounds of at most 5, ordered by impact |
| Write a rule without an example | One Given/When/Then example per rule, plus a negative one |
| Hide an open item | An `ASSUMPTION` row that the start bundle shows |
| Assume an organization or tenant scope | Name the open decision and ask (S09) |
| Design tables, endpoints, or screens here | `feature-design` does that after Ready |
