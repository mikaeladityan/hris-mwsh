# Plan: remove the ERP residue from the repo

Date: 2026-12-22 · Branch: `feature/settings-erp-cleanup` → `feature/settings` (user choice: one PR with Settings) · Tier: Fast · Job: feature (Settings follow-up)
Modules: all module docs, skills, agent docs, and the code that names a removed ERP module

## Brief

- Goal: HRIS is not an ERP. The repo must not depend on, describe, or cite the ERP modules or the ERP origin (user, 2026-12-22).
- Expected result: active docs, skills, agent docs, code, and tests name only HRIS domains (`docs/product-context.md`). No sentence states the ERP origin.
- Non-goals: plans, reviews, and QA reports (records of HRIS work, unchanged); `apps/api/internal/parity/` ("inventory" there means the list of ported tests); third-party files (`*.min.js`, `go.sum`); the React Router `Outlet` component.

## Design

1. Delete the files that apply only to removed ERP modules or to the removed TypeScript-era ERP harnesses. Known now: ADR 0014, 0016, 0017, 0020. Each other candidate (lessons, `docs/testing/` playbooks) is read first. A file with a rule that still applies to HRIS is edited, not deleted.
2. Edit the active docs: remove ERP rows, ERP examples, ERP allow-list entries, and origin sentences. Replace an example with an HRIS term from `docs/product-context.md` when the sentence needs one. ADR decisions stay; only their ERP examples change.
3. Code: remove dead ERP branches (`inventory` permission group, forecast-rank highlight tokens and their DS rule and test, the PO letterhead env), and rename ERP fixtures and comments to HRIS terms. Behavior of the HRIS screens and endpoints does not change.
4. Update every index and link that points to a deleted file.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | docs | ARC | docs | `docs/architecture/`, `docs/lessons/`, `docs/testing/` | `lessons-learned`, `module-documentation` | Deleted files have no inbound link: `git grep -n -e <name>` exits 1 for each; `bun run check:skills` exits 0 | – |
| T2 | docs | ARC | docs, skills | `docs/` (except plans, reviews, qa), `.agents/`, `AGENTS.md`, `README.md`, `POLICY.md`, `apps/*/README.md`, `apps/web/AGENTS.md`, `apps/api/docs/` | `module-documentation` | ERP grep (below) on these paths exits 1; `bun run check:skills` exits 0; `git diff --check` exits 0 | T1 |
| T3 | code | BE, FE | api tests, web, scripts | `apps/api/internal/` (tests, comments), `apps/web/`, `scripts/`, `packages/`, `.env.example` files | `backend-testing`, `frontend-testing`, `frontend-ui` | ERP grep exits 1; `bun run --cwd apps/api gate`; `bun run --cwd apps/api test`; `NODE_OPTIONS=--max-old-space-size=8192 bun run --cwd apps/web gate`; `bun run --cwd apps/web test:ui`; `bun test scripts` | T2 |
| T4 | review | – | – | review record, ledger | `.agents/prompt-review.md` | DESIGN review by codex:gpt-6-luna medium returns APPROVED | T3 |

ERP grep (the acceptance check):

```bash
git grep -nE -e 'ERP|FLAMBOYAN|[Ff]lamboyan|[Mm]andalika|[Ii]nventory|[Ww]arehouse|[Gg]udang|[Ff]orecast|[Pp]urchase|[Ss]upplier|[Pp]rodev|\b(QC|BOM|SKU|WO|PO)\b|[Rr]esep|[Rr]ecipe|[Ii]ssuance|[Pp]roduk|BARDAT|Surat Jalan|[Ss]tok\b' \
  -- . ':!docs/plans' ':!docs/reviews' ':!docs/qa' ':!apps/api/internal/parity' ':!*.min.js' ':!apps/api/go.sum' ':!bun.lock'
```

## Execution Context

- Plan approved: user, 2026-12-22 (Plan stop, flow §5); origin sentences: delete all (user)
- Execution mode: 1
- Transport: inline
- Main executor: claude:opus-5-5 (this session)
- Code reviewer: codex:gpt-6-luna medium (DESIGN review; agent docs and skills change), chosen by the user
- Review cap: 3
- Finish: merge into `feature/settings`; `branch-finish` of Settings reruns the final verify
- Team mode: solo
- Positions: SA=Mikael; ARC=Mikael; BE=Mikael; FE=Mikael; QA=Mikael
- GitHub tracking: tidak

## Ledger

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
