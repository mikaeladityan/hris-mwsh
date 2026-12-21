import { describe, expect, test } from "bun:test";
import { RequestDivisionSchema, toRequestDivision } from "./division.schema.ts";

describe("RequestDivisionSchema", () => {
  test("trims the name and strips an unknown slug", () => {
    expect(
      RequestDivisionSchema.parse({
        name: "  Operasional  ",
        slug: "manual",
      }),
    ).toEqual({ name: "Operasional" });
  });

  test.each(["   ", "!!!", "---"])(
    "rejects a name that normalizes to an empty slug: %j",
    (name) => {
      expect(RequestDivisionSchema.safeParse({ name }).success).toBe(false);
    },
  );

  test("accepts a name with slug-safe alphanumeric content", () => {
    expect(
      RequestDivisionSchema.safeParse({ name: "Operasional & Produksi" })
        .success,
    ).toBe(true);
  });
});

describe("RequestDivisionSchema parent_id", () => {
  const ID = "11111111-1111-4111-8111-111111111111";
  test("accepts a GUID, null, or no parent", () => {
    expect(RequestDivisionSchema.parse({ name: "IC", parent_id: ID })).toEqual({ name: "IC", parent_id: ID });
    expect(RequestDivisionSchema.parse({ name: "IC", parent_id: null })).toEqual({ name: "IC", parent_id: null });
    expect(RequestDivisionSchema.parse({ name: "IC" })).toEqual({ name: "IC" });
    expect(RequestDivisionSchema.safeParse({ name: "IC", parent_id: "x" }).success).toBe(false);
  });
});

describe("toRequestDivision", () => {
  test("builds the generated request and leaves no form-only field", () => {
    const values = RequestDivisionSchema.parse({ name: " IC ", parent_id: null });
    expect(toRequestDivision(values)).toEqual({ name: "IC", parent_id: null });
  });

  test("keeps a parent GUID", () => {
    const parent = "11111111-1111-4111-8111-111111111111";
    expect(toRequestDivision(RequestDivisionSchema.parse({ name: "IC", parent_id: parent }))).toEqual({ name: "IC", parent_id: parent });
  });
});
