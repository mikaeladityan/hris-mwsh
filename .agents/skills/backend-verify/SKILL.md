---
name: backend-verify
description: 'Required gate before backend work is done: Bun pin, the Go gate (vet, gofmt, lint, sqlc diff, archtest), the contract and shared gates, the parallel go test suite, parity, and check:security, reported exactly. Use before "selesai", a commit, or a PR, and for "CI lolos?".'
---

# Backend Quality Gate

"Done" is valid only with output from commands run in this session. A one-line change can break
the contract, the web typecheck, or an arch rule, and CI or the frontend would find it later.

## Bounded verification

`docs/conventions/testing-policy.md` → Bounded execution and verification owns the rules. They
cover affected tests while working, the full gate once at the end, evidence reuse, and doc-only changes.

- Affected backend tests: `go test -race -count=1 ./internal/modules/<module>/...` from `apps/api` (L029).
- Heavy steps (`gate`, `test`, `web`) compete for CPU and memory. Run the API gate and the contract gate
  one after the other (L540). Do not run them beside another agent's gate on the same machine
  (`docs/ai-development-flow.md` §6.4).

## Full gate (from the repo root; stop at the first failure and fix it)

One script runs the steps in order and stops at the first failure. Exit codes: 1 = a step failed,
2 = bad arguments or not the HRIS repo. `--only` and `--skip` do not combine. `vulncheck` and
`migration-test` are optional: they run only when named in `--only`.

```bash
bun .agents/skills/backend-verify/scripts/backend-verify.ts                     # all default steps
bun .agents/skills/backend-verify/scripts/backend-verify.ts --skip contract,web,security   # name the irrelevant steps
bun .agents/skills/backend-verify/scripts/backend-verify.ts --only gate,test
bun .agents/skills/backend-verify/scripts/backend-verify.ts --only vulncheck,migration-test   # a dependency or migration change
```

| Step | Id | Command | Rule |
|---|---|---|---|
| 1 | `bun` | `bun scripts/check-bun-version.ts` (Bun equals `packageManager`) | AGENTS.md pin |
| 2 | `gate` | `bun run gate` in `apps/api`: `go vet`, `gofmt` check, `golangci-lint` (depguard), `sqlc diff`, archtest (`NODE_OPTIONS=--max-old-space-size=8192`, L067) | A02–A06, A08, C04, D04, D06, G03, G04, G06, G08, G13 |
| 3 | `contract` | `bun run gate` in `packages/contract` (lint, bundle, generate, drift diff, typecheck, tests). Needed when the contract changed; the script runs it always | H01, H06, H07 |
| 4 | `shared` | `bun run gate` in `packages/shared` (form schemas `satisfies` the contract types). Needed when shared changed | H01 |
| 5 | `test` | `bun run test` in `apps/api` (`go test -race -count=1 -timeout 30m ./...`; needs `.env.test`, test Redis on 6380, real Postgres and Redis; an exported non-test `DATABASE_URL` is removed for this step). Run it alone (L069). A test of env defaults clears every variable with a default. The CI job of `.github/workflows/sop-gate.yml` sets several (L579) | T01–T08, T11 |
| 6 | `parity` | `bun scripts/check-parity.ts --strict` (spec ↔ database enums, spec tags ↔ modules ↔ web features) | D06, H07 |
| 7 | `web` | `bunx turbo run typecheck --filter=@hris/web` with `NODE_OPTIONS=--max-old-space-size=8192` (type-checks the web app against the generated contract types) | H06 |
| 8 | `security` | Fetch `main` and the PR base with an explicit refspec; a failed fetch stops the step. Scan from the merge base of `refs/remotes/origin/<PR base>` and `HEAD` (`scripts/base-branch.ts`, flow §2.0.1; BSEC001–BSEC004 + evidence) | S01, H02, D04, H04 |
| opt | `vulncheck` | `bun run vulncheck` in `apps/api` (`govulncheck`) | S08 |
| opt | `migration-test` | `go run ./cmd/migrate up` and `status` on the `_test` database of `apps/api/.env.test` | D01, D13 |

Steps `contract`, `web`, and `security` may be skipped only when clearly irrelevant (no spec change;
no contract change; no committed production source change). State the reason in the
report. `security` sees committed changes only; run it after the commit that holds the work.
It scans the merge-base range. The security-review skill records the result in the evidence
file and reruns the scan after committing that evidence update. Exception: `bug-fix` §7
skips `security` on its first verify run, before the security review writes the evidence file.

Also run when they apply:
- `bun run check:audit` (`bun audit` with the recorded ignores, `backend-dev-flow/references/dependencies.md`) after a dependency change of a TypeScript package (S08, G15). Pin every dependency specifier to a version; never commit `latest` (L064).
- `vulncheck` after a change of `apps/api/go.mod` or `apps/api/go.sum`.
- `migration-test` when a migration changed (CI job `backend-migration`). It needs a disposable `_test` database.
- CI runs the same checks in `.github/workflows/sop-gate.yml`: jobs `sop-gate` (turbo gate, vulncheck, parity), `security-quality`,
  `backend-integration` (`go run ./cmd/migrate`, `go test -race -count=1 -timeout 30m ./...`), and `backend-migration`.

Race, idempotency, scope, and abuse-case tests (T07, T08, T10 → S05, T11) are normal `go test`
tests. Step 5 (`test`) runs them. A missing test for a changed balance, money, status, or
owner-scoped path is a gap; report it. T09 has no helper: report the manual N+1 review.

Load tests are not part of this gate (T12). They run only after the user says yes.

## Fixing failures

Run the scan as one chain, so a failed fetch or merge base skips it (L147):
`base=$(bun scripts/base-branch.ts --fetch --require) && mb=$(git merge-base "$base" HEAD) && bun run check:security -- --base "$mb" --head HEAD`.

| Fails at | Usual cause | Action |
|---|---|---|
| bun | Local Bun differs from the pin | Install the pinned version; never edit `packageManager` to match |
| gate: `go vet` or build | A compile or vet error | Fix the code; never relax a check |
| gate: `gofmt` | An unformatted file | Run `gofmt -w` on the file |
| gate: `golangci-lint` | errorlint, gosec, noctx, bodyclose, rowserrcheck, or a depguard rule | Fix the code. A `//nolint` needs a reason comment (G05) |
| gate: `sqlc diff` | A migration or `queries.sql` changed with no regenerated `store/` | `go tool sqlc generate` in `apps/api`; commit `store/` (`backend-database`) |
| gate: archtest | Wrong import direction, a module imports a module, a platform package imports a module, an HTTP framework | Move the code to its layer (A02, A04, A08) |
| contract | The spec, the bundle, or a generated file is out of date | `bun run --cwd packages/contract generate`; commit the generated files (H01) |
| shared | A form schema no longer satisfies the contract type | Fix the form schema (`frontend-forms`) |
| test: `dbtest: DATABASE_URL is empty` or the name check | `.env.test` missing or not a `_test` database | Create or fix `apps/api/.env.test` (`_test` database, own `REDIS_DB`) |
| test: `connection refused` | Postgres or Redis down, or a sandbox | Start the service; rerun outside the sandbox and record both runs; never mock |
| test: `relation does not exist`, or the clone fails | Test template database not migrated | Confirm the target first (flow §6.4). Run `bun run --cwd apps/api test:setup`; read `DATABASE_URL` of this worktree's `.env.test` first (L091) |
| parity | Database enum ≠ spec enum, or a FE feature without a BE module | Update the spec enum, the migration, or the module path |
| web | Breaking contract change | Fix `apps/web` or restore compatibility (H06) |
| security BSEC00x | Missing `RequirePerm`, a body read outside the validator, string-built SQL, token field | Fix the code (S01, H02, D04, H04) |
| security EVIDENCE | No evidence file for changed backend source | Write it (`backend-security-review` → Evidence file) |
| vulncheck | A vulnerable Go dependency or standard library version | Upgrade the module in `apps/api/go.mod`; record a reason for any ignore |

Never "fix" the gate with `//nolint` with no reason, `t.Skip`, removed assertions, an arch exception without review, or relaxed
lint settings (T05).

## Report

```
Backend verification:
- bun ✅  gate ✅ (vet, gofmt, lint, sqlc diff, archtest)  contract ✅  shared ✅
- test ✅ (go test -race: 412 pass)  parity ✅
- web ✅  security ✅ PASS (merge-base origin/staging; evidence docs/reviews/<date>-<topic>-be-security.md)
- vulncheck ⏭️ no dependency change
- migration-test ⏭️ not requested (no migration change)
- T09: manual N+1 review of division.list — no query in a loop
Lessons: none — no incident in this session (lessons.ts check ✅)
```

If any step failed or could not run (Postgres or Redis down, no `.env.test`, no install), put
that in the first line and do not call the work done.

`Lessons:` line: `../backend-code-review/references/gate-protocol.md` → Report rules.
