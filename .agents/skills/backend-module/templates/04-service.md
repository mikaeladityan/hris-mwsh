# Template 04 — `<feature>.service.ts`

The service holds the business rules and every Prisma call (A04, A05). Functional exports, no
class. It never imports `hono`. Mutating functions take `actorEmail: string` (or an actor object
with `id` and `email` when the module needs the account id) as the last parameter (S10).

```ts
import prisma from "../../../config/prisma.js";
import { Prisma, type Supplier } from "@prisma/client";
import { GetPagination } from "../../../lib/utils/pagination.js";
import { normalizeSlug } from "../../../lib/utils/normalize-slug.js";
import { BadRequestError, NotFoundError } from "../../../lib/errors.js";
import { isPrismaNotFoundError, isPrismaUniqueErrorOn } from "../../../lib/prisma-errors.js";
import type { PaginatedResponse } from "../../../types/index.js";
import type { QuerySupplierDTO, RequestSupplierDTO, ResponseSupplierDTO } from "./supplier.schema.js";
import { enqueueSupplierSheetSync } from "./sheet/sheet.queue.js";

// ── Private helpers ── (template 03: SUPPLIER_SORT_KEYS, buildListWhere, buildOrderBy, mapResponse)

const supplierNotFound = () => new NotFoundError("Supplier tidak ditemukan");

/** Maps a unique violation to the field the user must change (E03). */
const mapDuplicate = (err: unknown): never => {
    if (isPrismaUniqueErrorOn(err, "code")) throw new BadRequestError("Code supplier sudah digunakan");
    if (isPrismaUniqueErrorOn(err, "phone")) throw new BadRequestError("Nomor telepon supplier sudah digunakan");
    if (isPrismaUniqueErrorOn(err, "slug")) throw new BadRequestError("Nama supplier sudah digunakan");
    throw err;
};

// ── Exported service functions ───────────────────────────────────────────────

/** Lists active (or trashed) suppliers with filters, sort, and offset pagination. */
export const list = async (query: QuerySupplierDTO): Promise<PaginatedResponse<ResponseSupplierDTO, QuerySupplierDTO>> => {
    const { skip, take } = GetPagination(Number(query.page ?? 1), Number(query.take ?? 25));
    const where = buildListWhere(query);
    const [items, total] = await Promise.all([
        prisma.supplier.findMany({ where, skip, take, orderBy: buildOrderBy(query) }),
        prisma.supplier.count({ where }),
    ]);
    return { items: items.map(mapResponse), total, page: Number(query.page ?? 1), take, query };
};

/** Returns one active supplier. Throws NotFoundError when missing or trashed. */
export const detail = async (slug: string): Promise<ResponseSupplierDTO> => {
    const row = await prisma.supplier.findUnique({ where: { slug } });
    if (!row || row.deleted_at !== null || row.is_fragrance) throw supplierNotFound();
    return mapResponse(row);
};

/** Creates a supplier. Throws BadRequestError on a duplicate code, phone, or name. */
export const create = async (data: RequestSupplierDTO, actorEmail: string): Promise<ResponseSupplierDTO> => {
    const slug = normalizeSlug(data.name);                        // server-computed identity (S10)
    const code = data.code?.toUpperCase() ?? (await buildCode(data.name));
    try {
        const row = await prisma.supplier.create({
            data: { ...data, code, slug, is_fragrance: false, updated_by: actorEmail },
        });
        void enqueueSupplierSheetSync({ action: "upsert", supplierId: row.id, slug: row.slug }); // best effort (C03, J02)
        return mapResponse(row);
    } catch (err: unknown) {
        return mapDuplicate(err);                                 // no pre-check SELECT (TOCTOU)
    }
};

/** Updates a supplier. The slug never changes. Throws NotFoundError or BadRequestError. */
export const update = async (slug: string, data: Partial<RequestSupplierDTO>, actorEmail: string): Promise<ResponseSupplierDTO> => {
    const { code, ...rest } = data;
    try {
        const updated = await prisma.supplier.updateMany({
            where: { slug, deleted_at: null, is_fragrance: false },  // guard in the write (D12)
            data: { ...rest, ...(code !== undefined && { code: code.toUpperCase() }), updated_by: actorEmail },
        });
        if (updated.count === 0) throw supplierNotFound();
    } catch (err: unknown) {
        if (err instanceof NotFoundError) throw err;
        mapDuplicate(err);
    }
    return detail(slug);
};

/** Moves a supplier to the trash. Throws NotFoundError, or BadRequestError when already trashed. */
export const softDelete = async (slug: string, actorEmail: string): Promise<{ deleted: boolean }> => {
    const existing = await prisma.supplier.findUnique({ where: { slug } });
    if (!existing || existing.is_fragrance) throw supplierNotFound();
    const result = await prisma.supplier.updateMany({
        where: { slug, deleted_at: null, is_fragrance: false },
        data: { deleted_at: new Date(), updated_by: actorEmail },
    });
    if (result.count === 0) throw new BadRequestError("Supplier sudah ada di trash");
    void enqueueSupplierSheetSync({ action: "delete", supplierId: existing.id, slug });
    return { deleted: true };
};
```

Rules this template shows:
- Name the input `data` so `prisma.x.update({ where, data })` reads naturally; Prisma skips
  `undefined` fields and writes `null` for an explicit clear.
- Two or more writes → one `prisma.$transaction(async (tx) => …)` (D03, R003). The example writes
  once per function, so it needs none.
- A state change is a conditional write with a `count` check (D12), not read-then-write.
- No `await` inside a loop over rows (D09). No external IO inside a transaction (D03).
- A best-effort side effect runs after the write with `void` (C03). A required side effect is a
  BullMQ job (`backend-jobs`).
- JSDoc line on every exported function that throws (G14).

## Document services (stock, money, status)

A function that posts stock, money, or a document adds, in this order (`reject.service.ts` is the
reference):

1. `idempotency_key` in the Request schema; `scope = \`${OPERATION}:${actor.id}\``;
   `requestHash = stockRequestHash({...})` (S11).
2. Replay check before any other check.
3. `prisma.$transaction`: document-number or row lock (D14) → replay check again → version and
   status checks (D12) → effect rows with the idempotency fields → change row (S02, S17).
4. `catch` → `resolveConcurrent` maps the unique race on (scope, key) to the winner's result.
5. The result carries `replayed: boolean` so the controller can return 200 instead of 201 for a replay.
