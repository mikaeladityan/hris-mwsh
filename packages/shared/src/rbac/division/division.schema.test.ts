import { describe, expect, test } from "bun:test";
import { QueryDivisionSchema, RequestDivisionSchema, ResponseDivisionTreeNodeSchema } from "./division.schema.ts";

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

describe("ResponseDivisionTreeNodeSchema", () => {
  test("parses nested children", () => {
    const node = ResponseDivisionTreeNodeSchema.parse({
      id: "a", name: "Supply Chain", slug: "supply-chain", parent_id: null, roles: [],
      children: [{ id: "b", name: "PPIC", slug: "ppic", parent_id: "a", roles: [], children: [] }],
    });
    expect(node.children[0]?.name).toBe("PPIC");
  });
});

describe("QueryDivisionSchema visibility", () => {
    test("defaults to active Divisions only", () => {
        expect(QueryDivisionSchema.parse({}).visibility).toBe("active");
    });

    test("accepts hidden and all", () => {
        expect(QueryDivisionSchema.parse({ visibility: "hidden" }).visibility).toBe("hidden");
        expect(QueryDivisionSchema.parse({ visibility: "all" }).visibility).toBe("all");
    });

    test("rejects an unknown visibility with an Indonesian message", () => {
        const result = QueryDivisionSchema.safeParse({ visibility: "deleted" });
        expect(result.success).toBe(false);
        expect(result.error?.issues[0]?.message).toBe("Filter visibilitas tidak valid");
    });
});
