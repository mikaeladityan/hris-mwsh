# Architecture Tests

> Design-time counterpart: the rule catalog in `.agents/skills/backend-dev-flow/references/rules.md` (checker codes map to rule IDs there).

Structural rules for `apps/api`, checked automatically. Run: `bun run --cwd apps/api check:arch`
(`go test -count=1 ./internal/archtest/...`).

## Split

- **Structural** (this suite, `apps/api/internal/archtest/`): import direction and the ban on
  HTTP frameworks. It reads the import graph from `go list -json`. It cannot inspect function bodies.
- **Lint** (`golangci-lint`, `apps/api/.golangci.yml`): see
  `docs/conventions/check-conventions.md`. The `depguard` rules repeat the direction rules, so
  the editor and CI report them too.

## Rules

| Rule name | Rule | Rule ID (`.agents/skills/backend-dev-flow/references/`) |
|----|------|------------|
| `platform-never-imports-modules` | A package under `internal/platform/` or `internal/contract/` never imports `internal/modules/` | A08 |
| `module-never-imports-module` | A module never imports another module; share through `internal/platform/` | A02 |
| `store-is-lowest-layer` | A `store/` package imports no non-store package of its own module | A04 |
| `nothing-imports-cmd` | No package under `internal/` imports `cmd/` | A04 |
| `no-http-framework` | No package imports or depends on an HTTP framework outside `net/http` (ADR 0031 §1) | A06 |

## Implementation notes

- `archtest.Check` takes the module path and the listed packages, and returns a `Violation` per
  broken rule. `archtest_test.go` tests each rule on planted packages and runs the check on the
  real module.
- A package under a `testdata/` tree is a lint fixture and is skipped.
- `depguard_test.go` runs `golangci-lint` on fixtures and proves that `depguard` rejects a
  platform package that imports a module and a package that imports the standard `log` package.
- The check lists test imports too. A test file in `platform/` cannot import a module either.
- A new import or call ban reads the `go list` graph or the Go AST, not a regex text scan. A regex misses comment and string syntax (L296).

## Adding an exception

Do not add one for a direction rule. Move the shared code to `internal/platform/` instead. For a
`depguard` deny list, add the package under the matching rule in `apps/api/.golangci.yml` with a
`desc` that names the ADR or rule. Exceptions are reviewed like code.

## Known limits

The check sees packages, not files. It cannot forbid a call inside a function body.
`golangci-lint` linters and review cover that (`check-conventions.md`).
