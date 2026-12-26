# Repository Policy

This policy covers use, contribution, security, and data handling for every workspace, package,
document, automation, and artifact in this repository. Agent workflow details live in
`AGENTS.md` and `docs/ai-development-flow.md`.

## Use

- Use this repository only to develop, test, deploy, and maintain the authorized HRIS system.
- Give access to the repository, environments, databases, Redis, object storage, Google
  service accounts, and other third-party services on a least-privilege basis.
- Do not copy production data, credentials, or secret configuration into issues, pull requests,
  logs, fixtures, screenshots, or documentation.

## Contribution

- Work on a job-type branch (`feature/`, `bugfix/`, `hotfix/`, `refactor/`, `chore/`, `docs/`;
  `docs/ai-development-flow.md` §2.0). Do not push to `main` or `staging` directly. Job branches
  target `staging`; only the `staging` release PR and `hotfix/*` target `main` (flow §2.0.1).
- Use Bun for every dependency and script. The Bun version is pinned in root `package.json`
  (`bun run check:bun`).
- Write commit messages in Conventional Commits (`docs/ai-development-flow.md` §7).
  `branch-finish` checks them with `scripts/check-commit-msg.ts` before the push.
- Keep the layer boundaries in the backend and frontend rule catalogs.
- Add or update tests and docs when behavior, the `@hris/shared` contract, configuration, or the
  workflow changes.
- Merge into `main` or `staging` only through a reviewed pull request, by the manual merge rule below.

## Enforcement layers

The agent permission rules (`.claude/settings.json`, `.gemini/settings.json`) are best-effort
guards on the client. Git accepts bundled short flags and abbreviated long options, so a glob
cannot block every bypass. The repo uses no Git hooks or agent hooks
(`docs/ai-development-flow.md` §8.2). The branch-name, commit-message, and Bun-version checks
are explicit `branch-finish` steps.

### Repository settings

These are the settings of `mikaeladityan/hris-mwsh`, checked 2026-12-26 through the GitHub API.
Change a line here when its setting changes:

- Classic branch protection: off on `main` and `staging`.
- Rulesets: one ruleset, `protect-long-lived-branches` (id 30540719), active on `main` and `staging`.
  Its rules are `deletion` and `non_fast_forward`. It has no bypass actor.
- Effect: GitHub refuses a delete and a non-fast-forward update of `main` and `staging`. GitHub
  does not block a red merge, a direct fast-forward push, or a PR into the wrong base.
- Default branch: `staging`. A new PR targets `staging` by default. Set the base to `main` by hand
  only for the release PR and a `hotfix/*` PR.
- `delete_branch_on_merge`: on. GitHub deletes the head branch of a PR when the PR merges, except
  `main` and `staging` (next line). With
  GitHub tracking, `branch-finish` §6 asks before the push whether to keep the branch.
- The release PR has the head `staging`. GitHub docs say that repository rules can stop the
  automatic deletion. The `deletion` rule above keeps `staging` after a release PR merges.

The manual merge rule below is the binding control.

## Manual merge rule (GitHub Free)

Check every item before you click **Merge** on a pull request into `main` or `staging`:

1. The PR is not a draft, and its base is right for its head (flow §2.0.1):
   `bun scripts/check-protected-branch.ts --branch <head> --base <base>` exits 0. Only `staging`
   (the release PR) and `hotfix/*` target `main`. Every other branch targets `staging`. A release
   PR into `main` also needs QA on the staging server, and a merge commit (never squash). A
   `hotfix/*` PR fixes a production bug, or carries an urgent change with an `Urgent:` line
   (flow §2.0.2). It holds no commit that exists only on `staging`. Its back-merge PR into
   `staging` follows on the same day.
2. The `ci-ok` job of the `SOP Gate` workflow (`.github/workflows/sop-gate.yml`) is green on the
   latest PR head commit, and the PR is not a draft. `ci-ok` passes only when `changes`,
   `workflow`, `positions`, and `SECURITY QUALITY` passed. Each of `sop-gate`, `backend-integration`,
   `frontend-ui`, and `backend-migration` must pass, or be skipped because the path filter did not
   need it (`docs/testing/ci.md` → Path filter). Do not merge on a red, pending, or missing
   `ci-ok`. If `ci-ok` is missing, mark the PR ready for review first. If it is still missing,
   find the cause. Fix the workflow in its own PR.
3. The reviewed change is the change you merge. One of these is true:
   - The PR head is the commit the reviewer approved.
   - Every later commit only adds review records under `docs/reviews/`, only adds or edits the
     QA report under `docs/qa/`, only adds rows to the plan's ledger table, or is a merge from
     the PR base. Check both:
     1. The PR diff without `docs/reviews/`, `docs/qa/`, and the plan is unchanged:
        `git diff origin/<base>...<head> -- . ':!docs/reviews' ':!docs/qa' ':!<plan>'` equals
        `git diff <approved-base>...<approved> -- . ':!docs/reviews' ':!docs/qa' ':!<plan>'`. Compare them
        with `git patch-id --verbatim`: the two IDs must be equal. Never use `--stable` or the
        default mode: they ignore whitespace, so `"a b"` and `"ab"` get the same ID.
     2. The plan changed only by new rows in its `## Ledger` table, the last section:
        - `diff <(git show <approved>:<plan> | sed '/^## Ledger/q') <(git show <head>:<plan> | sed '/^## Ledger/q')`
          prints nothing (the text up to the `## Ledger` heading is unchanged), and
        - `git diff <approved> <head> -- <plan> | grep -E '^[-+]' | grep -vE '^(\+\+\+|---) ' | grep -vE '^\+\|'`
          prints nothing (every changed line is an added table row).
        `<plan>` is the plan path (`docs/plans/YYYY-MM-DD-<topic>.md`). A job without a plan
        skips this check.
     A merge that resolves a conflict or changes code, docs, or a plan text fails this test: send
     the new head to the reviewer (`.agents/prompt-review.md` rule 4). The QA report is written
     after the CODE review is `APPROVED`, so it is exempt here. When QA finds a defect, its fix is
     a new commit that fails this test: it gets a CODE review delta round, then QA checks it again.
   - The job has no reviewer: `chore` or `docs` with reviewer `none` (`docs/ai-development-flow.md`
     §2.0), or a Bug fix with `Review: none (user decision)` in its bug report. The PR body says
     which, and the user approves the PR in the conversation or on GitHub.
4. No high or medium review finding is open. Low findings are listed in the PR as accepted risks.
   A Bug fix uses its plan mini (bug report) and `docs/reviews/` file as the evidence.
   When `docs/qa/README.md` requires a QA report (team mode, Standard and Full), its result is
   PASS and it carries the QA sign-off.
5. Use a merge commit (not squash or rebase), so the reviewed SHAs in `docs/reviews/` stay in
   the target branch. The release PR carries them from `staging` into `main`.

Never push to `main` directly and never force-push `main`, from any machine or the GitHub UI.
If `main` breaks anyway, open a `hotfix/` pull request into `main`. After its merge, open a
back-merge pull request from `main` into `staging` (flow §2.0.1). Never rewrite the history of `main`.

The ruleset `protect-long-lived-branches` blocks deletion and non-fast-forward updates of `main` and
`staging` (Repository settings). GitHub requires neither `ci-ok` nor an up-to-date branch. Turn those
on only on the user's decision. Then keep this rule as the checklist for reviewers.

## Quality gate

Run the definition of done in `AGENTS.md` before a merge. If a gate fails, fix it or record it
as a blocker. Never pass a gate by skipping a check, deleting an assertion, or replacing a real
integration with a mock without an approved technical reason.

## Security

- Do not commit passwords, tokens, private keys, connection strings, cookies, or other secrets.
- Keep local configuration in ignored `.env` and `.env.test` files. List every variable name,
  without a real value, in the matching `.env.example`.
- Do not expose backend secrets to browser code. In `apps/web`, only variables with the `VITE_`
  prefix reach the browser; never put a secret in one.
- Every new endpoint applies authentication and a permission check (`requirePerm`), and every
  new page gates its actions in the UI (`backend-auth`, `frontend-auth`).
- Validate all external input with the `@hris/shared` schemas. Do not build SQL from strings or
  render untrusted HTML.
- Do not claim data isolation between organizations or deployments before an approved design
  adds it (`docs/product-context.md`).
- A new dependency needs a clear purpose, a compatible license, and an acceptable security
  history (`bun audit`).

## Vulnerability reporting

Do not put details of an unfixed vulnerability in a public issue, discussion, or pull request.
Report it privately to the HRIS maintainers, with:

- The affected component and version or commit.
- Minimal reproduction steps.
- The impact and the abuse scenario.
- A proof of concept without sensitive data.
- A temporary mitigation, if one exists.

The maintainers triage, prioritize, prepare a fix, and coordinate disclosure after a mitigation
exists. Do not access, change, or extract data beyond what the approved verification needs.

## Data and privacy

- Use synthetic or anonymized data for development and tests. Staff accounts, signatures,
  addresses, and employee contacts are personal or business-sensitive data.
- Do not log personal data, credentials, tokens, or sensitive payloads.
- Apply retention and deletion per the module's delete strategy and the organization policy.
- Store exports, imports, backups, and test artifacts that contain data only
  in approved, access-controlled locations.

## Dependencies and supply chain

- Commit lockfile changes (`bun.lock`) with the dependency change. CI installs with
  `bun install --frozen-lockfile`.
- Do not run unreviewed third-party scripts or binaries in an environment that holds credentials.
- Review security advisories. Upgrade in a controlled change with the full gate.
- Build release artifacts only from verified source and the committed lockfile.

## Enforcement

A change that breaks this policy can be rejected, sent back for revision, or rolled back from a
deployment. Escalate a security incident or a data exposure to the maintainers at once.
