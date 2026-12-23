# Cross-Agent Review Prompt

Use this template to have an agent from a different model family (Codex CLI, Claude Code, or
AGY CLI; never OpenCode) review work that another agent produced. The goal is an independent
reviewer whose blind spots differ from the author's. It adds to the repository review skills and
gates; it never replaces them.

## When to use

| Stage | Author | Reviewer | Target |
|---|---|---|---|
| Design review | Agent A | Agent B, new session | Module docs at a commit, before the user approves them |
| Plan review | Agent A | Agent B, new session | Module docs + plan, before the start bundle (flow §5) |
| Code review | Builder agent | The other agent, new session | `git diff <base>..HEAD` after the security gate passes, before the branch is finished. This review is the code review gate (flow §7) |
| Workflow docs | Agent A | Agent B, new session | A `docs` job that touches skills, agent docs, the flow, `docs/team.md`, `POLICY.md`, `.claude/`, `.gemini/`, or `scripts/` (flow §2.0), or a `chore` job that touches `.claude/`, `.gemini/`, `scripts/`, or `.github/workflows/`: the diff `<base>..<head>`, scripts included, and its plan mini when one exists; stage DESIGN, no module docs |
| QA final review (team mode) | `QA` position, with an agent of another model family under it | The integrated branch after the CODE branch loop is `APPROVED` | The self-review ledger rows, the review files, the QA report in `docs/qa/`, and the diff `<base>..HEAD` (§Team mode) |

## When the review starts

Send a review only when its target is complete (`orchestrator/references/review-loop.md`
step 1). DESIGN: every module doc file. PLAN: the whole plan. CODE: the settled track after its
security gate, or the merged branch. Never send a partial doc, one task, or one layer.

- Fix every accepted finding of a round before you send the next round.
- Send one round per batch of fixes, never one round per finding.
- Round 2 and later send only the delta since the last reviewed SHA, plus the previous review
  file (`review-loop.md` step 2).
- The loop ends at the first `APPROVED`.

## Ask the reviewer first

Before the first round of every review, ask the user three questions in one message (L020). Do
not pick the reviewer silently, and do not reuse the choice of an earlier review.

1. CLI: Codex CLI, Claude Code, or AGY CLI.
2. Model: it must be of another family than the author (rule 0,
   `orchestrator/references/roster.md` §4).
3. Effort: for example `low`, `medium`, or `high`. Codex takes
   `-c model_reasoning_effort=<level>`, AGY takes `--effort <level>`
   (`orchestrator/references/transports.md` §2).

Give a recommended option with its reason (rule 7 for effort); the user decides. A roster
answer of the same run (`start-feature` step 4, `orchestrator` O0) is the answer when it names
the CLI, the model, and the effort. Ask for each missing part before the reviewer starts. Later
rounds of the same review keep the answer. Ask again when the user wants another reviewer.
Record the answer in the review file.

Rules:

0. "Different model family" is decided by the model, not the CLI. AGY and OpenCode can run
   Claude and GPT models (`orchestrator/references/roster.md` §4).
1. The builder never reviews its own code. If the coordinator later edits code, the other
   agent reviews those edits too.
2. The reviewer is read-only. Start it that way, not only by instruction. Use the reviewer rows
   of `orchestrator/references/transports.md` §2 literally; they also apply outside a pipeline:
   - Codex CLI: `codex exec -s read-only`.
   - Claude Code: only the `Read`, `Grep`, and `Glob` tools; no Bash, not even `git`
     (`git diff`, `git log`, and `git show` accept `--output=<file>` and can write files).
   - AGY CLI: `--mode plan --sandbox` (L070). Open the spec with a no-shell rule: file-view tools and absolute paths only (L068).
   - OpenCode: never a reviewer (its plan agent still wrote a file in the probe).
   At the CODE stage, and for a workflow-docs review, the author writes the diff to
   `/tmp/<topic>/review-<sha>.diff` and passes that path. The reviewer reads the file and does
   not run `git` (`cli` transport; an Orca reviewer may run read-only `git`, L286).
3. Code review always uses a new session. Design and plan review may resume the same reviewer
   session across rounds.
4. Bind each review to a commit. A review covers only the commit it names. A later change to
   the module docs, the plan, or the code makes it invalid. A later commit keeps it valid when it
   only adds review records, only adds or edits the QA report in `docs/qa/`, or only adds rows
   to the plan's ledger table. A merge from the PR base (`staging` or `main`, flow §2.0.1) that
   leaves the PR diff unchanged also keeps it valid (`POLICY.md` → Manual merge rule, item 3).
5. Stop after the review cap per stage: Full 5, Standard and hotfix 2 in total (flow §7). If findings remain, report them to the user instead of
   forcing agreement. One scope-limited round on the fix diff may close the loop
   (`orchestrator/references/review-loop.md` step 7).
6. Never run two agents that write in the same working tree. Run them in turns, or use
   separate `git worktree` checkouts.
7. The reviewer reports every finding it sees in one reply, not only the first or the most
   severe. Propose effort `high` for the DESIGN and PLAN reviewers (rule 9). In the 2026-10-20 flow trial, a
   PLAN reviewer at effort `medium` found one new medium finding per round for 6 rounds.
8. Build the prompt from the review lessons (`lessons-learned/references/review-lessons.md`):
   - Split the change into slices of at most 10 files.
   - Name only the two or three reference files that the slice needs.
   - Name every source file that a reviewed claim must match. For a docs review, these are the
     code, config, and migrations that the document describes.
   - Slice by diff lines, at most 400 per slice. Paste the excerpt into the prompt between `BEGIN EXCERPT`
     and `END EXCERPT`, with the exact line count. Do not fold it. Never tell the reviewer to read
     the excerpt in ranges with `sed` (L597). Say that a chunk may start or end in the middle of a file on
     purpose, and that `BLOCKED` is not allowed for reading. Run 8 to 10 slices in parallel.
   - A file the reviewer must open itself: one file per command, 150 lines at a time (`cli` reviewers; an Orca reviewer: L286).
   - List deleted files apart from the files to open.
   - Name only records and diffs that exist at the reviewed commit.
   - Quote a gitignored file into `/tmp/<topic>/`. A fresh review worktree lacks it (L303).
   - Treat a `BLOCKED` reply as unread. Fix the cause on the author side and run the slice again.
   - Bind each approval to its commit. A later change to its files needs a new round.
   - Build each prompt from a quoted heredoc template (`<<'EOF'`), then fill in the SHA. Never
     derive a prompt with `sed` from the prompt of the last round.
   - After every round, note the candidate lessons in the review record. Write the lesson of
     an accepted finding in the commit of its fix, once the cause is confirmed (L032). The
     close-out of the job only checks that each incident has one (`lessons-learned` → Close-out).
9. Never launch a reviewer on your own choice. Ask first (§Ask the reviewer first, L020).

## Prompt

Replace the bracketed values. Send it to the reviewing agent.

```text
You are an independent reviewer. Do not change, create, or delete any file. Do not run any
command that writes to the repository.

Review stage: [DESIGN | PLAN | CODE]
Reviewed commit: [commit SHA]
Author or builder: [Claude Code | Codex CLI | OpenCode | AGY CLI]

Target:
- Module docs: [docs/modules/<module>/, or "-" for a Standard-tier change or a Bug]
- Plan: [path (a plan mini for Fast and Bug); "-" at the DESIGN stage, except a workflow-docs
  review, which names its plan mini when one exists]
- Bug report (Bug tier only): [the `bug-fix` §8 report: symptom, repro, root cause, the failing
  test, and the `Security:` section; "-" otherwise]
- Diff (CODE, or DESIGN for a workflow-docs review): [path of the saved
  `git diff [base SHA]..[commit SHA]` output, for example /tmp/<topic>/review-<sha>.diff]
- Round: [1–5]; earlier findings and their dispositions: [path or "-"]
- Delta (round 2 and later): [path of the saved `git diff [last reviewed SHA]..[commit SHA]`, or "-"]

Round 2 and later: review the delta only. Check that each accepted finding of the previous
round is fixed and that the delta adds no defect. Do not re-read the whole target. Report a new
finding outside the delta only at high severity, and mark it `outside delta`.

Required:
1. Read `AGENTS.md`, `CLAUDE.md`, and `docs/product-context.md`.
2. Read the module docs. At the PLAN and CODE stages, read the full plan too (the DESIGN stage
   has no plan; do not answer BLOCKED for that reason). A workflow-docs DESIGN review reads its
   plan mini when the Plan field names one. A Fast or Bug plan is a plan mini
   (`feature-plan/templates/plan-mini.md`). A Bug-tier CODE review reads the plan mini and the
   bug report, and checks that the failing test reproduces the symptom, the
   fix is at the root cause, and the `Security:` section covers the diff. Then read the relevant code. At the CODE
   stage, open every changed or new file, including tests.
3. Apply the rule catalogs for the layers that the change touches:
   - Backend (`apps/api`, `packages/contract`): `.agents/skills/backend-dev-flow/references/rules.md`
     and the files it points to.
   - Frontend (`apps/web`): `.agents/skills/frontend-dev-flow/references/rules.md` and the
     files it points to.
   - UI (`apps/web/src/**/*.tsx`, `styles.css`): `docs/DESIGN.md` (`DS-xxx`).
   - Tests: `docs/conventions/testing-policy.md`.
   Use the checklists of `backend-code-review`, `backend-security-review`, `backend-auth`,
   `frontend-code-review`, `frontend-security-review`, and `frontend-auth` for the layers
   touched. Check the `SOP decisions` table in the module README against the catalogs.
4. DESIGN and PLAN: check `## Codebase findings` (Full: the module README; Standard: the design
   note in the plan; format in `docs/conventions/discovery.md` §5). Each claim has `path:line` or
   a source. Flag a design that rebuilds a primitive the findings list as reusable, or that
   misses a caller the findings list as affected.
   DESIGN: look for unclear goals, requirements that can be read two ways, unclear scope
   limits, decisions that conflict between module doc files, missing statuses, acceptance
   criteria that cannot be tested, invented domain terms, and SOP decisions that are missing
   or wrong. With screens (`ui.md`), also flag these items:
   - An endpoint in `api.md` that no screen, job, or integration consumes (the Consumer rule,
     `module-documentation`).
   - A screen field or data name with no source in `data.md` or `api.md`.
   - An empty cell in the permission matrix.
   - A new or changed acceptance criterion (`ACn`) without a screen, or without `-` for a
     non-UI criterion.
   DESIGN for a workflow-docs review (no module docs): look for contradictions between files,
   references to a section, skill, file, or field that does not exist, steps that need an input
   nothing produces, loops with no exit, and commands the agent permissions would block.
   PLAN: look for gaps against the module docs, missing ownership or two tracks owning one
   file, an unclear API contract between backend and
   frontend, steps that cannot be verified, wrong dependency order (the frontend before the
   backend contract), tasks without `REQUIRED SKILL` or `Verification`, edge cases and
   security risks that are not handled, and SOP violations.
   CODE: look for bugs, regressions, violations of the module docs, the plan, or the rules, security
   and authorization gaps (a route without `RequirePerm`, a missing activity log on a mutation, IDOR),
   contract drift (a local frontend copy of an `@hris/shared` schema, a backend wire schema that
   is not re-exported from `@hris/shared`, broken enum parity), tests that
   only confirm the implementation, missing 401/403 tests, and changed files without tests.
   Always check the three integrity classes, with a scenario for each finding:
   - Idempotency (S11, T08, FS10): a stock, money, or document POST without `idempotency_key`,
     a replay that repeats the effect, a form without one key per dialog open.
   - Race conditions (D12–D14, T07): a check-then-act outside one transaction or one
     conditional write, a state change without a database constraint, no parallel test.
   - N+1 (D09, T09, FD06, FQ07): a query or an API call inside a loop or per row; a frontend
     service without the exact call assertion; a backend list without a recorded N+1 review.
   Then check every row of `.agents/skills/backend-dev-flow/references/rules/owasp.md`
   (OWASP Top 10:2025 and API Top 10:2023). In Coverage, copy its report block and fill every
   line: found (as findings), not found (what you checked), or n/a (why).
5. Every finding needs concrete evidence: `path:line`, a quote, or a scenario
   (input → result). Do not invent findings. Zero findings is a valid result.
   Report ALL findings in this reply. Do not stop at the first finding, and do not keep a
   finding for a later round. Each extra round costs a review cycle.
6. Do not run tests or gates. The author runs the verification and supplies the evidence.

Reply in exactly this format:

Verdict: APPROVED | REVISE | BLOCKED
Summary: [1–3 sentences]

Findings:
- id: F1
  severity: high | medium | low
  rule: [rule ID, or "-"]
  path: [path:line]
  evidence: [evidence]
  fix: [suggested fix]

Coverage: [files, requirements, and sections that you actually checked]
Limitations: [what you could not check, and why]

Answer APPROVED only when no high or medium finding is open.
Answer BLOCKED when evidence you need is not available.
```

## Team mode

In team mode (`docs/team.md` → Team mode), each position self-reviews its own output before the
hand-off (`docs/team.md` → Review rules). That self-review never replaces a review stage above.

| Stage | Reviewer in team mode |
|---|---|
| DESIGN, PLAN | The doc reviewer agent of another model family |
| CODE track | `BE` and `FE` review each other's track PR. An agent reviewer of another model family reviews under them |
| CODE branch | Started and tracked by `QA`, run by an agent reviewer of another model family |
| QA final review | The `QA` position, with an agent reviewer of another model family under it |

The QA final review uses stage `CODE` in the prompt, with these additions:

- Target: the integrated branch diff `<base>..HEAD`, the QA report in `docs/qa/`, and every
  review file of the branch.
- Check that each position has its `self-review <code>` ledger row at a named commit.
- Check that the QA report has a black box case for every `AC` row and a white box row for
  every `BR` row (`docs/qa/README.md`).
- Save it as `docs/reviews/YYYY-MM-DD-<topic>-qa-final-r<round>.md`.

The QA sign-off is a user stop (the end stop). When the `QA` holder also built a track, the
final review of that track goes to another holder or to the agent reviewer.

## Workflow docs self-check

Before each DESIGN round of a workflow-docs job, run two checks on the diff. Fix every hit first.

1. Sentence length: list each added sentence over 20 words (procedural) or 25 words
   (descriptive). This command is a rough first pass, because it counts per diff line:
   `git diff <base>..HEAD -U0 | grep '^+' | tr -s ' ' | awk -F'[.!?] ' '{for(i=1;i<=NF;i++) if (split($i,w," ")>20) print}'`.
   Read every added sentence yourself and split the long ones.
2. Twin files: for each rule you changed, grep its key phrase in `.agents`, `AGENTS.md`,
   `docs/conventions`, and `docs/ai-development-flow.md`. Every hit must say the same thing.
   One file owns the rule; the others cite it. When a step changes what it produces, grep every
   file that names that step. The old rule text alone is not enough (L350).

## Author response contract

- Save the reviewer's full reply to
  `docs/reviews/YYYY-MM-DD-<topic>-<design|plan|code-<track>|code-branch>-r<round>.md`.
  Put the reviewed commit, the reviewer CLI, the model, and the effort at the top.
- Decide on each finding after you check it against the code: accept it (fix it) or
  reject it (give the evidence-based reason). Write each disposition under its finding in the
  same file.
- Fix behavior test-first (failing test, then the fix). Fix presentation with visual evidence
  (`frontend-testing`). Rerun the affected gates, then ask for the next round with the new
  commit.
- `REVISE`, `BLOCKED`, a failed run, or an empty reply never counts as approval.
- The CODE review is the code review gate; the reviewer applies the `backend-code-review` and
  `frontend-code-review` checklists (flow §7). It does not replace the security gates,
  `backend-verify`, `frontend-verify`, or CI.
