# <Module name> — Data

Source of truth after migration: the goose files in `apps/api/migrations/` and the sqlc queries in
`apps/api/internal/modules/<module>/queries.sql`. This file shows the tables and the decisions,
not every column type. Global ERD: `apps/api/docs/DATABASE.md`.

## Model

```mermaid
erDiagram
    LEAVE_REQUEST ||--o{ LEAVE_REQUEST_DAY : contains
    LEAVE_REQUEST {
        int id PK
        string slug
        string status
        datetime deleted_at
    }
```

## Tables

| Table | Purpose | Key constraints | Indexes | Migration file | Status |
|---|---|---|---|---|---|
| `<table>` | <purpose> | `UNIQUE (<a>, <b>)` | `CREATE INDEX ... (<a>, created_at)` | `apps/api/migrations/<NNNNN>_<name>.sql` | planned |

## Queries

| Query (sqlc name) | Used by | Notes (lock, join, page) | Status |
|---|---|---|---|
| `<QueryName>` | `service*.go` of the module | <note> | planned |

## Enums

| Database enum | Spec enum (`packages/contract/openapi/components/<module>.yaml`) | Values | Status |
|---|---|---|---|
| `<Enum>` | `<Enum>` | <values> | planned |

`bun run check:parity` fails when the two lists differ.

## Normalization

One row per new table (`backend-database/references/schema-design.md` §1). Name the reason of each
stored derived value.

| Table | Determinants | Check | Form |
|---|---|---|---|
| `leave_requests` | `id`, `slug` | <what each column depends on> | BCNF |

## Reference check

Only when another schema was a reference (`schema-design.md` §7). Delete this section otherwise.

| Reference element | Decision | Reason |
|---|---|---|
| <table or column, with `path:line`> | kept \| changed \| not taken | <does this feature read it?> |

## Delete strategy (D11)

| Table | Strategy | Archive / retention | Reason |
|---|---|---|---|
| `<table>` | soft delete (`deleted_at`) | <rule> | <reason> |

## Data rules

- <invariant the DB enforces, for example a unique index, a foreign key, or a CHECK in the goose SQL>
