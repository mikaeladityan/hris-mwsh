# CI Workflow

`.github/workflows/sop-gate.yml` (workflow name `SOP Gate`) is the only CI workflow. It runs on
every push to `main` or `staging` and on every ready pull request into them (branch model:
`docs/ai-development-flow.md` §2.0.1). A path filter decides which
heavy jobs a pull request needs. One aggregate job, `ci-ok`, is the check to read before a
merge. This file describes the workflow as it is; change the workflow first, then this file.

CI runs the same gates as `backend-verify` and `frontend-verify`. Local development uses host
services. The GitHub runner uses service containers, because it has no host services.

## Rules

- The Bun version comes from root `package.json` → `packageManager`
  (`oven-sh/setup-bun` with `bun-version-file`). Every Bun job installs with
  `bun install --frozen-lockfile`. The Go version comes from `apps/api/go.mod`
  (`actions/setup-go` with `go-version-file`).
- Tests use a real Postgres and a real Redis. Never skip them in CI.
- A local check reads a policy file at the same revision as the CI check of the same PR (`policyRef`, L349).
- Before you route CI jobs to a runner, compare their peak memory with its RAM. Cap the runner memory (L385).
- A draft PR runs no job. Mark the PR ready for review to start the run (`ready_for_review`).
- A push to `main` or `staging` runs every job, so every commit on them is fully checked.
- On a pull request, `changes` runs `scripts/ci-changes.ts` on `git diff <base>...<head>` and
  starts only the heavy jobs that the change needs (§Path filter). `workflow`,
  `positions`, `SECURITY QUALITY`, and `ci-ok` run on every ready PR.
- Concurrency: one group per PR (or ref) and draft state. A new run cancels the running run of its
  group; a draft run never cancels a ready run (L283). A push to `main` or `staging` is never cancelled.
- `ci-ok` must be green on the PR head before a merge. It fails when a needed job failed, was
  cancelled, or was skipped although the filter said it was needed. GitHub does not require it on
  this repository; `POLICY.md` → Manual merge rule does.
- The repo uses no Git hooks (`docs/ai-development-flow.md` §8.2). CI and `branch-finish` run
  the checks that hooks used to run.

## Path filter

`scripts/ci-changes.ts` owns the rules; `scripts/__tests__/ci-changes.test.ts` tests them. Every
rule is a denylist: a path runs a job unless the table names it as docs or as the other app
only. A new path anywhere else runs the jobs, so no change skips CI by mistake.

| Changed path | `sop-gate` | `backend-integration` | `frontend-ui` | `backend-migration` |
|---|---|---|---|---|
| `.github/workflows/**`, root `package.json`, `bun.lock`, `tsconfig.base.json`, `turbo.json`, `packages/shared/**`, `scripts/ci-changes.ts` (fail-safe) | run | run | run | run |
| `docs/**/*.md`, `.agents/**`, `.claude/**`, `.gemini/**`, root `*.md` | skip | skip | skip | skip |
| `apps/web/**` | run | skip | run | skip |
| `apps/api/**` | run | run | skip | run |
| Any other path (for example `packages/contract/**`, `scripts/**`, or a new root config) | run | run | run | skip |

Only Markdown under `docs/` is exempt: code and tests read other `docs/` files, so they fall to
"Any other path". Markdown under `apps/` or
`packages/` follows its app row. `scripts/ci-changes.ts` lists files with `--no-renames -z`. A
rename counts both the old and the new path. A path with special characters stays unquoted.

Every `apps/api/**` change runs `backend-migration`, because the migrations, the `sqlc` queries,
and the service code change together.

The workflow listens to `edited`, so a retarget from a feature branch to `staging` starts a run.
An `edited` run is a full run: no job reads the event action, and `ci-ok` checks the real
results. A title or body edit therefore runs the gate again. That costs minutes but skips no
check. Never add an `if:` that skips jobs or `ci-ok` on `edited`: a skipped `ci-ok` can read as
passed while it cancels the real run (`cancel-in-progress`). Every action is
pinned to a full commit SHA, with its tag in a comment. A container image that a step starts
with `docker run` is pinned by version and digest (`redis:7.4.12@sha256:…`).

Docs, skills, and agent config still get the `workflow` job: `check:workflow` and the skill
script tests (`test:scripts` covers `.agents/skills`). `SECURITY QUALITY` runs for every PR.

Pass the git author and committer env to every git call in a script test. Hosted runners have no `user.email` (L424).

To add a job:

1. Give the job `needs: changes` and an `if:` on a new output of `scripts/ci-changes.ts`.
2. Add the output and its test cases.
3. Add the job to `ci-ok` → `needs` and to its `passed_or_not_needed` lines.
4. Update the table above.

## Jobs

| Job (check name) | Services | Steps | Local equivalent |
|---|---|---|---|
| `changes` | none | `bun scripts/ci-changes.ts` with `CI_BASE_SHA` (PR base) and `CI_HEAD_SHA`; writes `gate`, `api`, `web`, `migration` | `GITHUB_EVENT_NAME=pull_request CI_BASE_SHA=$(git merge-base "$(bun scripts/base-branch.ts)" HEAD) bun scripts/ci-changes.ts` |
| `workflow` | none | `bun run check:workflow` → `bun run test:scripts` → `bun run typecheck:scripts` | the same three commands |
| `positions` (PR only) | none | Checks out the PR **base** (full history), fetches `refs/pull/<n>/head` as data, runs the base `scripts/check-positions.ts --base --head --head-ref --pr-author` with a read-only `GITHUB_TOKEN`. The checker reads the pusher of the head SHA from the GitHub activity API, never `github.actor`. Installs nothing from the PR. Skips once with a note when the base has no checker (`docs/team.md` → Position guard). Then runs the base `scripts/check-protected-branch.ts --branch <head ref> --base <base ref>`: only `staging` and `hotfix/*` target `main`, a `hotfix/*` never targets `staging`, and the head needs a job-type prefix (flow §2.0.1). It skips with a note when the base has no `validatePrBase` | `bun run check:positions -- --base "$(git merge-base "$(bun scripts/base-branch.ts)" HEAD)" --head HEAD` (advisory, by commit email); `bun scripts/check-protected-branch.ts --branch <branch> --base <pr-base>` |
| `sop-gate` (if `gate`) | none | Setup Bun and Go → `bun install` → `bunx turbo run gate --concurrency=1` (`NODE_OPTIONS=--max-old-space-size=6144`; parallel gates exceed the hosted runner memory, L425) → `bun run vulncheck` in `apps/api` (`govulncheck`) → `bun scripts/check-parity.ts --strict` (spec ↔ Go ↔ web) → `verify-greps.ts --base <PR base or push before>` (frontend canonical greps 6a–6i on added lines only) | `bunx turbo run gate` per package: API vet + gofmt + golangci-lint + `sqlc diff` + archtest; contract lint + bundle + generate + diff; web conventions + arch + typecheck + `test:logic`; shared conventions + typecheck + tests; `bun run --cwd apps/api vulncheck`; `bun .agents/skills/frontend-verify/scripts/verify-greps.ts` (default base: the PR base, flow §2.0.1) |
| `SECURITY QUALITY` (`security-quality`) | none | `bun run check:security` with `GITHUB_BASE_SHA` and `GITHUB_SHA`: changed-file scans of the Go code and the spec (BSEC001–BSEC004), plus the security evidence file check (`docs/ai-development-flow.md` §7) | `bun run check:security` |
| `backend-integration` (if `api`) | `postgres:16` (`hris_test`, user `hris`, trust auth). Redis is not a service: a step runs `docker run -d -p 6379:6379 redis:7.4.12@sha256:… redis-server --databases 64` and waits for `redis-cli ping` (30 seconds at most), because a service container cannot pass a server command | `go run ./cmd/migrate` (migrate the `hris_test` template) → `go test -race -count=1 -timeout 30m ./...`, both in `apps/api`, with `NODE_ENV=test`, `REDIS_DB: "1"`, and a CI-only `PASETO_LOCAL_KEY`. `dbtest` clones the template per test package; a package uses Redis index `REDIS_DB` + its slot. Set `REDIS_DB` in the job env: `dbtest.Redis` fails without a value of 1 or more (L431) | `bun run --cwd apps/api test:setup && bun run --cwd apps/api test` |
| `frontend-ui` (if `web`) | none | `bun run test:ui` in `apps/web` | `bun run --cwd apps/web test:ui` |
| `backend-migration` (if `migration`) | `postgres:16` on port 55439 (`hris_ci_test`) | `go run ./cmd/migrate up` → `go run ./cmd/migrate status` in `apps/api` (goose files, then the River tables) | `bun run --cwd apps/api migrate` on a disposable `_test` database |

What CI does not run:

- `bun run --cwd apps/web build` (the Vite build) and `bun run --cwd apps/api build`.
- `bun run check:audit` (`bun audit` with the recorded ignores). Run it locally when dependencies change (`chore` job, flow §2.0).
- Any browser or E2E test.

## After a workflow change

- Keep the check name `ci-ok` stable. `POLICY.md` → Manual merge rule names it.
- Add every new job to `ci-ok` (§Path filter → To add a job). A job outside `ci-ok` is not
  checked before a merge.
- Record a new or renamed job in this file and in `POLICY.md` in the same change.
- Check the action versions when you change the file. Current: `actions/checkout@v5`,
  `oven-sh/setup-bun@v2`, `actions/cache@v5`. A new `oven-sh/setup-bun` step also raises the count in `scripts/__tests__/check-bun-version.test.ts`.
- `branch-finish` reads the result with `gh pr checks <number>`.
- Make `ci-ok` a required check on `main` and `staging` only on the user's decision
  (`POLICY.md` → Manual merge rule). Until then, check `ci-ok` before every merge.
