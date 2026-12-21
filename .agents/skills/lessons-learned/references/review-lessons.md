# Review lessons

What cross-model review rounds taught about the reviewer side. Every prompt that
`.agents/prompt-review.md` builds honors these. Each item points to its lesson in `docs/lessons/`.

## One sweep with every finding, then a scoped verification (L012)

- The design review of the flow port ran 14 rounds. Each round found one more finding, because
  the reviewer reported only the first or the most severe one.
- Propose effort `high` for DESIGN, PLAN, and workflow-docs reviewers. The user decides (L020).
  Ask for every finding in one reply (`.agents/prompt-review.md` rule 7).
- Fix all accepted findings in one batch. Then send only the delta since the last reviewed SHA
  (`orchestrator/references/review-loop.md` step 2). The loop ends at the first `APPROVED`.

## Slices and reads (L002)

- A reviewer reads files through a shell whose output is cut after about 150 lines. A change of
  100+ files, or one 46-file slice, ended in `BLOCKED` with "output truncated".
- Split the change into slices of at most 10 files, grouped by layer (backend module, backend
  shared, backend tests and migrations, frontend features, docs and skills).
  Give a gpt-6-luna CODE reviewer at most two files per slice (L444).
  Keep each source, its tests, and the lock or constraint file it depends on in one slice (L427).
- Tell a `cli` reviewer: open one file per command, at most 150 lines per command. An Orca
  reviewer may read several files (L286). Finish the slice files before the context files. A
  truncated read does not count as read.
- When a slice ends `BLOCKED` on a partial read, re-run it as two halves; do not re-run it whole (L101).
- Run the slices in parallel. Each slice gets its own output file and its own record section.
- Give a CODE reviewer the list of files to open. Say that truncated output is no reason to stop (L101).
  Split a review diff over 900 lines into chunk files of at most 140 lines; list each chunk file (L513).
  Give the read order too: the earlier dispositions, the diff, each changed file, then the callers.
- An import that ends in `.js` names a `.ts` file on disk. Write the `.ts` path in the prompt (L101).

## The prompt names only files that exist (L003)

- A reviewer that must read a file that does not exist answers `BLOCKED`. Examples: a deleted
  file in the slice list, or a review record that is not written yet.
- List deleted files separately ("check in the diff only"). Write the record of round N before
  round N+1 starts, and name only records that exist.
- A prompt that asks the reviewer to confirm a failing run before a fix also names the file with that run (L003).
- Give each input as a commit-pinned path or a copy in `/tmp/<topic>/` (L099). A branch switch in the
  worktree then hides nothing: `git show <sha>:<path> > /tmp/<topic>/<copy>`.
- Cite a dependency file in a review prompt by its real `node_modules/.bun/` path; Bun keeps no root copy (L258).
  Find it with `find node_modules/.bun -path '*<pkg>*' -name <file>`.

## A BLOCKED reply is not an approval (L004)

- `BLOCKED` with zero findings means "I could not read it", not "I found nothing". Record it,
  fix the cause on the author side (slice size, prompt length, missing file), and run again.
- Only `APPROVED` with every slice file in Coverage closes a slice.

## A rule change must reach every place that cites the rule (L005)

- Four review rounds each found one more place without the S01 "authenticated-only"
  exception. The places were the rule table, the frontend rule, a checklist, the test template, and T02.
- Before you change a rule, grep its id and its key phrase across `.agents/`, `AGENTS.md`,
  `docs/conventions/`, and `docs/testing/`. Change every hit in one commit.

## Approvals bind to a commit (L006)

- An approval covers the commit it names (`.agents/prompt-review.md` rule 4). After a fix, the
  slice that holds the changed files needs a new round. The other slices keep their approval
  when their files did not change.
- Write a table at the end of the last record: slice, round, reviewed commit, later changes.

## The reviewer process ends (L016)

- Give every `codex exec` a closed stdin: its prompt file (`- < "$SPEC"`, reviewer row of
  `orchestrator/references/transports.md` §2) or `</dev/null`. An open stdin waits (L499).
  Read its output file within two minutes of the start (L499).
- Wait for the output file with one background `until` loop (L011), never with chained `sleep`.
- Redirect every reviewer run to its output file before you record the verdict (L194).
- Give a review slice only the plan sections it needs. Give an Orca CODE reviewer ADR sections and rule rows by grep, never whole skill files (L403). When a slice answers BLOCKED because it could not read every file, split it and shorten its reading list (L117).
- When an Orca reviewer reports an unfinished audit, send a follow-up to the same dispatch first; it keeps the files it read (L504).
