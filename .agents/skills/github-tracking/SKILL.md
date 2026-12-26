---
name: github-tracking
description: 'Mirror a job onto GitHub with the skill script, never the gh CLI: milestone, issues per phase and track, task ticks, hand-off comments, closing, and branch cleanup. Use after a yes to tracking, at a hand-off or task commit; "buat issue", "tutup issue".'
---

# GitHub Tracking

GitHub is the work board. The plan in `docs/plans/`, `docs/prd/README.md`, and `bun run
team:queue` stay the source of truth. This skill mirrors the job onto GitHub and keeps the two
in step at fixed moments. It never adds a task or a decision that the plan does not have.

**Gate:**
- Standard and Full: the user answered `yes` to `GitHub tracking` in `start-feature` step 4. The
  milestone and the phase issues exist from step 4. Track issues wait for the plan approval.
- Fast and Bug: the user answered `ya` at the Plan stop. Otherwise create nothing.
- On `no` or `tidak`, every step below is skipped and nothing else changes.

**PRD first.** Each hand-off commits the PRD row first, then updates GitHub. A failed GitHub
step is reported. The PRD row stays as committed.

## Script

```bash
bun .agents/skills/github-tracking/scripts/gh.ts <group> <action> [--option value]
```

Token: `GH_TOKEN`, else the git credential helper. Repo: the `origin` remote. Run from the
repo root. `help` (or no arguments) prints the command list.
Tests: `bun test ./.agents/skills/github-tracking/scripts/`. They need no `node_modules`.
Root `bun run test:scripts` runs them too: it covers `scripts/__tests__` and `./.agents/skills`.
`create` commands print one value (a
number or a URL), so the caller can store it in the plan; the read commands print a few lines. Needs network access to
`api.github.com` and keychain access for the credential helper; in a sandboxed session, allow
both first.

Commands that change shared state (`milestone create`/`close`, `issue create`/`close`,
`issue assign`, `issue comment`, `branch restore`, `setting auto-delete`, `pr create`) stay
behind a permission prompt. Expect one prompt per issue and per comment. Only `labels ensure`,
`issue tick`, `pr checks`, and `pr view` are safe to pre-approve.

## Moments

| Moment | Skill that calls it | Action |
|---|---|---|
| Job start (Standard, Full) | `start-feature` step 4 | `labels ensure`; `milestone create` (title = branch short name); one `issue create` per position that is not `n/a`, title `<topic> — <POS> <phase>`, from `templates/issue-phase.md`, with `--assignees` the holder logins of that position and labels `position:<POS>` and `job:<type>`. Body files go outside the repo. Keep the numbers for the next phase: the SA hand-off note holds them until `feature-plan` writes the `## GitHub` block |
| Plan stop (Fast, Bug) | `feature-plan` Plan mini step 6 | On `ya` only: `labels ensure`; one `issue create` without `--milestone`, from `templates/issue-track.md`, labels `job:<type>`, `--assignees` the plan mini author (a second track adds its holder). Write the body file outside the repo. Record `GitHub tracking: ya (issue #<n>)` in the plan mini |
| Plan approved | `feature-plan` step 9 | On the first run, copy the milestone number from the SA hand-off note into the plan's `## GitHub` block. On a resume, reuse the number that the block holds. One `issue create` per track from `templates/issue-track.md`, with `--milestone <n>` from that block and `--assignees` the track holder. Write each body file outside the repo. Write the numbers into the plan's `## GitHub` block, with the milestone and the phase issues. Reuse every number that the block already holds. Create only the issues that have no number yet (§Rules) |
| Task committed | `feature-execute` step 3.9, `bug-fix` §5 | `issue tick --number <track issue> --task <T#>`. A two-track plan mini shares one issue, and `issue tick` rewrites the whole body. There the plan mini author runs every tick, gates included, one at a time. Each track reports its task id after the commit |
| Hand-off | the skill that ends a position phase (`feature-discovery` step 7, `feature-design`, `feature-plan` step 10, `feature-execute` hand-off) | After the PRD commit: `issue close` for the phase issue of the position that ends. Then `issue comment` on the phase issue of the next position, with the next holder's `@<login>` from `docs/team.md` → Positions (`templates/issue-phase.md` → Hand-off comment). The `ARC` issue closes at the records hand-off to `QA` |
| Gates closed | `branch-finish` step 2 | Follow `branch-finish` §2 → the gate tick steps: one `issue tick` per gate box, G1 then G2. A gate written as `n/a` has no box (`templates/issue-track.md`). A two-track plan mini: the author runs every tick; G1 after every applicable security check passed. Bug: G2 from the `bug-fix` §7 review file or the user decision |
| PR opened | `branch-finish` step 5 | PR body gets `Closes #<issue>` per track issue it completes. Add `Milestone: #<n>` only when the job has a milestone; a Fast or Bug job has none. Split mode track PR: `--base <feature branch>` |
| PR merged | `branch-finish` step 6 | `issue close` for any track or phase issue still open (`QA` closes its phase issue at the sign-off); `milestone close` only when the plan records a milestone and every issue is closed |
| Branch cleanup | `branch-finish` §6. Auto-delete on: ask before the §5 push. Off (`POLICY.md`): the agent keeps the remote branch; the user decides on GitHub (§6 → Setting off) | see below |

A Standard-tier plan has one track: one track issue. A Fast or Bug job has no milestone and no
phase issue. The plan mini and the bug report stay the record.

## Issue content

Two kinds of issue exist. A phase issue is the hand-off board of one position (title
`<topic> — <POS> <phase>`, labels `position:<POS>` and `job:<type>`). Its body comes from
`templates/issue-phase.md` and has no task list. A track issue holds the task checklist: title
`<plan topic> — <track>`, labels `track:<track>` and `job:<job type>`. Its body comes from
`templates/issue-track.md`. The body holds the plan link and the module docs link. It holds one
checkbox per task (`- [ ] T4 service — apps/api/internal/modules/<m>/service.go`)
with the `Verification` of the task. It names the owner from the plan's ownership table. Only the
checklist changes later.

## Plan section

`feature-plan` adds this block after `## Execution Context` when tracking is on:

```markdown
## GitHub

- Milestone: #<n>
- Phase issues: SA #<n>, ARC #<n>, BE #<n>, FE #<n>, QA #<n>
- Issues: contract #<n>, be #<n>, fe #<n>, docs #<n>
- Branch cleanup: <auto-delete | ask after merge> (repo setting, `POLICY.md`); a `keep` choice is a ledger `cleanup` row
```

## Branch cleanup

`POLICY.md` → Repository settings records `delete_branch_on_merge`. If the setting changes, update
`POLICY.md` first. When it is on, at
`branch-finish` step 6, before the user merges, ask once. Never ask it for a head `main` or `staging`:

```text
Branch cleanup setelah merge? 1 = hapus otomatis (default repo), 2 = simpan branch
```

When it is off, skip this question. `branch-finish` §6 → Setting off applies after the merge.

- `1`: nothing to do.
- `2`: record `keep` as a `cleanup` row in the plan's ledger (a new ledger row keeps the approval
  valid; `POLICY.md` → Manual merge rule, item 3). After the merge, restore the branch only when
  `branch-finish` §6 step 2 shows that it is gone:
  `branch restore --name <branch> --sha <head sha>`. The restore recreates the ref at the same commit.
- To change the repo default for every future merge: `setting auto-delete --value off`. Then
  `branch-finish` §6 → Setting off applies after each merge. Only on the user's explicit request;
  record the change in `POLICY.md`.

## Rules

- The script prints what it created. Write each number into the plan's `## GitHub` block as
  soon as it prints, so a run that fails halfway leaves no orphan: the next run creates only
  what the block does not have yet. Commit the block with the plan approval.
- A tick, close, or restore that fails (network, missing checkbox) is reported, never
  retried silently, and never blocks the task commit. The plan ledger is still the evidence.
- Close each issue with its own `issue close` call; never close a number range. `gh.ts` has
  no issue-read command. Before each close, take the issue's milestone and title from its number
  in the plan's `## GitHub` block (L426).
- Never create a track issue before the plan is approved: the task list is not final before
  that. A phase issue has no task list, so `start-feature` step 4 creates it.
- A hand-off comment names a real login with `@`. It never names a placeholder or `n/a`.
- Never edit issue text by hand to add scope. Change the plan, then update the issue body.
