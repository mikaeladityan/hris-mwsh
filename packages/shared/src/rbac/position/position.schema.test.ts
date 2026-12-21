import { describe, expect, test } from "bun:test";
import { RequestPositionSchema, toRequestPosition } from "./position.schema.ts";

describe("RequestPositionSchema", () => {
  test("trims the name and defaults nothing for is_cross_division", () => {
    expect(RequestPositionSchema.parse({ name: "  Manager " })).toEqual({ name: "Manager" });
  });
});

describe("toRequestPosition", () => {
  test("builds the generated request from the parsed form", () => {
    const values = RequestPositionSchema.parse({ name: " Lead ", is_cross_division: true });
    expect(toRequestPosition(values)).toEqual({ name: "Lead", is_cross_division: true });
  });
});
