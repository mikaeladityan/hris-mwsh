import { z } from "zod";

const total = () => z.number().int().min(0);
const pageNumber = () => z.number().int().min(1);

type PagedShape<I extends z.ZodType> = {
  items: z.ZodArray<I>;
  total: z.ZodNumber;
  page: z.ZodNumber;
  take: z.ZodNumber;
};

/**
 * The one runtime schema of a paged list response (H01, ADR 0022).
 * `zPaginated(item)` is `{ items, total, page, take }`.
 * `zPaginated(item, query)` adds the echoed `query`.
 * The object is not strict. Derive a list with other fields through `.extend()` and `.strict()`.
 */
export function zPaginated<I extends z.ZodType>(item: I): z.ZodObject<PagedShape<I>>;
export function zPaginated<I extends z.ZodType, Q extends z.ZodType>(
  item: I,
  query: Q,
): z.ZodObject<PagedShape<I> & { query: Q }>;
export function zPaginated(item: z.ZodType, query?: z.ZodType): z.ZodObject<z.ZodRawShape> {
  const shape = { items: z.array(item), total: total(), page: pageNumber(), take: pageNumber() };
  return z.object(query ? { ...shape, query } : shape);
}
