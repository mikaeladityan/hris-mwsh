---
name: lessons-learned
description: 'Record a lesson after a mistake or incident (failed Verification, blocked command, review finding, user correction), find lessons before work starts, close out every execution, and fold lessons into skills. Use for "pelajaran", "lessons", "sudah pernah kejadian", "jangan", "fold lessons". Not for product decisions.'
---

# Lessons Learned

A lesson is a mistake or incident that must not repeat, written as one rule the next agent can
apply. Lessons live in `docs/lessons/`, so every agent and model family reads them. Agent
memory does not count (`docs/conventions/discovery.md` §3).

Script: `bun .agents/skills/lessons-learned/scripts/lessons.ts <command>` (`lessons.ts` below).

## When to write one

Write a lesson in the same session, as soon as the cause is known, before the next task, when:

- a Verification or gate fails for a reason the plan did not foresee (a goose `Down` section
  did not drop an index that its `Up` section created, so `migrate down` then `migrate` failed);
- a command errors, is blocked, or needs a retry (`sed -i` on macOS; `codex exec` waited on stdin);
- a reviewer of another model finds a real gap, or answers BLOCKED;
- a security gate or a browser check finds a defect;
- the user corrects the agent ("kenapa diulang", "jangan");
- the agent lost more than a few minutes that a note would have saved.

Write it now, in the commit of its fix, not batched at `branch-finish` (L032). Write it only
with the evidence: the failing output, the review finding, or the user's words. A lesson without
evidence is a guess; do not write one.

No lesson for:
- a one-step slip (a typo, a missed import, a wrong path fixed at once);
- a product decision (module docs or an ADR);
- a reviewer finding that the author rejected with evidence;
- a fact that the code already states.

An accepted review finding that is not a one-step slip gets a lesson.

## How to write one

A read-only reviewer (`.agents/prompt-review.md` rule 2) runs only `find` and `check`. It
reports the lesson it would write as a finding; the author writes it.

1. Find the rule first, then the symptom: `lessons.ts find <keyword> ...`. A folded hit prints
   `→ read <owner file>`; read that line too. On a hit, improve that lesson, its guard, or the
   owner line. Never add a twin: a second lesson for one rule splits the guard.
2. Create the entry:
   `lessons.ts new --slug <kebab> --title "<t>" --area <area> --source <source> --rule "<one sentence>" --keywords a,b,c`
   Areas: `backend`, `frontend`, `database`, `security`, `review`, `process`, `shell`, `tooling`, `docs`.
   Sources: `execution`, `review`, `verify`, `security`, `browser`, `user`.
3. Fill the five sections (`references/template.md`): Symptom, Cause, Rule, Guard, Evidence.
   Replace every `TODO`. Write the rule as one command sentence of at most 20 words. The guard
   names what stops a repeat (test, lint, skill or rule line, script check). "none yet" is
   allowed and is itself a follow-up.
4. Move the rule to where the next agent reads it at the moment of the mistake: a skill step, a
   `rules.md` row, a template, or a `verify-greps` pattern. The lesson file keeps the story and
   points there.
5. Author only: run `lessons.ts check || exit 1` in the same command as `git commit`, so a
   failed check stops the commit. Do not pipe the check into `tail` or `grep`: the pipe
   returns their exit code (L297). Commit the lesson with its fix
   (`docs(lessons): L0NN <title>` when it is alone).

## Close-out once per job

Every job ends with this step once, also on the Fast path. The repo has no hooks (flow §8.2),
so one caller runs it: `branch-finish` §3, or `bug-fix` §8 for a Bug job. Verify reports and
track gates do not run it. They record each incident in the plan's ledger for it.

1. List the job's incidents from the ledger rows (the triggers in "When to write one"). Check
   that each has its lesson from the commit of its fix, or a reason for none. Write a missing
   lesson now, with its evidence. The close-out is a completeness check, not the place to batch lessons (L032).
2. Run `lessons.ts check`. Errors block "done".
3. End the report with one line: `Lessons: L0NN[, L0NN] | none — <reason>`.
4. When `check` warns that the fold threshold is passed, add: `Fold due: N active lessons`.
   Do not fold on a feature or bugfix branch; the fold gets its own `docs/` branch and review.

## When to read them

Reading is mandatory. An agent that skips `find` repeats a recorded mistake.

- `feature-context-load` step 5 and the `backend-dev-flow` / `frontend-dev-flow` preflight:
  `find` with the layer and module keywords. Read the hits before the first edit.
- During execution: before a task that adds a tool, layer, or library keyword that the track
  has not used yet, run `find` with that keyword.
- `bug-fix` §4: `find` with the error text and symptom words before the first hypothesis.
- Before a cross-model review round: `find review` and read `references/review-lessons.md`, to
  avoid the known causes of `BLOCKED`.
- `branch-finish` §3: `check` passes, and each branch incident has a lesson or a "no lesson"
  note in the plan ledger.

## Fold: move lessons into the skills, then delete them

The fold moves each rule into the skill step where the mistake happens and deletes the lesson
file. Git history keeps the story; the index row keeps the id.

Start when `check` warns (more than `FOLD_THRESHOLD` = 15 active lessons) or the user asks.
Use its own branch `docs/lessons-fold-YYYY-MM-DD` (job type `docs`, flow §2.0).

1. Run `lessons.ts audit`. It prints each active lesson, its guard, and the files that cite its id.
2. Read each entry file, then decide:
   - **Fold**: one owner file is clear, and the lesson's branch is not still open.
   - **Keep**: its branch or review is still open, or no owner file fits yet.
     Before you decide, run `git fetch origin --prune`. Keep each lesson whose file an open PR changes (L298).
   - **Retire**: the tool or the rule changed and the lesson is now wrong.
3. Find the owner: the file the agent reads at the moment of the mistake.
   - `backend`, `database`, `security` (API): a backend layer skill or a row in `backend-dev-flow/references/rules.md`.
   - `frontend`, `security` (web): a frontend layer skill or a row in `frontend-dev-flow/references/rules.md`.
   - `review`: `references/review-lessons.md` or `.agents/prompt-review.md`.
   - `process`, `docs`: the phase skill (`feature-plan`, `feature-execute`, ...) or `docs/ai-development-flow.md`.
   - `shell`, `tooling`: the skill that runs the command, else `docs/ai-development-flow.md` §8.

4. Group the lessons by owner. Merge two lessons that say the same thing into one rule. Write
   the rule as a command line of the owner file, with a short reason. The line must stand
   alone. Compare the line with the lesson rule word by word: keep every condition, such as
   "in the same commit". Count the words of each new line (max 20 for an instruction).
   Merge the rule into an existing bullet of the owner when one covers the same step. Append a
   new line only when no bullet fits. Never append a list of one-off "Before X, grep Y" lines.
5. Show the fold table to the user and stop for approval. Delete nothing before it:

   | Lesson | Decision | Owner file → section | New or changed line |
   |---|---|---|---|

   The fold table approval is the Plan stop. Before the first skill edit, commit a plan mini
   (`docs/plans/YYYY-MM-DD-lessons-fold.md`) that records it. Without that commit,
   `check:plan-gate` fails (L347).

6. After approval, per folded lesson:
   - Write the line into the owner file. End it with the lesson id, for example `(L0NN)`.
   - Run `git rm docs/lessons/L0NN-<slug>.md` (one file per command; never a recursive delete).
   - Set its index `Status` to `folded → <owner file>`, a repo-relative path. Keep the row.
7. Run `check || exit 1` with the commit. `check` fails on a folded row when its entry
   file still exists. It also fails when the owner file is missing or does not cite the id.
8. Send the branch to the cross-model reviewer: it changes skills (flow §2.0).

The folded row stays: `new` never reuses an id, and old citations in `docs/reviews/` and
`docs/plans/` still resolve. `find` prints `→ read <owner file>` for a folded hit. Do not
rewrite historical records to remove an id.

## Merge two branches that both added lessons

Two branches that each run `new` take the same next id. Keep every lesson of both branches:

1. Keep the lessons of the branch that merged first at their ids.
2. Give each lesson of the other branch the next free id, in its order.
3. Rename its entry file, and change its `# L0NN` title to the new id. When both branches used
   one slug for two different lessons, give the renumbered lesson a new slug too. When both
   branches added the same lesson (same rule), keep one entry.
   After the rename, check that each title id equals the id in its file name (L249).
4. Move its index row to the end of the index.
5. Grep the old id in the `docs/plans/`, `docs/reviews/`, and skill lines of that branch.
   Change each citation of the renumbered lesson.
6. During the merge, before the merge commit, run `lessons.ts merge-check [<their ref>]`
   (default `MERGE_HEAD`). It fails when a lesson of either side is gone. A renumbered rule, a
   lesson with a new slug and the same rule, and a lesson that one side folded pass.
7. Run `lessons.ts check`. It fails on a repeated id, a shared slug, or index rows out of order.
   It warns on an id missing from the index.

Never resolve the index conflict by taking one side: that drops the lessons of the other branch.

## Retire

When a tool or rule change makes a lesson wrong: set its index `Status` to `retired`, add a
`Retired:` line under the title with the reason and the date, and keep the file. A retired
lesson does not count toward the fold threshold.

## Files

- `docs/lessons/README.md`: the index (id, date, area, rule, keywords, status `active`, `retired`, or `folded → <file>`).
- `docs/lessons/L0NN-<slug>.md`: one active or retired lesson.
- `references/template.md`: what each section must say, with a worked example.
- `references/review-lessons.md`: the review lessons every review prompt must honor.
- `scripts/lessons.ts`: `new`, `find`, `audit`, `check`, `merge-check`. `check` warns past the
  fold threshold. It fails on a folded row with a file left, no owner file, or an owner file
  without its id. It also fails on an index or section gap, a `TODO`, a rule over 20 words, or a
  long sentence. It fails when index ids repeat or are out of order, or two entries share a
  slug. It warns on a missing id (a lost row). Tests:
  `bun test ./.agents/skills/lessons-learned/scripts/lessons.test.ts`.
