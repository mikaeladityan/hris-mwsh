# 0038 Module sub-packages

Status: Accepted (2026-12-23, user, after the discovery of the same date). Amends ADR 0031 §2 (layout).

## Context

ADR 0031 §2 gives each module one flat Go package plus `store/`. Two cases strain that layout:

- A sub-feature with its own job, cache, or state machine, for example the employee import
  (`.agents/skills/import-pipeline/references/backend.md`).
- A module that grows large. `settings` has 20 source files and about 5,300 source lines.

Large Go codebases keep one flat package per feature by default. They add sub-packages only when a
feature becomes a sub-system, and they point dependencies one way: sub-packages depend on the core, never
the reverse.

Sources (read 2026-12-23):

- Go module layout: <https://go.dev/doc/modules/layout>.
- Ardan Labs, Package Oriented Design: <https://www.ardanlabs.com/blog/2017/02/package-oriented-design.html>.
- Mattermost `server/channels/app`: one package of 408 entries, a few sub-packages
  (<https://github.com/mattermost/mattermost/tree/master/server/channels>).
- Gitea `services/issue`: flat, one file per use case; "dependencies only flow in one direction"
  (<https://github.com/go-gitea/gitea/blob/main/docs/guidelines-backend.md>).
- Grafana `pkg/services/<feature>`: "sub-packages should depend on roots, not the other way around"
  (<https://github.com/grafana/grafana/blob/main/contribute/backend/package-hierarchy.md>).
- sqlc config: `queries` accepts a directory (<https://docs.sqlc.dev/en/latest/reference/config.html>).

## Decision

1. **Flat by default.** A module stays one package with its files by use case, plus `store/`.
2. **Sub-package threshold.** A sub-feature may become a sub-package when it has its own job, cache, or
   state machine, or when the module has more than about 25 source files or 4,000 source lines. The
   numbers are a user decision, not a sourced limit.
3. **Path.** A sub-package sits directly under the module: `modules/<module>/<sub>/`, for example
   `modules/employee/importer/`. Never `modules/<module>/internal/<sub>/`. A04 and the archtest already
   keep other modules out.
4. **Direction.** A sub-package imports only the module's shared core (`modules/<module>/core/`), the
   module `store/`, `platform/`, and `contract`. It never imports the module root package or a sibling
   sub-package. Code that two sub-packages need moves to the core. The module root mounts the
   sub-package routes in its own `routes.go`.
5. **Private to the module.** No package outside `modules/<module>/` imports `modules/<module>/<sub>/`.
   Only `store/` is importable from `internal/app` and `cmd/`. The root package is the only entry.
6. **One store per module.** A module keeps one `store/` package. sqlc may read a `queries/` directory
   instead of one `queries.sql`.
7. **Tests.** A sub-package with DB tests gets its own `dbtest` database clone and its own Redis slot.
   The slot list is in `apps/api/internal/platform/db/dbtest/dbtest.go` (0 to 30, one slot per package).
   Check the free slots before a split.
8. **Settings is not split now.** The user plans a later cleanup with settings per module.

## Checks

Two archtest rules in `apps/api/internal/archtest/archtest.go`, each with a positive control test:

- `subpackage-imports-core-and-store-only`: a sub-package of a module never imports the module root or a
  sibling sub-package. `core` and `store` are allowed.
- `subpackage-is-private-to-module`: no package outside `modules/<module>/` imports
  `modules/<module>/<sub>/`, except `store`.

## Consequences

- Existing modules change nothing. `moduleOf` already maps a sub-package to its module.
- Two layout styles coexist. The threshold in decision 2 is the written rule; a review checks it.
- The root `routes.go` grows with the sub-package wiring.
- Option C (Grafana root, impl, test doubles) and Option D (layers, hexagonal) are rejected. They need
  module-to-module imports or a repository layer, which ADR 0031 §4 forbids.

## Revisit triggers

- A04 is relaxed so that modules may import each other: re-check Option C.
- The Redis slot list is full: raise `maxRedisSlot` and the test Redis `--databases` value first.
