import { describe, expect, test } from "bun:test";
import { z } from "zod";
import type { PaginatedResponse } from "../types.js";
import { zPaginated } from "./paginated.js";

const Item = z.object({ id: z.number().int(), name: z.string() });
const Query = z.object({ search: z.string().optional() });

const page = { items: [{ id: 1, name: "a" }], total: 1, page: 1, take: 10 };

describe("zPaginated(item, query)", () => {
  const Schema = zPaginated(Item, Query);

  test("parses a valid page and keeps query", () => {
    const parsed = Schema.parse({ ...page, query: { search: "a" } });
    expect(parsed.items).toEqual([{ id: 1, name: "a" }]);
    expect(parsed.query).toEqual({ search: "a" });
  });

  test("requires query", () => {
    expect(Schema.safeParse(page).success).toBe(false);
  });

  test("accepts an empty page with total 0", () => {
    expect(Schema.safeParse({ items: [], total: 0, page: 1, take: 10, query: {} }).success).toBe(true);
  });

  test("rejects page 0, take 0, total -1, and a non-integer page", () => {
    const base = { ...page, query: {} };
    expect(Schema.safeParse({ ...base, page: 0 }).success).toBe(false);
    expect(Schema.safeParse({ ...base, take: 0 }).success).toBe(false);
    expect(Schema.safeParse({ ...base, total: -1 }).success).toBe(false);
    expect(Schema.safeParse({ ...base, page: 1.5 }).success).toBe(false);
  });

  test("rejects an item that does not match the item schema", () => {
    expect(Schema.safeParse({ ...page, items: [{ id: "x" }], query: {} }).success).toBe(false);
  });

  test("strips an unknown key (not strict)", () => {
    const parsed = Schema.parse({ ...page, query: {}, extra: 1 });
    expect("extra" in parsed).toBe(false);
  });
});

describe("zPaginated(item)", () => {
  const Schema = zPaginated(Item);

  test("parses a valid page and has no query key", () => {
    const parsed = Schema.parse({ ...page, query: { search: "a" } });
    expect(parsed).toEqual(page);
    expect("query" in parsed).toBe(false);
    expect("query" in Schema.shape).toBe(false);
  });

  test("rejects page 0, take 0, total -1, and a non-integer page", () => {
    expect(Schema.safeParse({ ...page, page: 0 }).success).toBe(false);
    expect(Schema.safeParse({ ...page, take: 0 }).success).toBe(false);
    expect(Schema.safeParse({ ...page, total: -1 }).success).toBe(false);
    expect(Schema.safeParse({ ...page, page: 1.5 }).success).toBe(false);
  });
});

describe("derivations of zPaginated", () => {
  test(".extend() adds a field and can cap take", () => {
    const Schema = zPaginated(Item, Query).extend({
      period_finalized: z.boolean(),
      take: z.number().int().min(1).max(100),
    });
    const input = { ...page, query: {}, period_finalized: true };
    expect(Schema.safeParse(input).success).toBe(true);
    expect(Schema.safeParse({ ...input, take: 101 }).success).toBe(false);
    expect(Schema.safeParse({ ...page, query: {} }).success).toBe(false);
  });

  test(".strict() rejects an unknown key", () => {
    const Schema = zPaginated(Item).strict();
    expect(Schema.safeParse(page).success).toBe(true);
    expect(Schema.safeParse({ ...page, extra: 1 }).success).toBe(false);
  });
});

describe("types", () => {
  test("z.infer of zPaginated(item, query) fits PaginatedResponse (AC4)", () => {
    const Schema = zPaginated(Item, Query);
    const parsed: z.infer<typeof Schema> = Schema.parse({ ...page, query: {} });
    // `tsc --noEmit` checks this assignment.
    const asType: PaginatedResponse<z.infer<typeof Item>, z.infer<typeof Query>> = parsed;
    expect(asType.total).toBe(1);
  });

  test("z.infer of an extended schema still fits PaginatedResponse", () => {
    const Schema = zPaginated(Item, Query).extend({ period_finalized: z.boolean() });
    const parsed: z.infer<typeof Schema> = Schema.parse({ ...page, query: {}, period_finalized: false });
    const asType: PaginatedResponse<z.infer<typeof Item>, z.infer<typeof Query>> = parsed;
    expect(asType.items).toHaveLength(1);
  });
});
