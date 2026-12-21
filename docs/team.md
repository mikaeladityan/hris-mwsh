# Team

This file sets the team mode and the position holders. The workflow reads it; the user changes
it when the team changes. One line decides the flow:

```
Mode: team
```

| Mode | Who | Flow difference |
|---|---|---|
| `solo` | One fullstack developer plus agents. This person holds every position | Default flow in `docs/ai-development-flow.md`. Tracks run in parallel only through agents (`orchestrator`) |
| `team` | Several people. Each person holds one or more positions from the table below, each with agents | §Team mode below: each position owns its phase output, self-reviews it, and hands it off. QA reviews all work last |

Change the mode or a holder in one commit on a `docs/` branch. `start-feature` step 0 reads the
`Mode:` line and the holders and states them. A change here does not change the module docs or
the plans already written.

## Positions

| Code | Position | Holder | Git email | GitHub login |
|---|---|---|---|---|
| `SA` | System Analyst | Mikael, Kujangga, Epheyy | mikaeladityan.99@gmail.com, kujanggumelar@gmail.com, 77563399+kujangga@users.noreply.github.com, 157876986+Epheyy@users.noreply.github.com | mikaeladityan, kujangga, Epheyy |
| `ARC` | System Architect | Mikael, Kujangga | mikaeladityan.99@gmail.com, kujanggumelar@gmail.com, 77563399+kujangga@users.noreply.github.com | mikaeladityan, kujangga |
| `BE` | Backend developer | Mikael, Kujangga | mikaeladityan.99@gmail.com, kujanggumelar@gmail.com, 77563399+kujangga@users.noreply.github.com | mikaeladityan, kujangga |
| `FE` | Frontend developer | Mikael, Kujangga | mikaeladityan.99@gmail.com, kujanggumelar@gmail.com, 77563399+kujangga@users.noreply.github.com | mikaeladityan, kujangga |
| `QA` | QA Security | Mikael, Kujangga, Ragel Listiyono | mikaeladityan.99@gmail.com, kujanggumelar@gmail.com, 77563399+kujangga@users.noreply.github.com, 143491291+ragellistiyono@users.noreply.github.com | mikaeladityan, kujangga, ragellistiyono |

- Kujangga holds every position as a fullstack developer, as Mikael does.
- Mikael is the project lead. Mikael holds every position as `ARC` and fullstack developer.
- Epheyy holds `SA`. Ragel Listiyono holds `QA`.
- Each holder sets `git config user.email` to the registered address. Epheyy and Ragel use their
  GitHub noreply address.
- Mikael opens the integration PR into `staging`. CI checks each unsigned commit against the PR
  author (§Position guard).
- One person can hold several positions, for example `ARC` and `BE`. Write the same name and
  the same email on each row.
- In `team` mode, write the person's name in `Holder`. Write the email of
  `git config user.email` in `Git email`. Write the GitHub account in `GitHub login`.
- Separate multiple names, emails, or logins in a cell with commas. `-` means "not set".
- `Git email` identifies the local session (the agent, `team:whoami`). `GitHub login` is the
  authority in CI (§Position guard). A name in a chat message is not an identity.
- A position that a job does not need is `n/a` in the plan, for example `FE=n/a` for a
  backend-only change.
- Every needed position has a holder before design starts. A missing holder is `PENDING` and
  blocks the job (`start-feature` step 4).
- The repo owner holds every position until other members join. The `ARC` login also guards
  this file in `solo` mode (§Position guard).
- In `solo` mode the one developer holds every position. The plan still records
  `Positions: SA=<name>; ARC=<name>; BE=<name>; FE=<name>; QA=<name>`.

## Team mode

Each position owns one part of the lifecycle. Every position self-reviews its own output before
the hand-off. QA reviews all work last, before the end stop.

```mermaid
sequenceDiagram
    participant SA as SA (System Analyst)
    participant ARC as ARC (System Architect)
    participant BE as BE dev
    participant FE as FE dev
    participant QA as QA Security
    participant U as User
    SA->>SA: feature-discovery, README (BR, AC, abuse cases), ui.md Screen flow + Elements
    SA->>U: Ready stop
    SA-->>ARC: hand-off (Ready passed, self-review SA)
    ARC->>ARC: api.md, data.md, flow.md, ADR, plan
    ARC->>U: start bundle (docs + plan + execution mode)
    ARC->>ARC: contract lock commit (Prisma, @hris/shared, permission keys)
    ARC-->>BE: hand-off SHA (contract or plan commit)
    ARC-->>FE: hand-off SHA (contract or plan commit)
    par
        BE->>BE: service, controller, route, jobs, tests, affected tests + type check
        FE->>FE: services, queries, hooks, routes, forms, tests, affected tests + type check
    end
    BE->>FE: peer CODE review of PR <branch>-be
    FE->>BE: peer CODE review of PR <branch>-fe
    BE-->>ARC: hand-off (track checks green, track PR merged into <branch>)
    FE-->>ARC: hand-off (track checks green, track PR merged into <branch>)
    ARC->>ARC: records: module docs status, PRD row, Postman
    ARC-->>QA: hand-off (records commit)
    QA->>QA: full verify once, CODE branch review, final security review, black box, white box, QA report
    QA->>U: end stop with QA sign-off
    U->>U: merge <branch> to main
```

### Ownership per position

| Position | Owns | Done when | Self-review |
|---|---|---|---|
| `SA` | `feature-discovery`: the problem, the BR and AC rows (Example Mapping). Module `README.md`: purpose, actors, business rules, acceptance criteria, abuse cases. `ui.md` Screen flow and Elements (UI-first) | The Ready stop passed, and the SA hand-off note records the SA self-review (`feature-design` step 6 part A). No plan exists yet, so `ARC` copies it into the plan ledger as the first `self-review SA` row when it writes the plan | Every BR has at least one AC, every AC has a negative or boundary case, every screen element names its data source |
| `ARC` | `api.md`, `data.md`, `flow.md` (states, jobs), ADRs, the plan (`feature-plan`; the plan mini follows §Position boundary → Plan mini author), and the contract lock commit: Prisma schema and migration, `@hris/shared` schemas, DTOs, and enums, permission keys | The start bundle is approved, the `self-review ARC` ledger row exists, and the hand-off SHA exists. With contract tasks in the plan, the hand-off SHA is the contract commit with `bun run --cwd packages/shared gate` green (a contract lock on Full with a frontend track, flow §6.2). Without contract tasks, it is the commit that holds the approved plan | Every endpoint has a consumer, every field has a source, every task names its skill, rule IDs, and Verification |
| `BE` | The `be` track tasks of the plan | Every `be` task has a ledger row, the affected tests and the API type check are green, the `backend-security-review` checklist ran as a self-review, and the track PR is open. The full gate runs once on the final commit (flow §1.8), not per track | `backend-security-review` checklist on the own diff, `self-review BE` ledger row |
| `FE` | The `fe` track tasks of the plan | Every `fe` task has a ledger row, the affected tests and the web type check are green, the `frontend-security-review` checklist ran as a self-review, and the track PR is open. The full gate runs once on the final commit (flow §1.8), not per track | `frontend-security-review` checklist on the own diff, `self-review FE` ledger row |
| `QA` | The final review of all work: the final backend and frontend security review, the CODE review by another model family (QA starts it and tracks it), black box testing, white box testing, and the QA report `docs/qa/<YYYY-MM-DD>-<topic>.md` | The QA report result is PASS, no high or medium finding is open, and the QA sign-off is in the report | Every AC row has a black box case, every BR has a white box row, every finding has a status |

Black box and white box testing are manual. The format is in `docs/qa/README.md`.

### Review rules

1. Every position self-reviews its own output before the hand-off. Record a ledger row
   `self-review <code>`, for example `self-review ARC`. `SA` works before the plan exists: it
   records its self-review in its hand-off note, and `ARC` copies it into the ledger as the
   `self-review SA` row when it writes the plan.
2. CODE review: on Full, BE and FE review each other's track PR. On Standard (one track), the
   peer position runs the one whole-branch CODE review (flow §7). An agent reviewer of another
   model family reviews under them (`.agents/prompt-review.md`). When the peer position is `n/a`, or
   its holder built the track under review, the agent reviewer of another model family is the
   CODE reviewer alone. QA still reviews last.
3. QA reviews last, on the integrated `<branch>`.
4. A builder never reviews its own code. When the QA holder also built a track, the final review
   of that track goes to another holder or to the agent reviewer.

### Onboarding per position

Every new holder starts the same way, then follows the entry of the position.

1. Set the identity: `git config user.email <email>`.
2. Run `bun run team:whoami`. On `posisi belum terdaftar`, send the registration request
   (§Position guard) to `ARC` and wait until the rows are on the base branch (`staging`).
3. Run `bun run team:queue --mine` to see the modules waiting for you.
4. Start the entry of the position:

| Position | Entry | Picks up rows with | Hands off with |
|---|---|---|---|
| `SA` | `start-feature` → `feature-discovery`, then `feature-design` step 6 part A (`ui.md`) | `idea` or `ready`, `Next: SA` | `ready`, `Next: ARC`, and the SA note in the module README `## Ready`, after `ui.md` and the SA self-review |
| `ARC` | `feature-design` (api, data, flow), then `feature-plan`; contract lock, track merges, and records in `feature-execute` | `ready`, `designed`, `planned`, `built`, `Next: ARC` | `designed` (`Next: ARC`, then `USER` at the start bundle) → `planned` → `contract-locked` (`Next: BE, FE`); after the last track merge `built` (after an earlier merge, `Next` keeps the tracks still running); after records `qa` (`Next: QA`) |
| `BE` | `feature-context-load` → `backend-dev-flow` for the `be` tasks | `contract-locked`, `Next` has `BE` | The track PR into `<branch>` and the hand-off message to `ARC`. The track branch never edits the PRD |
| `FE` | `feature-context-load` → `frontend-dev-flow` for the `fe` tasks | `contract-locked`, `Next` has `FE` | The track PR into `<branch>` and the hand-off message to `ARC`. The track branch never edits the PRD |
| `QA` | Full gate once, CODE branch review, `docs/qa/README.md`, then `branch-finish` | `qa`, `Next: QA` | The QA report with `Result: PASS` and the sign-off; `team:queue` then shows the row under `USER` for the merge |

### Position boundary

A position stops when its own work is done: the self-review row exists, and its commit and its
PR or hand-off are made. It never starts the work of another position without the boundary
question below. This section owns five rules: the boundary question, the holder choice, the
parallel `be` and `fe` option, the roster per position, and the plan mini author. Other files cite it.

1. An agent session acts only for the positions of its git email (§Position guard), and only
   when the plan's `Execution Context` records the same holder for them.
2. A task whose `Owner` position this session does not hold is out of scope. Stop and report.
3. A holder with several positions continues only into a position it holds, and only after the
   boundary question. The hand-off order is `SA` → `ARC` → `BE`/`FE` → `ARC` records → `QA`.
4. `BE` after its track PR starts no `fe` task and no QA testing. `FE` after its track PR starts
   no `be` task and no QA testing.
5. The hand-off message names the next position and its holder. The next holder starts its own
   session.

#### Boundary question

Team mode, Standard and Full. At the end of a position phase, the session checks the next
position in the hand-off order. It asks only when this session's holder holds that position.
Solo mode asks nothing. Fast and Bug ask the holder choice at the Plan stop instead.

```text
Tahap <POS> selesai (hand-off SHA <sha>). Anda juga memegang <NEXT>.
1 = Lanjutkan ke scope <NEXT>
2 = Berhenti: commit, push, hand-off ke <holder lain atau sesi lain>
```

When `ARC` hands off both tracks to you as `BE` and `FE`, ask this question. The hand-off SHA is the
contract SHA, or the Fork SHA when the plan has no contract tasks:

```text
Hand-off ARC selesai (<sha>). Anda memegang BE dan FE.
1 = Jalankan be dan fe paralel (worker per track, worktree per track)
2 = Lanjut be saja
3 = Lanjut fe saja
4 = Berhenti: commit, push, hand-off
```

On "stop", or on a hand-off to another holder, the session does these steps in order:

1. Commit the hand-off. The PRD row comes first (§Hand-offs).
2. Push the branch.
3. Write the hand-off on GitHub (`github-tracking` → Moments).
4. End the session.

#### Holder choice

When the next position has several holders and this session's holder is one of them, the agent
asks who takes it. The options name each holder, for example "Kujangga mengambil fe secara
paralel". The chosen holder is named in the hand-off comment. This session then runs only the
tasks of the positions it keeps.

Standard and Full ask the holder choice in the boundary question. Fast and Bug ask it at the
Plan stop, once for each track of the plan mini.

#### Parallel be and fe

A holder of `BE` and `FE` may run both tracks in parallel. Use one worker and one worktree for
each track (`orchestrator`, flow §6.2). The tracks start at these points:

| Tier | Start point |
|---|---|
| Standard, Full with contract tasks | After the contract lock. Without the contract SHA, the agent refuses to start `fe` and names the missing SHA (flow §6.2) |
| Standard, Full without contract tasks | At the hand-off SHA: the approved plan commit (the Fork SHA) |
| Fast, Bug | After the Plan stop. No contract lock exists |

The cross-track `orchestrator` runs only when one holder holds every track of the job. A holder
of one track starts workers for its own tasks only.

#### Plan mini author

| Case (team mode) | Plan mini author | Tracks |
|---|---|---|
| Every touched path belongs to one holder | That holder | One |
| Paths of two holders, no Standard trigger | `ARC` | `be` and `fe` allowed, at most 3 tasks; one executor question for each track |
| Any Standard trigger (contract, schema, permission, cross-module) | Escalate to Standard | – |

`ARC` gives each task of a two-holder plan mini the `Owner` position of its paths. Solo mode
keeps one track for each plan mini (flow §5 → Executor rule).

#### Roster per position

`start-feature` step 4 asks only `Positions` and `GitHub tracking` in team mode. A single-holder
job asks the whole roster at the start. Each holder asks its own fields at the start of its
phase. The holder records them in the plan's `Execution Context`, in the first commit of that phase.

| Who | Asked when | Fields in `Execution Context` |
|---|---|---|
| `start-feature` step 4 | Job start | `Positions`, `GitHub tracking`. Single-holder job: the whole roster |
| `SA` holder | Phase start | `SA executor` (in the SA hand-off note; `ARC` copies it) |
| `ARC` holder | Phase start | `Contract executor`, `Doc reviewer` (DESIGN, PLAN) |
| `BE` holder | Phase start | `be executor`, `be run shape` |
| `FE` holder | Phase start | `fe executor`, `fe run shape` |
| `QA` holder | Phase start | `Code reviewer (branch)`, `QA final reviewer` |

A field stays `PENDING` until its holder answers. A `PENDING` executor blocks its track (flow §5
→ Executor rule). Each holder chooses the run shape of its own phase.

### Position guard

Team mode only. The guard makes the Position boundary hard: the agent refuses, and a script
checks every commit.

**Identity.** At session start the agent runs `bun run team:whoami`. It maps
`git config user.email` to the positions in §Positions. `team:whoami` reads `Mode:` and
§Positions at the policy ref of the job branch. That ref is the PR base: `origin/staging`, or
`origin/main` for `hotfix/*` (`scripts/base-branch.ts`). It fetches the ref, then runs
`git show <ref>:docs/team.md`. It never reads the working tree, so a local edit of this file
unlocks nothing. When the fetch fails in team mode, it reports `<ref> tidak terjangkau`, and the
agent stays read-only. Solo mode at the last fetched ref proceeds with a note.

| `team:whoami` output | The agent does |
|---|---|
| `user.email belum diatur` | Ask the user to run `git config user.email <email>`. Edit nothing until it is set |
| `posisi belum terdaftar — jalankan start-feature` | Ask the position question below. Write the registration request for `ARC`. Stay read-only |
| `memegang: <codes>` | Act only for these positions |
| `<ref> tidak terjangkau`, `salinan terakhir`, or `tidak bisa dibaca` | Say so. Fetch the base ref that `team:whoami` names over HTTPS: `git -c credential.helper= -c credential.helper='!gh auth git-credential' fetch https://github.com/<owner>/<repo>.git <branch>:refs/remotes/origin/<branch>` (L371). Stay read-only until a fetch works |

The position question, as one multi-select choice (Claude Code `AskUserQuestion`):

```text
Email git Anda (<email>) belum terdaftar di docs/team.md. Posisi apa yang Anda pegang di
checkout ini? (boleh lebih dari satu)
SA = System Analyst · ARC = System Architect · BE = Backend · FE = Frontend · QA = QA Security
Tulis juga nama Anda sebagai Holder.
```

The agent does not trust the chat answer, and the new user does not commit their own row:
only `ARC` changes `docs/team.md` (§Path ownership). The agent writes a ready-to-paste
registration request and stays read-only:

```text
Permintaan registrasi posisi untuk ARC (<holder ARC>):
| `<CODE>` | <nama posisi> | <nama> | <git email> | <github login> |
Posisi: <codes>. Mohon commit ke docs/team.md lewat branch docs/.
```

`ARC` commits the rows on a `docs/` branch (reviewer rule of flow §2.0). Before the switch to
`team`, while no `ARC` holder exists, the repo owner does it. The rows count only after they
reach the base branch (`staging`): `check:positions` reads the base revision.

**Refusal.** When the user asks for work that a position they do not hold owns, the agent
refuses. A user instruction does not override this; only a commit to `docs/team.md` that
changes the holders does. There is no "just this once". The agent offers read-only help:
read, explain, and point to the holder. Exact wording:

```text
Permintaan ini adalah pekerjaan posisi <CODE> (<nama posisi>), dipegang oleh <holder>.
Email git Anda (<email>) memegang posisi: <codes>. Di mode team saya tidak boleh mengerjakan
pekerjaan posisi lain. Saya bisa membantu membaca dan menjelaskan, atau serahkan ke <holder>.
Pemegang posisi hanya berubah lewat commit ke docs/team.md.
```

For an email without a position:

```text
Email git Anda (<email>) belum memegang posisi di docs/team.md. Di mode team saya hanya
membaca dan tidak mengubah file apa pun sampai posisi Anda terdaftar.
```

**Machine check.** `bun run check:positions -- --base <sha> --head <sha>` reads the policy
(`Mode:`, §Positions, §Path ownership) from `docs/team.md` at the **base** revision. It never
reads the checkout. A change cannot grant itself a position and pass in the same change. A
base without `docs/team.md` fails closed. A missing, repeated, or unknown `Mode:` line fails
closed. Paths are read with `git -z`, so quoting cannot move a path to another owner. Only
paths of the PR diff (`base...head`) count: a merge from the PR base brings paths that the base
already has.

**Pusher.** The pusher is the login that pushed the head SHA to the PR branch. CI reads it from
the GitHub activity API, so an `edited` or `ready_for_review` run keeps the real pusher. No
push record for the head SHA fails closed, for example a PR from a fork. Team members push
their branches to this repository.

**`docs/team.md` guard, in both modes.** A PR that changes `docs/team.md` passes only when the
PR author and the pusher are a login registered for `ARC` at the base. Nobody else can change a
holder or the mode, also in `solo` mode. Bootstrap: when the base has no `ARC` login and the
base mode is `solo`, the change passes once with a note. In `team` mode a base without an
`ARC` login fails closed. In `solo` mode no other path is checked.

| Run | Identity | Rule |
|---|---|---|
| CI: `--pr-author <login> --head-ref <branch>` | The authenticated PR author login (`github.event.pull_request.user.login`) and the pusher of the head SHA (GitHub activity API) | Every changed path belongs to a position that both logins hold. An unknown login fails. This is the authority |
| CI, integration PR | The PR author holds `QA`. Each commit gets a login through the GitHub API | The final PR from `<branch>` to `staging` holds the work of several positions. Each commit is checked on its own. A merged track PR into `<branch>` gives the login of that PR author. Otherwise a verified signature gives the signer, for example an `ARC` contract commit. Otherwise the PR author and the pusher must own each path of the commit. A merge commit counts only the paths where it differs from the automatic merge of its parents. A clean merge from the PR base adds no path. An evil merge adds its extra paths. A changed path that no commit changed fails. An API error fails closed |
| Local: no `--pr-author` | Each non-merge commit's author email | Advisory. `git commit --author` can set any email, so this run only warns the developer early. `branch-finish` §1 runs it in team mode |

**CI:** the `positions` job of `.github/workflows/sop-gate.yml` runs on every non-draft PR. It
checks out the **base** commit with the full history and fetches the PR head as git objects
only. It runs `check-positions.ts` from the base, so a PR cannot rewrite the checker that checks
it, and it installs nothing from the PR. `ci-ok` fails when `positions` fails. Bootstrap: when
the base has no `scripts/check-positions.ts`, the job prints a note and passes once. The local
run in `branch-finish` §1 warns earlier.

**Residual limit.** The team is trusted (user decision, 2026-11-15). GitHub Free on a private
repository cannot enforce CODEOWNERS required reviews or required checks. The guards are the
agent refusal, the CI check, and `POLICY.md` → Manual merge rule.

- A PR can edit `.github/workflows/**`, so it can also change the `positions` job. `ARC` owns
  those paths. At merge, `ARC` reads every workflow diff. The CI check is a signal, not a lock.
- Anyone with a copy of the repo can commit locally. Only the person who merges stops a change.
- `ARC` contract and records commits on `<branch>` need a verified signature, or a track PR into
  `<branch>`. Otherwise the integration PR fails when `QA` and `ARC` have different holders.
- A track PR counts for its author. A push by another person to that PR's branch is not
  detected. Branch protection per track branch would close it; the team does not use it.
- A verified signed commit counts for its signer on any branch, also when someone else carries
  it into `<branch>`. The content is still the signer's own work.
- While GitHub Actions does not run (for example a billing block), no CI check runs. Then the
  merge rule is the only guard.

### Path ownership

The first matching row wins. `all` means every position may write the path: the plan ledger,
the PRD status, review records, and lessons. A path that no row matches belongs to `ARC`
(scripts, `.agents/`, `.github/`, and root config). `check:positions` reads this table; keep
one glob per row.

| Path | Positions |
|---|---|
| `docs/plans/**` | all |
| `docs/prd/README.md` | all |
| `docs/reviews/**` | all |
| `docs/lessons/**` | all |
| `docs/qa/**` | QA |
| `docs/team.md` | ARC |
| `docs/modules/README.md` | ARC |
| `docs/modules/**/README.md` | SA, ARC |
| `docs/modules/**/ui.md` | SA, ARC |
| `docs/modules/**` | ARC |
| `docs/architecture/**` | ARC |
| `apps/api/prisma/**` | ARC |
| `apps/api/prisma.config.ts` | ARC |
| `packages/shared/**` | ARC |
| `apps/api/docs/postman/**` | ARC |
| `apps/api/src/rpc.ts` | ARC |
| `apps/api/src/test/setup.ts` | ARC |
| `apps/api/**` | BE |
| `apps/web/**` | FE |
| `bun.lock` | ARC, BE, FE |

`ARC` also writes the module `README.md` and `ui.md`, but only their status cells in the records
step. The script cannot see which cell changed; the QA review checks it. `apps/api/src/rpc.ts`
and `apps/api/src/test/setup.ts` are contract and backend data files
(`docs/ai-development-flow.md` §6.3), so they belong to `ARC`.

### Hand-offs

| From | To | Gate |
|---|---|---|
| `SA` | `ARC` | Ready stop passed |
| `ARC` | `BE`, `FE` | Start bundle approved, hand-off SHA (the contract commit, or the plan commit without contract tasks) |
| `BE`, `FE` | `ARC` (records) | Affected tests, type check, and security gate green; on Full also the track peer CODE review `APPROVED`. `ARC` merges the track PR into `<branch>` and writes the `hand-off <track>` ledger row there. After the last track, `ARC` sets the row to `built` in the same commit |
| `ARC` (records) | `QA` | Module docs status, PRD row, and Postman committed on `<branch>`. Then `QA` runs the full gate once (`orchestrator` O7 baseline) and coordinates the CODE branch review, then the QA report. No other position runs the full gate |
| `QA` | User | QA sign-off in the end stop |
| User | `staging`, and the release PR into `main` | The user merges (`POLICY.md` → Manual merge rule; flow §2.0.1) |

Every hand-off sets the next status and the `Next` position of the module row in
`docs/prd/README.md` in the same commit (§Work queue). One position writes a row at a time.
A holder of the next position gets the boundary question first (§Position boundary). After the
PRD commit, the hand-off closes the phase issue and comments on the next phase issue with the
next holder's login (`github-tracking`). A failed GitHub step is reported. The PRD row stays.
Track branches never edit the PRD: `ARC` updates it on `<branch>` when it merges each track.

### Work queue

`docs/prd/README.md` → Features is the queue. Each module row has a `Status` and a `Next`
position (`docs/prd/README.md` → Status values). The next holder runs:

```bash
bun run team:queue --mine            # the work waiting for my positions
bun run team:queue --position ARC    # the work waiting for one position
bun run team:queue                   # every position
```

Each entry shows the module and its status. It also shows the README and `ui.md` links, the
BR and AC counts, and the plan link. Last come the SA Ready note (module README `## Ready`) and
the last hand-off row of the plan ledger that records a commit.

Example: `SA` finished discovery for five modules. Each Ready stop set the row to
`ready` with `Next: ARC`. `ARC` runs `bun run team:queue --position ARC` and sees the five
modules with their README links and BR and AC counts. `ARC` continues with `feature-design` for
them, then `feature-plan`. The same command shows `BE` and `FE` the `contract-locked` modules,
and `QA` the `qa` modules, up to the release.

### Rules that change from `solo`

The repo is a monorepo with shared files (`docs/ai-development-flow.md` §6.3). In team mode
the contract files (§6.3 → Backend data and Contract rows) have one owner: `ARC`. The other
§6.3 files keep the one-writer rule: the plan names the position that writes each one, for
example `BE` for backend wiring and `FE` for frontend wiring. BE and FE start only at the
hand-off SHA. This is the contract-first pattern: the contract is the bottleneck on purpose, so both
tracks build against the same types.

| Topic | `solo` | `team` |
|---|---|---|
| Roster (`start-feature` step 4) | Agents per role | A holder per position; agents under each holder. Step 4 asks `Positions` and `GitHub tracking`; each holder asks its own fields at its phase start (§Position boundary → Roster per position). One executor per track, asked as a choice |
| Discovery and design | One author | `SA` writes discovery, README, and `ui.md` Screen flow and Elements. `ARC` writes `api.md`, `data.md`, `flow.md`, and ADRs |
| Plan | One author | `ARC` writes the plan of Standard and Full. A Fast or Bug plan mini follows §Position boundary → Plan mini author. Every task row names its owner position |
| Contract lock | Backend executor | `ARC` commits it. `BE` and `FE` start at the hand-off SHA. A contract change can break callers in BE- or FE-owned paths. `ARC` lists each one with its type error in the hand-off. The track baseline accepts only those errors, and the first task of the owning track fixes them (flow §6.2 step 4, `feature-execute` §2) |
| Worktrees | One per agent track | `SA` and `ARC` work on `<branch>`. `BE` uses `<branch>-be` and `FE` uses `<branch>-fe`. Both start from the hand-off SHA. That is the contract SHA, or the Fork SHA (the approved plan commit) without a contract lock (§6.2, `orchestrator` O5). `QA` reads the integrated `<branch>` and writes only `docs/qa/`, its review records in `docs/reviews/`, and its rows in the plan ledger |
| Pull requests | One PR per feature | One PR per track into `<branch>`, reviewed by the peer developer; then one PR from `<branch>` to `staging` |
| Code review gate | Another model family | Peer developer, with an agent reviewer of another model family under them. QA final review last |
| QA report | Required on Standard and Full when an endpoint, screen, or form changes. The agent fills white box; the user signs black box | Required on Standard and Full. `QA` fills both parts and signs off |
| Contract change after the lock | Backend executor edits, frontend pauses | `ARC` edits. `FE` rebases on the new SHA, runs the type check, and says so in the track PR |
| GitHub tracking | Optional | Recommended: a milestone and one issue per position phase make the hand-off visible (`github-tracking`) |

Scope is flexible. One plan can cover a full product area with many modules when the design
session produced all module docs at once (`docs/prd/README.md`), or one module at a time. The
contract lock covers every module in the plan before any frontend task starts.
