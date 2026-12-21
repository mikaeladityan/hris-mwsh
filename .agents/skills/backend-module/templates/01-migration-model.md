# Template 01 — Prisma Model and Migration

Example: `Supplier`, master data with **soft delete** (D11) and a slug identity. For a hard-delete
model, drop `deleted_at`, its indexes, and the restore and clean-trash endpoints. For a
never-delete model (posted documents), also drop the delete endpoint and use a status column, a
`version` column, and a reversal relation instead (S13, D12).

## `apps/api/prisma/schema.prisma`

```prisma
enum SupplierSource {
  LOCAL
  IMPORT
}

enum SupplierCurrency {
  IDR
  USD
  CNY
  EUR
  JPY
}

model Supplier {
  id           Int              @id @default(autoincrement())
  code         String           @unique @db.VarChar(15)     // business code, user-visible
  name         String           @db.VarChar(100)
  slug         String           @unique                     // public identity; set once at create
  addresses    String?
  country      String?          @db.VarChar(100)
  phone        String?          @unique @db.VarChar(20)
  source       SupplierSource   @default(LOCAL)
  currency     SupplierCurrency @default(IDR)
  is_fragrance Boolean          @default(false)
  updated_by   String?                                      // actor email (S10)
  deleted_at   DateTime?                                    // soft delete (D11)
  created_at   DateTime         @default(now())
  updated_at   DateTime         @updatedAt

  purchase_orders PurchaseOrder[]

  // One index per list filter and sort key (D02); soft-delete lists lead with deleted_at.
  @@index([name])
  @@index([updated_at])
  @@index([deleted_at])
  @@index([deleted_at, updated_at])
  @@index([deleted_at, name])
  @@index([is_fragrance, deleted_at, updated_at])
  @@index([source, name], where: raw("is_fragrance = false AND deleted_at IS NULL"), map: "suppliers_general_active_source_name_idx")
  @@map("suppliers")
}
```

Rules:
- Every enum used on the wire gets the same values in `packages/shared/src/enums.ts` (D06):
  `export const SupplierSource = ["LOCAL", "IMPORT"] as const;`.
- Money, rates, and quantities: `Decimal @db.Decimal(p, s)` (D07).
- A child model indexes its FK: `supplier_id Int` + `@@index([supplier_id])`, and uses
  `onDelete: Restrict` when history depends on the parent.
- Name every partial and GIN index with `map:`.
- `Supplier` shows the older index shape and has no retention job (D11 backlog). A NEW soft-delete
  model uses a partial index `where: raw("deleted_at IS NULL")` per list query and adds a
  `<Model>Archive` model and a retention job (`backend-database` → `references/soft-delete.md` §6).

## Migration

```bash
cd apps/api
bunx prisma migrate dev --name create_suppliers
```

Prisma writes `prisma/migrations/<timestamp>_create_suppliers/migration.sql`. Read it before you
commit: check that it creates exactly what you intended and drops nothing. Today every
`migrate dev` proposes `DROP INDEX` for `supplier_materials_one_preferred_per_rm` and
`units_name_trgm_idx`. Delete those lines (`backend-database` → Migration workflow).

Constraints the schema language cannot express go in a `--create-only` migration:

```bash
bunx prisma migrate dev --create-only --name add_supplier_checks
```

```sql
-- prisma/migrations/<timestamp>_add_supplier_checks/migration.sql
ALTER TABLE "suppliers" ADD CONSTRAINT "suppliers_code_format_check" CHECK ("code" ~ '^[A-Z0-9-]+$');
```

```bash
bunx prisma migrate dev          # applies it
bunx prisma generate             # if migrate dev did not already
```

The `CHECK` constraints repeat the zod validation on purpose. The database is the last line of
defense for data written by imports, workers, and future code paths (D13).

## Delete strategy note

Write the strategy in `docs/modules/<module>/data.md`:
`Supplier — soft delete (trash, restore, clean trash with supplier:delete)`.
