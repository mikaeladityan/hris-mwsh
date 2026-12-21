# Architecture Tests

> Design-time counterpart: the rule catalog in `.agents/skills/backend-dev-flow/references/rules.md` (checker codes map to rule IDs there).

Structural SOPs enforced automatically. Run: `bun test src/test/arch/`.

## Split

- **Structural** (this suite, ArchUnitTS): import direction, cycles, naming,
  file location, DB-isolation. Cannot inspect function bodies.
- **Semantic** (R002–R007, `bun run check:conventions`): see
  `docs/conventions/check-conventions.md` and `apps/api/scripts/check-conventions.ts`.

## Rules

| ID | Rule | Rule ID (`.agents/skills/backend-dev-flow/references/`) |
|----|------|------------|
| L1 | schema must not import service/controller/route | A04 (`rules/architecture.md`) |
| L2 | service must not import controller/route | A04 (`rules/architecture.md`) |
| L3 | controller must not import route | A04 (`rules/architecture.md`) |
| D1 | controller/route/schema must not import config/prisma.ts | A04 (`rules/architecture.md`) |
| B1 | src/lib/** must not import src/modules/** | A08 (`rules/architecture.md`; libs business-agnostic) |
| C1 | src/modules/** acyclic | A03 (`rules/architecture.md`) |
| C2 | src/lib/** acyclic | A03 (`rules/architecture.md`) |
| N1 | module files use approved suffix | A01 (`rules/architecture.md`) |
| N2 | canonical layer files only in src/modules/**; no repository layer | A05 (`rules/architecture.md`) |
| S1 | services do not import across top-level features (share via lib) | A02 (`rules/architecture.md`) |
| P1 | pure calculation files import no I/O module and read no clock | A09 (`rules/architecture.md`) |

## Implementation notes

- Rules call ArchUnitTS via `.check({ allowEmptyTests: false })` (the
  Bun-compatible path; the `toPassAsync()` matcher is not Bun-registered).
  `allowEmptyTests: false` turns a glob that matches no files into a failure,
  so selector typos surface instead of passing green.
- P1 parses each file with the TypeScript compiler API, because ArchUnitTS cannot check external imports.
- A new import or call ban uses the AST, not a regex text scan, because a regex misses comment and string syntax (L296).
  The same holds for any other scan of TypeScript source, such as the enum-inline parity scan
  (`scripts/parity/enum-parity.ts`). Its tests plant a comment, a string, and a `//` inside a value.
- N2b (no `repositories/` folder) and S1 use a `Bun.Glob` filesystem scan
  because ArchUnitTS naming asserts on filenames, not folder presence or
  cross-feature import provenance.

## Adding an exception

Add `{ except: { inPath: "<path>" } }` to the rule's selector and a comment
explaining the justification. Exceptions are reviewed like code.

## Known limits (need ESLint/ts-morph, not archunit)

ArchUnitTS only checks **internal** dependencies, so these external-import
rules are out of scope here:

- "service must not import `hono` Context" — external import.
- "only service imports `@prisma/client`" — external import; D1 covers the
  local `config/prisma.ts` proxy instead.
