# Template 01 — Prisma Model and Migration

Example: `Employee`, master data with **soft delete** (D11) and a slug identity. The example is a
pattern, not an existing module. For a hard-delete model, drop `deleted_at`, its indexes, and the
restore and clean-trash endpoints. For a never-delete model (posted documents), also drop the
delete endpoint and use a status column, a `version` column, and a reversal relation instead
(S13, D12).

## `apps/api/prisma/schema.prisma`

```prisma
enum EmploymentType {
  PERMANENT
  CONTRACT
}

model Employee {
  id              String         @id @default(uuid())
  code            String         @unique @db.VarChar(15)     // employee number, user-visible
  name            String         @db.VarChar(100)
  slug            String         @unique                     // public identity; set once at create
  address         String?
  nationality     String?        @db.VarChar(100)
  phone           String?        @unique @db.VarChar(20)
  employment_type EmploymentType @default(PERMANENT)
  updated_by      String?                                    // actor email (S10)
  deleted_at      DateTime?                                  // soft delete (D11)
  created_at      DateTime       @default(now())
  updated_at      DateTime       @updatedAt

  contracts EmploymentContract[]

  // One index per list filter and sort key (D02); soft-delete lists use a partial index.
  @@index([name], where: raw("deleted_at IS NULL"), map: "employees_active_name_idx")
  @@index([updated_at], where: raw("deleted_at IS NULL"), map: "employees_active_updated_at_idx")
  @@index([employment_type, name], where: raw("deleted_at IS NULL"), map: "employees_active_type_name_idx")
  @@index([deleted_at, updated_at])
  @@map("employees")
}
```

Rules:
- Every enum used on the wire gets the same values in `packages/shared/src/enums.ts` (D06):
  `export const EmploymentType = ["PERMANENT", "CONTRACT"] as const;`.
- Money, rates, and quantities: `Decimal @db.Decimal(p, s)` (D07).
- A child model indexes its FK: `employee_id String` + `@@index([employee_id])`, and uses
  `onDelete: Restrict` when history depends on the parent.
- Name every partial and GIN index with `map:`.
- A new soft-delete model uses a partial index `where: raw("deleted_at IS NULL")` per list query.
  It adds a `<Model>Archive` model and a retention job (`backend-database` → `references/soft-delete.md` §6).

## Migration

```bash
cd apps/api
bunx prisma migrate dev --name create_employees
```

Prisma writes `prisma/migrations/<timestamp>_create_employees/migration.sql`. Read it before you
commit: check that it creates exactly what you intended and drops nothing. When `migrate dev`
proposes a `DROP INDEX` for an index that only migration SQL declares, delete those lines
(`backend-database` → Migration workflow).

Constraints the schema language cannot express go in a `--create-only` migration:

```bash
bunx prisma migrate dev --create-only --name add_employee_checks
```

```sql
-- prisma/migrations/<timestamp>_add_employee_checks/migration.sql
ALTER TABLE "employees" ADD CONSTRAINT "employees_code_format_check" CHECK ("code" ~ '^[A-Z0-9-]+$');
```

```bash
bunx prisma migrate dev          # applies it
bunx prisma generate             # if migrate dev did not already
```

The `CHECK` constraints repeat the zod validation on purpose. The database is the last line of
defense for data written by imports, workers, and future code paths (D13).

## Delete strategy note

Write the strategy in `docs/modules/<module>/data.md`:
`Employee — soft delete (trash, restore, clean trash with employee:delete)`.
