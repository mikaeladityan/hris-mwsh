# Template — `@hris/shared` import contract

Path: `packages/shared/src/<module>/<scope>/import/import.schema.ts`. Test next to it:
`import.schema.test.ts`. Replace `<X>`, `<x>`, and the columns. Source pattern:
`packages/shared/src/forecast/recipe/import/import.schema.ts` and
`packages/shared/src/suppliers/import/import.schema.ts`.

```ts
import { z } from "zod";

// Header map: one source for import AND export headers (export-csv round trip).
export const <X>_IMPORT_HEADERS = {
  slug: "SLUG",
  code: "CODE",
  name: "NAME",
} as const;

export const <X>_IMPORT_REQUIRED_HEADERS = [<X>_IMPORT_HEADERS.name] as const;

// Row schema: keys are the header strings. Cells arrive as strings. No z.coerce (H02).
export const <X>ImportRowSchema = z.object({
  [<X>_IMPORT_HEADERS.slug]: z.string().trim().max(255).optional(),
  [<X>_IMPORT_HEADERS.code]: z.string().trim().max(15).regex(/^[A-Z0-9-]+$/, "Code hanya huruf, angka, tanda hubung").optional(),
  [<X>_IMPORT_HEADERS.name]: z.string().trim().min(1, "Nama wajib diisi").max(100),
});
export type <X>ImportRowDTO = z.infer<typeof <X>ImportRowSchema>;

export const <X>ImportModeSchema = z.enum(["skip", "update"]);
export type <X>ImportModeDTO = z.infer<typeof <X>ImportModeSchema>;

export const <X>ImportStateSchema = z.enum(["queued", "active", "completed", "failed"]);
export type <X>ImportStateDTO = z.infer<typeof <X>ImportStateSchema>;

export const <X>ImportIssueSchema = z.object({
  row_number: z.number().int().min(2),          // row 1 is the header
  message: z.string(),
});

export const <X>ImportPreviewRowSchema = z.object({
  row_number: z.number().int().min(2),
  slug: z.string().nullable(),
  code: z.string().nullable(),
  name: z.string(),
  errors: z.array(z.string()),
  warnings: z.array(z.string()),
});
export type <X>ImportPreviewRowDTO = z.infer<typeof <X>ImportPreviewRowSchema>;

export const Response<X>ImportPreviewSchema = z.object({
  import_id: z.uuid(),
  total: z.number().int().nonnegative(),
  valid: z.number().int().nonnegative(),
  invalid: z.number().int().nonnegative(),
  rows: z.array(<X>ImportPreviewRowSchema),
});
export type Response<X>ImportPreviewDTO = z.infer<typeof Response<X>ImportPreviewSchema>;

export const Request<X>ImportSchema = z.object({
  import_id: z.uuid(),
  mode: <X>ImportModeSchema,
});
export type Request<X>ImportDTO = z.input<typeof Request<X>ImportSchema>;

export const Param<X>ImportSchema = z.object({ import_id: z.uuid() });
export type Param<X>ImportDTO = z.infer<typeof Param<X>ImportSchema>;

export const ResponseEnqueue<X>ImportSchema = z.object({
  import_id: z.uuid(),
  state: <X>ImportStateSchema,
});
export type ResponseEnqueue<X>ImportDTO = z.infer<typeof ResponseEnqueue<X>ImportSchema>;

export const Response<X>ImportResultSchema = z.object({
  import_id: z.uuid(),
  total: z.number().int().nonnegative(),
  created: z.number().int().nonnegative(),
  updated: z.number().int().nonnegative(),
  skipped: z.number().int().nonnegative(),
  issues: z.array(<X>ImportIssueSchema),
});
export type Response<X>ImportResultDTO = z.infer<typeof Response<X>ImportResultSchema>;

export const Response<X>ImportStatusSchema = z.object({
  import_id: z.uuid(),
  state: <X>ImportStateSchema,
  progress: z.number().min(0).max(100),
  attempts_made: z.number().int().nonnegative(),
  failed_reason: z.string().nullable(),
  result: Response<X>ImportResultSchema.nullable(),     // null until the first chunk or completion
});
export type Response<X>ImportStatusDTO = z.infer<typeof Response<X>ImportStatusSchema>;
```

Backend-only, in `apps/api/.../import/import.schema.ts` (not shared, J04):

```ts
export * from "@hris/shared/<module>/<scope>/import/import.schema";

export const <X>ImportJobPayloadSchema = z.object({
  import_id: z.uuid(),
  actor_email: z.string().email(),
  mode: <X>ImportModeSchema,
  payload_hash: z.string().length(64),
});
export type <X>ImportJobPayloadDTO = z.infer<typeof <X>ImportJobPayloadSchema>;
```

The permission key goes in `packages/shared/src/rbac/permissions.ts`, for example
`<scope>Import: { key: "<module>:<scope>:import", description: "Import CSV <scope>" }`.
