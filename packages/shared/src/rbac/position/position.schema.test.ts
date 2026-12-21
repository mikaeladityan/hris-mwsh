import { describe, expect, test } from "bun:test";
import { QueryPositionSchema, RequestPositionOrderSchema, RequestPositionSchema } from "./position.schema.ts";

const A = "11111111-1111-4111-8111-111111111111";
const B = "22222222-2222-4222-8222-222222222222";

describe("RequestPositionSchema", () => {
  test("trims the name and defaults nothing for is_cross_division", () => {
    expect(RequestPositionSchema.parse({ name: "  Manager " })).toEqual({ name: "Manager" });
  });
});

describe("RequestPositionOrderSchema", () => {
  test("accepts unique GUIDs", () => {
    expect(RequestPositionOrderSchema.parse({ ids: [A, B] })).toEqual({ ids: [A, B] });
  });
  test("rejects duplicates and an empty list", () => {
    expect(RequestPositionOrderSchema.safeParse({ ids: [A, A] }).success).toBe(false);
    expect(RequestPositionOrderSchema.safeParse({ ids: [] }).success).toBe(false);
  });
});

describe("QueryPositionSchema", () => {
  test("reads include_system from a URL string", () => {
    expect(QueryPositionSchema.parse({ include_system: "true" })).toEqual({ include_system: true });
    expect(QueryPositionSchema.safeParse({ include_system: "yes" }).success).toBe(false);
  });
});
