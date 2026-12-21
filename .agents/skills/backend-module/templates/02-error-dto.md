# Template 02 — Errors and the Shared Contract (Schemas + DTOs)

## Errors (in the service file)

HRIS has no per-module error enum. A service throws `AppError` subclasses from
`src/lib/errors.ts` (E01). Repeated errors become module-private factories at the top of the
service, so every path uses the same message and code:

```ts
import { BadRequestError, ConflictError, NotFoundError } from "../../../lib/errors.js";

const employeeNotFound = () => new NotFoundError("Karyawan tidak ditemukan");
const alreadyInTrash = () => new BadRequestError("Karyawan sudah ada di trash");
const staleVersion = () => new ConflictError("Versi dokumen sudah berubah, muat ulang data", "STALE_VERSION");
```

- Messages are Indonesian and safe to show (E04).
- Pass a specific `code` when the frontend must react differently (`STALE_VERSION`,
  `IDEMPOTENCY_CONFLICT`). Write the codes in the module's `api.md`.
- Map Prisma errors with `src/lib/prisma-errors.ts` (E03): duplicate → 400, not found → 404,
  FK RESTRICT → 409.

## The contract — `packages/shared/src/<module>/<feature>.schema.ts`

```ts
// packages/shared/src/employee/employee.schema.ts
import { z } from "zod";
import { zDate, zQueryBool, zQueryNumber } from "../lib/boundary.js";
import { EmploymentType } from "../enums.js";

// Request: every field a client may send. Server-computed fields (slug, updated_by, timestamps) are absent (S10).
export const RequestEmployeeSchema = z.object({
  code: z.string().trim().max(15)
    .refine((value) => value === "" || /^[A-Za-z0-9-]+$/.test(value), { message: "Nomor karyawan hanya boleh huruf, angka, dan tanda hubung" })
    .transform((value) => value === "" ? undefined : value)
    .optional(),
  name: z.string().trim().min(1, "Nama karyawan wajib diisi").max(100),
  nationality: z.string().trim().max(100).transform((value) => value === "" ? null : value).nullable().optional(),
  phone: z.string().trim().max(20).transform((value) => value === "" ? null : value).nullable().optional(),
  employment_type: z.enum(EmploymentType).default("PERMANENT"),
});
export type RequestEmployeeDTO = z.input<typeof RequestEmployeeSchema>;

// Response: one schema for detail and list items.
export const ResponseEmployeeSchema = z.object({
  code: z.string(),
  name: z.string(),
  slug: z.string(),
  nationality: z.string().nullable(),
  phone: z.string().nullable(),
  employment_type: z.enum(EmploymentType),
  updated_by: z.string().nullable(),
  deleted_at: zDate.nullable(),
  created_at: zDate,
  updated_at: zDate,
});
export type ResponseEmployeeDTO = z.infer<typeof ResponseEmployeeSchema>;

export const EMPLOYEE_SORT_KEYS = ["name", "nationality", "updated_at", "created_at"] as const;

// Query: URL strings → validated values through the boundary helpers (no z.coerce, R009).
export const QueryEmployeeSchema = z.object({
  page: zQueryNumber.pipe(z.number().int().positive()).default(1).optional(),
  take: zQueryNumber.pipe(z.number().int().positive().max(500)).default(25).optional(),
  search: z.string().trim().optional(),
  employment_type: z.enum(EmploymentType).optional(),
  sortBy: z.enum(EMPLOYEE_SORT_KEYS).default("updated_at").optional(),
  sortOrder: z.enum(["asc", "desc"]).default("desc").optional(),
  trash: zQueryBool.optional(),
});
export type QueryEmployeeDTO = z.infer<typeof QueryEmployeeSchema>;

// Param: used by the route only.
export const ParamEmployeeSchema = z.object({
  slug: z.string().trim().min(1, "Slug karyawan tidak valid"),
});
export type ParamEmployeeDTO = z.infer<typeof ParamEmployeeSchema>;
```

Rules (H01, H02):
- Base pairs. No mechanical derivative: no exported `RequestEmployeeSchema.partial()` copy, no
  exported `Partial<…>` type. The route uses `RequestEmployeeSchema.partial()` inline; the service
  takes `Partial<RequestEmployeeDTO>`.
- Export a `Request<F><Action>Schema` + DTO only for a real shape difference: a create-only
  field, a required `version` on update, or a different default or refine
  (`backend-dev-flow/references/rules/api.md` → H01). The example has none, so it has no such schema.
- `z.input<>` for the Request DTO; `z.infer<>` for Response, Query, Param.
- Enums from `../enums.js`; never inline arrays, never `@prisma/client`.
- A list returns `PaginatedResponse<ResponseEmployeeDTO, QueryEmployeeDTO>` (from `@hris/shared`). No list schema.
- Booleans in a query use `zQueryBool`; numbers use `zQueryNumber.pipe(...)`; dates use `zDate`.
- Add schema tests next to the file (`<feature>.schema.test.ts`) for boundary cases: empty
  string to `null`, max lengths, invalid enum, query numbers.

## The BE re-export — `apps/api/src/modules/application/<module>/<feature>.schema.ts`

```ts
export * from "@hris/shared/employee/employee.schema";
```

Add only BE-internal schemas below the re-export: BullMQ job payloads, CSV sanitizers, export
column constants. Never a wire schema.

## Wire mapping in the service

```ts
const mapResponse = (row: Employee): ResponseEmployeeDTO => ({
    code: row.code,
    name: row.name,
    slug: row.slug,
    nationality: row.nationality,
    phone: row.phone,
    employment_type: row.employment_type,
    updated_by: row.updated_by,
    deleted_at: row.deleted_at,
    created_at: row.created_at,
    updated_at: row.updated_at,
});
```

The mapper drops internal columns (`id`, `address` when the DTO does not declare it) (H04).
Convert `Decimal` fields deliberately when the DTO declares a number.
