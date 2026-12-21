# Template 02 — Errors and the Shared Contract (Schemas + DTOs)

## Errors (in the service file)

ERP has no per-module error enum. A service throws `AppError` subclasses from
`src/lib/errors.ts` (E01). Repeated errors become module-private factories at the top of the
service, so every path uses the same message and code:

```ts
import { BadRequestError, ConflictError, NotFoundError } from "../../../lib/errors.js";

const supplierNotFound = () => new NotFoundError("Supplier tidak ditemukan");
const alreadyInTrash = () => new BadRequestError("Supplier sudah ada di trash");
const staleVersion = () => new ConflictError("Versi dokumen sudah berubah, muat ulang data", "STALE_VERSION");
```

- Messages are Indonesian and safe to show (E04).
- Pass a specific `code` when the frontend must react differently (`STALE_VERSION`,
  `IDEMPOTENCY_CONFLICT`, `STOCK_INSUFFICIENT`). Write the codes in the module's `api.md`.
- Map Prisma errors with `src/lib/prisma-errors.ts` (E03): duplicate → 400, not found → 404,
  FK RESTRICT → 409.

## The contract — `packages/shared/src/suppliers/supplier.schema.ts`

```ts
import { z } from "zod";
import { zDate, zQueryBool, zQueryNumber } from "../lib/boundary.js";
import { SupplierSource, SupplierCurrency } from "../enums.js";

// Request: every field a client may send. Server-computed fields (slug, updated_by, timestamps) are absent (S10).
export const RequestSupplierSchema = z.object({
  code: z.string().trim().max(15)
    .refine((value) => value === "" || /^[A-Za-z0-9-]+$/.test(value), { message: "Code hanya boleh huruf, angka, dan tanda hubung" })
    .transform((value) => value === "" ? undefined : value)
    .optional(),
  name: z.string().trim().min(1, "Nama supplier wajib diisi").max(100),
  country: z.string().trim().max(100).transform((value) => value === "" ? null : value).nullable().optional(),
  phone: z.string().trim().max(20).transform((value) => value === "" ? null : value).nullable().optional(),
  source: z.enum(SupplierSource).default("LOCAL"),
  currency: z.enum(SupplierCurrency).default("IDR"),
});
export type RequestSupplierDTO = z.input<typeof RequestSupplierSchema>;

// Response: one schema for detail and list items.
export const ResponseSupplierSchema = z.object({
  code: z.string(),
  name: z.string(),
  slug: z.string(),
  country: z.string().nullable(),
  phone: z.string().nullable(),
  source: z.enum(SupplierSource),
  currency: z.enum(SupplierCurrency),
  updated_by: z.string().nullable(),
  deleted_at: zDate.nullable(),
  created_at: zDate,
  updated_at: zDate,
});
export type ResponseSupplierDTO = z.infer<typeof ResponseSupplierSchema>;

export const SUPPLIER_SORT_KEYS = ["name", "country", "updated_at", "created_at"] as const;

// Query: URL strings → validated values through the boundary helpers (no z.coerce, R009).
export const QuerySupplierSchema = z.object({
  page: zQueryNumber.pipe(z.number().int().positive()).default(1).optional(),
  take: zQueryNumber.pipe(z.number().int().positive().max(500)).default(25).optional(),
  search: z.string().trim().optional(),
  source: z.enum(SupplierSource).optional(),
  sortBy: z.enum(SUPPLIER_SORT_KEYS).default("updated_at").optional(),
  sortOrder: z.enum(["asc", "desc"]).default("desc").optional(),
  trash: zQueryBool.optional(),
});
export type QuerySupplierDTO = z.infer<typeof QuerySupplierSchema>;

// Param: used by the route only.
export const ParamSupplierSchema = z.object({
  slug: z.string().trim().min(1, "Slug supplier tidak valid"),
});
export type ParamSupplierDTO = z.infer<typeof ParamSupplierSchema>;
```

Rules (H01, H02):
- Base pairs. No mechanical derivative: no exported `RequestSupplierSchema.partial()` copy, no
  exported `Partial<…>` type. The route uses `RequestSupplierSchema.partial()` inline; the service
  takes `Partial<RequestSupplierDTO>`.
- Export a `Request<F><Action>Schema` + DTO only for a real shape difference: a create-only
  field, a required `version` on update, or a different default or refine
  (`backend-dev-flow/references/rules/api.md` → H01). Supplier has none, so it has no such schema.
- `z.input<>` for the Request DTO; `z.infer<>` for Response, Query, Param.
- Enums from `../enums.js`; never inline arrays, never `@prisma/client`.
- A list returns `PaginatedResponse<ResponseSupplierDTO, QuerySupplierDTO>` (from `@hris/shared`). No list schema.
- Booleans in a query use `zQueryBool`; numbers use `zQueryNumber.pipe(...)`; dates use `zDate`.
  (The real supplier schema has an older local `queryBool` preprocess; new code uses `zQueryBool`.)
- Add schema tests next to the file (`supplier.schema.test.ts` style) for boundary cases: empty
  string to `null`, max lengths, invalid enum, query numbers.

## The BE re-export — `apps/api/src/modules/application/suppliers/supplier.schema.ts`

```ts
export * from "@hris/shared/suppliers/supplier.schema";
```

Add only BE-internal schemas below the re-export: BullMQ job payloads, CSV sanitizers, export
column constants. Never a wire schema.

## Wire mapping in the service

```ts
const mapResponse = (row: Supplier): ResponseSupplierDTO => ({
    code: row.code,
    name: row.name,
    slug: row.slug,
    country: row.country,
    phone: row.phone,
    source: row.source,
    currency: row.currency,
    updated_by: row.updated_by,
    deleted_at: row.deleted_at,
    created_at: row.created_at,
    updated_at: row.updated_at,
});
```

The mapper drops internal columns (`id`, `is_fragrance`) (H04). Convert `Decimal` fields
deliberately when the DTO declares a number.
