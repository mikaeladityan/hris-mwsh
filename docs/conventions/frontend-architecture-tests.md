# Frontend Architecture Tests

> Design-time counterpart: the rule catalog in `.agents/skills/frontend-dev-flow/references/rules.md` (checker codes map to rule IDs there).

Structural SOPs enforced automatically. Run: `bun run --cwd apps/web check:arch`
(`vitest run src/test/arch/`).

## Split

- **Structural** (this suite, ArchUnitTS and filesystem-walk tests in `apps/web/src/test/arch/`): import direction, file naming, folder shape, palette.
- **Semantic** (F-rules, `bun run check:conventions`): see [frontend-check-conventions.md](./frontend-check-conventions.md).
- The API has its own structural suite in Go: [architecture-tests.md](./architecture-tests.md).

## Rules

| ID | Rule | SOP source |
|----|------|------------|
| FL1 | `*.schema.ts` must not depend on service/queries | frontend-dev-flow |
| FL2 | `*.service.ts` must not depend on queries | frontend-dev-flow |
| FL3 | `*.queries.ts` must not depend on `use.*.ts` hooks | frontend-dev-flow |
| FN1 | `*.schema/service/queries.ts` files don't use a dotted-compound name repeating an ancestor folder | frontend-dev-flow |
| FA01b | No `shared/` folder under `src/features` | frontend-dev-flow |
| F005 | A feature schema file holds no local wire schema (`f005-schema-contract.arch.test.ts`) | ADR 0032 §5 |
| Palette | Colors come only from `src/styles.css` (`palette.arch.test.ts`, gated rules of `docs/design.rules.json`) | `docs/DESIGN.md` |

## Implementation notes

- FL1-FL3 use ArchUnitTS's `projectFiles()` fluent API, run through `vitest` (`apps/web`'s test runner).
- FN1 and FA01b cannot be expressed in ArchUnitTS's name and folder matchers. They use a direct filesystem walk. FN1 flags only the literal anti-pattern that frontend-dev-flow names: a dotted-compound filename that repeats an ancestor folder segment. It does **not** require the leaf to equal its parent directory name, because real exceptions exist (plural folder, singular file; auxiliary widget files).

## Adding an exception

Document the reasoning inline at the point of exception. Do not silently exclude a path.
