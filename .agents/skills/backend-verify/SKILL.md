---
name: backend-verify
description: Required quality gate before claiming any backend work is done. It runs the Bun pin check, Prisma validate/generate, and migrate status on the development and test databases. It runs check:conventions (R001–R013), check:arch (archunit), the API typecheck, and the @hris/shared gate. It runs the bun test suite in parallel workers against the test Postgres and Redis. It runs the BE↔FE parity check, the web typecheck against the new contract, and check:security. It reports results exactly as they came out. Use it EVERY time before saying "done", "selesai", or "sudah beres", and before a commit or PR. Also use it after a backend refactor. Use it when the user asks "will CI pass?" or "CI lolos?", even for a one-line change.
---

# Backend Quality Gate

"Done" is valid only with output from commands run in this session. A one-line change can break
the shared contract, the web typecheck, or a convention rule, and CI or the frontend would find
it later.

## Bounded verification

`docs/conventions/testing-policy.md` → Bounded execution and verification owns the rules. They
cover affected tests while working, the full gate once at the end, evidence reuse, and doc-only changes.

- Affected backend tests: `bun run test <files>` from `apps/api` (L029).
- Heavy steps (`test`, `arch`, `web`) compete for CPU and memory. Run the API gate and the shared
  gate one after the other: `check:arch` times out when they overlap (L540). Do not run them beside
  another agent's gate on the same machine (`docs/ai-development-flow.md` §6.4).

## Full gate (from the repo root; stop at the first failure and fix it)

One script runs the steps in order and stops at the first failure. Exit codes: 1 = a step failed,
2 = bad arguments or not the ERP repo. `--only` and `--skip` do not combine. `migration-test` is
optional: it runs only when named in `--only`.

```bash
bun .agents/skills/backend-verify/scripts/backend-verify.ts                     # all default steps
bun .agents/skills/backend-verify/scripts/backend-verify.ts --skip web,security # name the irrelevant steps
bun .agents/skills/backend-verify/scripts/backend-verify.ts --only conventions,arch,typecheck
bun .agents/skills/backend-verify/scripts/backend-verify.ts --only prisma,migrate,migration-test   # a migration change
```

| Step | Id | Command | Rule |
|---|---|---|---|
| 1 | `bun` | `bun scripts/check-bun-version.ts` (Bun equals `packageManager`) | AGENTS.md pin |
| 2 | `prisma` | `bunx prisma validate`, `bunx prisma generate` in `apps/api` (needs the workspace install) | D06 |
| 3 | `migrate` | `bunx prisma migrate status` for the development database (exported `DATABASE_URL`, else `apps/api/.env`) and the test database (`apps/api/.env.test`, must be `_test`) | D01 |
| 4 | `conventions` | `bun run check:conventions` in `apps/api` (R001–R013) | G01, G02, S02, D03, D04, D07, H01, H02, H05, A01, A05, E03, G06 |
| 5 | `arch` | `bun run check:arch` in `apps/api` (`ARCH_ONLY=1`, no database) | A01–A08, J07 |
| 6 | `typecheck` | `bun run typecheck:heap` in `apps/api` | G13 |
| 7 | `shared` | `bun run gate` in `packages/shared` (R009 + `tsc` + `bun test`) | H01, H02 |
| 8 | `test` | `bun run test` in `apps/api` (parallel workers, ADR 0011; needs `.env.test`, test Redis on 6380, real Postgres and Redis; an exported non-test `DATABASE_URL` is removed for this step). Run it alone: arch N1 times out when another suite runs beside it (L069) | T01–T08, T11 |
| 9 | `parity` | `bun scripts/check-parity.ts --strict` (Prisma enums ↔ `@hris/shared/enums`, BE ↔ FE modules) | D06, H07 |
| 10 | `web` | `bunx turbo run typecheck --filter=@hris/web` with `NODE_OPTIONS=--max-old-space-size=8192` (builds `@hris/api` first, then type-checks the web app against the new route types and schemas). Step 6 already type-checked the API, so this step omits `--filter=@hris/api`; `frontend-verify` step 0 runs both filters | H06 |
| 11 | `security` | Fetch `main` and the PR base with an explicit refspec; a failed fetch stops the step. Scan from the merge base of `refs/remotes/origin/<PR base>` and `HEAD` (`scripts/base-branch.ts`, flow §2.0.1; BSEC001–BSEC005 + evidence) | S01, H02, D04, H04, J06 |
| opt | `migration-test` | `bun run test:migration` in `apps/api` | D01, D13 |

Steps `migrate`, `web`, and `security` may be skipped only when clearly irrelevant (no schema
change; no contract change; no committed production source change). State the reason in the
report. `security` sees committed changes only; run it after the commit that holds the work.
It scans the merge-base range. The security-review skill records the result in the evidence
file and reruns the scan after committing that evidence update. Exception: `bug-fix` §7
skips `security` on its first verify run, before the security review writes the evidence file.

Also run when they apply:
- `bun run check:audit` (`bun audit` with the recorded ignores, `backend-dev-flow/references/dependencies.md`) after a dependency change (S08, G15). Pin every dependency specifier to a version; never commit `latest` (L064).
- `migration-test` when a migration or a data migration changed (CI job `backend-migration`).

Race, idempotency, scope, and abuse-case tests (T07, T08, T10 → S05, T11) are normal `bun test`
tests. Step 8 (`test`) runs them. A missing test for a changed stock, money, status, or
owner-scoped path is a gap; report it. T09 has no helper: report the manual N+1 review.

Load tests are not part of this gate (T12). They run only after the user says yes.

## Fixing failures

Run the scan as one chain, so a failed fetch or merge base skips it (L147):
`base=$(bun scripts/base-branch.ts --fetch --require) && mb=$(git merge-base "$base" HEAD) && bun run check:security -- --base "$mb" --head HEAD`.

| Fails at | Usual cause | Action |
|---|---|---|
| bun | Local Bun differs from the pin | Install the pinned version; never edit `packageManager` to match |
| prisma | Schema error, or the workspace is not installed | Fix the schema; run `bun install` |
| migrate | Pending migration, drift, or a missing `.env`/`.env.test` | Fix missing environment files first. Use `bunx prisma migrate dev` for development. For worktree tests, run `env DATABASE_URL=<.env.test url> bunx prisma migrate deploy` from `apps/api`. Only the main checkout uses `bun run test:setup` for tests. Never edit an applied migration (D01, L091) |
| migrate: a new `migration.sql` has `DROP INDEX "supplier_materials_one_preferred_per_rm"` or `"units_name_trgm_idx"` | Raw-SQL indexes that `schema.prisma` does not declare; `migrate dev` always proposes the drop | Delete the unintended `DROP` lines before you apply or commit. Read the whole file for other unintended drops (`backend-database` → Migration workflow) |
| conventions R001 | `any`, `as any`, `Record<string, any>`, `Function` | Concrete types, `unknown` + narrowing (G01) |
| conventions R002 | Mutating handler without `logActivity` | Add it after the service call (S02) |
| conventions R003 | Two writes without `$transaction` | Wrap them (D03) |
| conventions R011 | A call in a `$transaction` callback without `tx`, or with the global `prisma` | Pass `tx`; call `tx.<model>` (D03, A05) |
| conventions R004/R005/R006/R009 | `c.json`, schema without DTO or a derived export, no default export, `z.coerce` | `sendSuccess`; base pairs only; `export default`; `zQueryNumber`/strict types |
| arch L1–L3, D1 | Wrong import direction, Prisma outside the service | Move the code to its layer (A04) |
| arch S1 | Cross-feature service import | A `src/lib/` primitive or a job (A02) |
| arch N1/N2/N2b | Rogue file suffix, repository file | Approved suffixes; data access in the service (A01, A05) |
| arch Q1–Q4 | ioredis in a queue, worker, or processor file | `bullConnection` / `redisClient` from `src/config/` (J07) |
| typecheck | Stale Prisma client, wrong DTO, unnarrowed `unknown` | `bunx prisma generate`; fix the types; never relax `tsconfig` (G05) |
| test: `Destructive tests require …` | `.env.test` missing or not isolated | Create or fix `apps/api/.env.test` (`_test` database, own `REDIS_DB`) |
| test: `ECONNREFUSED` | Postgres or Redis down, or a sandbox | Start the service; rerun outside the sandbox and record both runs; never mock |
| test: `relation does not exist` | Test database not migrated | Confirm the target first (flow §6.4). Worktree: `env DATABASE_URL=<.env.test url> bunx prisma migrate deploy` from `apps/api`. Main checkout: `bun run --cwd apps/api test:setup`, which hard-codes `flamboyan_test` (L091) |
| parity | Prisma enum ≠ shared array, or a FE feature without a BE module | Update `@hris/shared/enums` or the module path |
| web | Breaking contract change | Fix `apps/web` or restore compatibility (H06) |
| security BSEC00x | Missing `requirePerm`, `c.req.json()`, raw SQL, token field, unparsed job | Fix the code (S01, H02, D04, H04, J06) |
| security EVIDENCE | No evidence file for changed backend source | Write it (`backend-security-review` → Evidence file) |

Never "fix" the gate with `any`, `.skip`, removed assertions, a new R002 exemption without a
reason, an arch exception without review, or relaxed compiler flags (T05).

## Report

```
Backend verification:
- bun ✅  prisma ✅  migrate ✅ (development + test: up to date)
- conventions ✅ (0 error, 1 warn R007)  arch ✅  typecheck ✅
- shared ✅  test ✅ (412 pass)  parity ✅
- web ✅  security ✅ PASS (merge-base origin/staging; evidence docs/reviews/<date>-<topic>-be-security.md)
- migration-test ⏭️ not requested (no migration change)
- bun audit ⏭️ no dependency change
- T09: manual N+1 review of supplier.list — no query in a loop
Lessons: none — no incident in this session (lessons.ts check ✅)
```

If any step failed or could not run (Postgres or Redis down, no `.env.test`, no install), put
that in the first line and do not call the work done.

`Lessons:` line: `../backend-code-review/references/gate-protocol.md` → Report rules.
