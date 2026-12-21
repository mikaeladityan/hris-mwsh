# Template 03 — Data-Access Helpers (inside the service)

HRIS has no repository layer: `check:arch` fails on a `*.repository.ts` file or a `repositories/`
folder (N2b). The service is the data-access layer (A05). Keep the reusable query pieces as
**module-private** constants and functions at the top of `<feature>.service.ts`, under a
`// ── Private helpers` banner. Export only the service functions.

```ts
import prisma from "../../../config/prisma.js";
import { Prisma, type Employee } from "@prisma/client";
import { GetPagination } from "../../../lib/utils/pagination.js";
import { EMPLOYEE_SORT_KEYS, type QueryEmployeeDTO, type ResponseEmployeeDTO } from "./employee.schema.js";

// ── Private helpers ──────────────────────────────────────────────────────────

/** Sort whitelist (D05): built from the shared contract keys, never a local list. */
const SORT_KEYS = new Set<string>(EMPLOYEE_SORT_KEYS);

/** One `where` builder for list, export, and report, so filters never drift between them. */
const buildListWhere = (query: QueryEmployeeDTO): Prisma.EmployeeWhereInput => ({
    deleted_at: query.trash ? { not: null } : null,
    ...(query.employment_type === undefined ? {} : { employment_type: query.employment_type }),
    ...(query.search && {
        OR: [
            { code: { contains: query.search, mode: "insensitive" } },
            { name: { contains: query.search, mode: "insensitive" } },
        ],
    }),
});

/** Stable order: the chosen column, then the unique slug (D10). */
const buildOrderBy = (query: QueryEmployeeDTO): Prisma.EmployeeOrderByWithRelationInput[] => {
    const sortKey = SORT_KEYS.has(String(query.sortBy)) ? query.sortBy! : "updated_at";
    const sortDir = query.sortOrder === "asc" ? "asc" : "desc";
    return [{ [sortKey]: sortDir }, { slug: "asc" }];
};

/** Row → wire DTO (H04). Drops internal columns. */
const mapResponse = (row: Employee): ResponseEmployeeDTO => ({ /* see template 02 */ });

/** Shared include block for detail and list of a model with relations. */
const standardIncludes = { contracts: { select: { slug: true, status: true } } } satisfies Prisma.EmployeeInclude;
```

## Functions that join a caller's transaction

A helper that may run inside the caller's transaction takes the client as a parameter with the
global client as the default:

```ts
const resolveEmployeeExportRows = async (
    query: QueryEmployeeDTO,
    selectedIds?: readonly string[],
    db: Prisma.TransactionClient = prisma,
): Promise<{ rows: EmployeeExportRow[] }> => {
    const where = buildListWhere(query);
    const total = await db.employee.count({ where });
    assertReportSize(total);                                  // cap before reading rows (S18)
    const items = await db.employee.findMany({ where, orderBy: buildOrderBy(query) });
    return { rows: items.map(toExportRow) };
};
```

## Raw SQL helpers

Raw fragments are built with `Prisma.sql`, never strings (D04):

```ts
const reportOrderSql = (query: QueryEmployeeDTO): Prisma.Sql => {
    const direction = query.sortOrder === "asc" ? Prisma.sql`ASC` : Prisma.sql`DESC`;
    let column = Prisma.sql`"row"."updated_at"`;
    switch (query.sortBy) {
        case "created_at": column = Prisma.sql`"row"."created_at"`; break;
        case "name": column = Prisma.sql`"row"."name"`; break;
        case "nationality": column = Prisma.sql`"row"."nationality"`; break;
    }
    return Prisma.sql`${column} ${direction}, "row"."slug" ASC`;
};
```

## When the helpers grow

- Several sub-features of one top-level feature share helpers → the owner as
  `<topic>.service.ts` or `<topic>.utils.ts`. No `shared/` folder. Gate N1 fails a new
  `internal/` folder. A new baseline entry in `module-folders.arch.test.ts` is a design change:
  it needs a recorded decision in the owner module docs (A01).
- Two top-level features need the same primitive → `src/lib/<name>.ts`, no module import (A08).
- Bulk SQL for an import → `import/bulk/bulk.upsert.ts` (approved suffix `upsert`).
