import { test, expect } from "bun:test";
import { idParamSchema, paginationQuerySchema } from "./index.ts";

test("idParamSchema accepts a valid uuid", () => {
  const r = idParamSchema.safeParse({ id: "3f2504e0-4f89-41d3-9a0c-0305e82c3301" });
  expect(r.success).toBe(true);
});

test("idParamSchema rejects a non-uuid", () => {
  const r = idParamSchema.safeParse({ id: "nope" });
  expect(r.success).toBe(false);
});

test("paginationQuerySchema applies defaults", () => {
  const r = paginationQuerySchema.parse({});
  expect(r).toEqual({ page: 1, pageSize: 20 });
});
