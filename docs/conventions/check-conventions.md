# check-conventions (lint and convention checks)

> Design-time counterpart: the rule catalog in `.agents/skills/backend-dev-flow/references/rules.md` (checker codes map to rule IDs there).

`apps/api` has no convention script. The ts-morph linter of the old TypeScript API is gone
(ADR 0031). Go checks replace it. This file lists them and the checks that remain in the
TypeScript packages.

## API checks (Go)

| Check | Run | What it does |
|----|----|----|
| `go vet` | `bun run --cwd apps/api gate` | Standard Go analysis |
| `gofmt` | `bun run --cwd apps/api fmt:check` | Fails on an unformatted file |
| `golangci-lint` v2 | `bun run --cwd apps/api lint` | `standard` linters plus `depguard`, `errorlint`, `gosec`, `bodyclose`, `noctx`, `sqlclosecheck`, `rowserrcheck` (`apps/api/.golangci.yml`) |
| `sqlc diff` | `bun run --cwd apps/api sqlc:diff` | Fails when a `store/` file differs from its `queries.sql` |
| `archtest` | `bun run --cwd apps/api check:arch` | Layer direction and no HTTP framework (`docs/conventions/architecture-tests.md`) |
| `govulncheck` | `bun run --cwd apps/api vulncheck` | Known vulnerabilities in dependencies |

`depguard` rules in `apps/api/.golangci.yml`: `no-http-framework`, `no-std-log` (use
`log/slog`), `platform-never-imports-modules`, `nothing-imports-cmd`, and `no-database-sql` (no
`lib/pq`, `sqlx`, or `gorm`). Generated files (`internal/contract/api.gen.go`,
`internal/modules/*/store/`) are excluded from lint. A test file is excluded from `gosec` and
`noctx`.

Rules that inspect a function body and have no linter (for example "every mutating handler
writes the activity log" and "no query in a loop") are enforced by Go tests and by review. The
rule rows in `rules.md` say which.

## Contract and form checks (TypeScript)

| ID | Severity | Rule |
|----|----------|------|
| R009 | error | `packages/shared`: no `z.coerce.*` in a production file (named, aliased, and namespace imports of `zod`) |
| R015 | error | `packages/shared`: a `*.schema.ts` file exports no `Response*Schema` or `Param*Schema`; a file with a `z.object(…)` has a `satisfies ContractSchema<…>` or `satisfies ContractQuery<…>` expression (ADR 0032 §5) |

Both live in `packages/shared/scripts/conventions/` and run in `bun run --cwd packages/shared gate`.

A `ts-morph` rule in `packages/shared` or `apps/web` follows these rules:

- Resolve types and symbols through the type checker, never by source text (L075).
- Resolve relative imports through the type checker. Report a shape the rule cannot resolve (L520).
- A rule that bans a member also tests element access, parentheses, non-null, `globalThis`, and prototype forms (L312).
The generated contract (`packages/contract`) has its own gate: lint, bundle, generate, and a
diff check (`bun run --cwd packages/contract gate`).

`apps/web` runs its own rules (F-rules): see `docs/conventions/frontend-check-conventions.md`.

## Gates (wired)

The repo installs no Git hooks (`docs/ai-development-flow.md` §8.2): hooks caused endless loops
and were removed on 2026-10-19. The checks run in two places:

| Stage | Where | Runs |
|-------|-------|------|
| **Before push** | `branch-finish` §1–§2 (explicit steps) | `bun scripts/check-protected-branch.ts --branch <name> --base <pr-base>`, `bun scripts/check-commit-msg.ts --range "$(bun scripts/base-branch.ts)"..HEAD`, `bun run check:plan-gate`, `bun run check:golden`, `backend-verify` / `frontend-verify` (security scan uses merge-base form, L158), `bun scripts/check-parity.ts --strict` |
| **CI** | GitHub Actions `.github/workflows/sop-gate.yml` on push and PR to `main` or `staging` | `check:workflow`, `test:scripts`, `typecheck:scripts`, `bunx turbo run gate`, `govulncheck`, `check-parity.ts --strict`, `check:security`, and the backend, frontend UI, and migration test jobs (`docs/testing/ci.md`) |

`turbo run gate` runs `apps/api`'s `gate` script (vet, gofmt, lint, `sqlc diff`, archtest), not
its `test` script; the `backend-integration` CI job runs `go test -race`. `packages/shared`'s
`gate` script runs its convention rules, `tsc --noEmit`, and `bun test`. Do not add a hook
manager (lefthook, Husky).

Run the same gate locally in one shot (all packages):
```bash
bunx turbo run gate
```

A `warn`-severity rule never blocks; only `error` rules fail the gate.
