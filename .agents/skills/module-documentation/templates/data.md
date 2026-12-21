# <Module name> — Data

Source of truth after migration: `apps/api/prisma/schema.prisma` and
`apps/api/prisma/migrations/`. This file shows the model and the decisions, not every column
type. Global ERD: `apps/api/docs/DATABASE.md`.

## Model

```mermaid
erDiagram
    PURCHASE_ORDER ||--o{ PURCHASE_ORDER_ITEM : contains
    PURCHASE_ORDER {
        int id PK
        string slug
        string status
        datetime deleted_at
    }
```

## Models

| Prisma model (table) | Purpose | Key constraints | Indexes | Status |
|---|---|---|---|---|
| `<Model>` (`<table>`) | <purpose> | `@@unique([<a>, <b>])` | `@@index([<a>, created_at])` | planned |

## Enums

| Prisma enum | `@hris/shared` export | Values | Status |
|---|---|---|---|
| `<Enum>` | `<ENUM_VALUES>` in `packages/shared/src/enums.ts` | <values> | planned |

`bun run check:parity` fails when the two lists differ.

## Normalization

One row per new model (`backend-database/references/schema-design.md` §1). Name the reason of each
stored derived value.

| Model (table) | Determinants | Check | Form |
|---|---|---|---|
| `PurchaseOrder` (`purchase_orders`) | `id`, `slug` | <what each column depends on> | BCNF |

## Reference check

Only when another schema was a reference (`schema-design.md` §7). Delete this section otherwise.

| Reference element | Decision | Reason |
|---|---|---|
| <table or column, with `path:line`> | kept \| changed \| not taken | <does this feature read it?> |

## Delete strategy (D11)

| Model | Strategy | Archive / retention | Reason |
|---|---|---|---|
| `<Model>` | soft delete (`deleted_at`) | <rule> | <reason> |

## Data rules

- <invariant the DB enforces, for example a unique index, a foreign key, or a CHECK in the migration SQL>
