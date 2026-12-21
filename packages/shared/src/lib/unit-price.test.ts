import { describe, expect, test } from "bun:test";
import { UnitPriceSchema } from "./unit-price.js";

describe("UnitPriceSchema", () => {
  test("accepts zero and up to 4 decimals", () => {
    for (const value of [0, 0.0001, 0.0035, 12.5, 45_000.1234, 1_000_000_000]) expect(UnitPriceSchema.safeParse(value).success).toBe(true);
  });
  test("rejects a 5th decimal, negatives, above the cap and non-finite values", () => {
    for (const value of [0.00001, 1.23456, -0.01, 1_000_000_000.01, Number.POSITIVE_INFINITY]) expect(UnitPriceSchema.safeParse(value).success).toBe(false);
    expect(UnitPriceSchema.safeParse(1.23456).error?.issues[0]?.message).toBe("Maksimal 4 angka desimal");
  });
});
