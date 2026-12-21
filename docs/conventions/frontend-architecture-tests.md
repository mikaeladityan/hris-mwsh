# Frontend Architecture Tests

> Design-time counterpart: the rule catalog in `.agents/skills/frontend-dev-flow/references/rules.md` (checker codes map to rule IDs there).

Structural SOPs enforced automatically. Run: `cd apps/web && bunx vitest run src/test/arch/`.

## Split

- **Structural** (this suite, ArchUnitTS + one filesystem-walk test): import direction, file naming.
- **Semantic** (F001-F008/FS1, `bun run check:conventions`): see [frontend-check-conventions.md](./frontend-check-conventions.md).

## Rules

| ID | Rule | SOP source |
|----|------|------------|
| FL1 | `*.schema.ts` must not depend on service/queries | frontend-dev-flow |
| FL2 | `*.service.ts` must not depend on queries | frontend-dev-flow |
| FL3 | `*.queries.ts` must not depend on `use.*.ts` hooks | frontend-dev-flow |
| FN1 | `*.schema/service/queries.ts` files don't use a dotted-compound name repeating an ancestor folder | frontend-dev-flow |

## Implementation notes

- FL1-FL3 use ArchUnitTS's `projectFiles()` fluent API, same library `apps/api` uses for L1-L3 — but run via `vitest` (`apps/web`'s test runner), not `bun test`.
- FN1 can't be expressed in ArchUnitTS's name/folder matchers — implemented as a direct filesystem walk, same fallback `apps/api`'s N2b uses for its own not-expressible-declaratively check. It flags only the literal anti-pattern frontend-dev-flow names (`inventory.fg.schema.ts` inside `features/inventory/fg/` — a dotted-compound filename repeating an ancestor folder segment). It deliberately does **not** require the leaf to equal its immediate parent directory name: real exceptions exist, e.g. `features/suppliers/supplier.schema.ts` (plural folder, singular file — frontend-dev-flow's documented plural/singular exception) and auxiliary widget-specific files, such as a picker's own queries file (not a sub-module at all). An earlier version of this rule required exact leaf/parent match and false-positived on both.

## Adding an exception

Same pattern as backend: document the reasoning inline at the point of exception, don't silently exclude a path.
