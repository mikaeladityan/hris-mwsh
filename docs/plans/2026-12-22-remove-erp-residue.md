# Plan: remove the ERP residue from the repo

Date: 2026-12-22 · Branch: `feature/settings-erp-cleanup` → `staging` (own PR; user, 2026-12-22, after PR #76 merged Settings) · Tier: Fast · Job: feature (Settings follow-up)
Modules: all module docs, skills, agent docs, and the code that names a removed ERP module

## Brief

- Goal: HRIS is not an ERP. The repo must not depend on, describe, or cite the ERP modules or the ERP origin (user, 2026-12-22).
- Expected result: active docs, skills, agent docs, code, and tests name only HRIS domains (`docs/product-context.md`). No sentence states the ERP origin.
- Non-goals: plans, reviews, and QA reports (records of HRIS work, unchanged); `apps/api/internal/parity/` ("inventory" there means the list of ported tests); third-party files (`*.min.js`, `go.sum`); the React Router `Outlet` component.

## Design

1. Delete the files that apply only to removed ERP modules or to the removed TypeScript-era ERP harnesses. Deleted: ADR 0008, 0014, 0016, 0017, 0020, 0024, 0030. Each other candidate (lessons, `docs/testing/` playbooks) is read first. A file with a rule that still applies to HRIS is edited, not deleted.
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

ERP grep (the acceptance check). Use `rg`: the macOS `git grep -E` does not read `\b`.
`BOM`, `recipe`, and `Produk` left the list: they matched CSV byte-order marks, the docs "recipe"
sections, and HRIS text.

```bash
rg -n '\bERP\b|FLAMBOYAN|[Ff]lamboyan|[Mm]andalika|[Ii]nventory|[Ww]arehouse|[Gg]udang|[Ff]orecast|[Pp]urchase|[Ss]upplier|[Pp]rodev|\b(QC|SKU|WO|PO)\b|[Rr]esep|[Ii]ssuance|BARDAT|Surat Jalan|[Ss]tok\b' \
  --glob '!docs/plans/**' --glob '!docs/reviews/**' --glob '!docs/qa/**' --glob '!apps/api/internal/parity/**' \
  --glob '!*.min.js' --glob '!go.sum' --glob '!bun.lock' .
```

A second sweep reads `outlet`, `fragrance`, `PPIC`, `CSCO`, `FG`, `RM`, `stock`, and `work order` by hand.

## Execution Context

- Plan approved: user, 2026-12-22 (Plan stop, flow §5); origin sentences: delete all (user)
- Execution mode: 1
- Transport: inline
- Main executor: claude:opus-5-5 (this session)
- Code reviewer: codex:gpt-6-luna medium (DESIGN review; agent docs and skills change), chosen by the user
- Review cap: 3
- Finish: own PR into `staging`, after the full verify, a CODE review by another model family, and QA of the changed print output (user, 2026-12-22)
- Team mode: solo
- Positions: SA=Mikael; ARC=Mikael; BE=Mikael; FE=Mikael; QA=Mikael
- GitHub tracking: tidak

## Ledger

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| build | T1 | claude:opus-5-5 | b58a39b → 7a85f2e, e646893 | `bun .agents/skills/lessons-learned/scripts/lessons.ts check` | 0 | lessons: ok (586 lessons) |
| build | T2 | claude:opus-5-5 | 7a85f2e → 7cbd993, e68c69d | ERP grep (rg) | 1 | no match outside the excluded paths |
| build | T3 | claude:opus-5-5 | 1062d9c → f95341b | `bun run --cwd apps/api gate` | 0 | vet, gofmt, lint, sqlc diff, archtest ok |
| build | T3 | claude:opus-5-5 | f95341b | `bun run --cwd apps/api test` | 0 | every package ok |
| build | T3 | claude:opus-5-5 | 12fd23e | `NODE_OPTIONS=--max-old-space-size=8192 bun run --cwd apps/web gate` | 0 | 136 files, 1116 tests pass |
| build | T3 | claude:opus-5-5 | 12fd23e | `bun run --cwd apps/web test:ui` | 0 | 78 files, 720 tests pass |
| build | T3 | claude:opus-5-5 | 12fd23e | `bun test scripts` | 0 | 267 pass |
| build | T3 | claude:opus-5-5 | f95341b | `bun run check:skills`; `bun scripts/check-parity.ts --strict`; `check:security` | 0 | 39 skills ok; parity 0 error; security-quality PASS |
| merge | – | claude:opus-5-5 | 3af9d61 | `git merge origin/staging` (f41b5bc, 460cf03, fa50544) | 0 | lesson renumbered L587 → L588 (L118) |
| verify | final | claude:opus-5-5 | 3af9d61 | `bun run --cwd apps/api gate`; `bun run --cwd apps/api test`; `bun run --cwd apps/api vulncheck` | 0 | 30 packages ok; no vulnerabilities |
| verify | final | claude:opus-5-5 | 3af9d61 | web `gate`; `test:ui`; `build` | 0 | 1116 and 720 tests pass; build ok |
| verify | final | claude:opus-5-5 | 3af9d61 | contract and shared gates; `bun run test:scripts`; `check:skills`; lessons check; parity; `git diff --check`; ERP grep | 0 (grep 1) | 358 pass; 0 error |
| verify | final | claude:opus-5-5 | 3af9d61 | `bun run check:security -- --base <merge-base> --head HEAD` | 0 | PASS (164 files, 2 scopes) |
| review | T4 | codex:gpt-6-luna medium | b2b3510 | DESIGN review, 3 rounds | 0 | APPROVED; `docs/reviews/2026-12-22-remove-erp-residue-design.md` |
| review | CODE | codex:gpt-6-luna medium | 3af9d61 | CODE review, 2 rounds | 0 | APPROVED; `docs/reviews/2026-12-22-remove-erp-residue-code.md` |
| qa | – | claude:opus-5-5 | 3af9d61 | QA report | – | white box PASS; black box PASS (user, 2026-12-22); `docs/qa/2026-12-22-remove-erp-residue.md` |
