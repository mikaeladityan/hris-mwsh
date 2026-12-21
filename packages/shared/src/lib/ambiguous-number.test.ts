import { describe, expect, test } from "bun:test";
import { isAmbiguousNumberText } from "./ambiguous-number.js";

describe("isAmbiguousNumberText", () => {
  test("a dot before groups of three digits is ambiguous (thousands dot or decimal)", () => {
    for (const value of ["1.000", "1.580", "12.345.678", " 10.000 "]) expect(isAmbiguousNumberText(value)).toBe(true);
  });

  test("a comma that is not a thousands comma is ambiguous (decimal comma)", () => {
    for (const value of ["12,5", "12,50", "0,5", "1,5800", "1.234,56"]) expect(isAmbiguousNumberText(value)).toBe(true);
  });

  test("plain numbers, decimals, and thousands commas are not ambiguous", () => {
    for (const value of ["0", "1580", "1.58", "1.5", "12.3456", "1,580", "12,345,678", "1,580.25", ""]) {
      expect(isAmbiguousNumberText(value)).toBe(false);
    }
  });

  test("a value that is not text is not ambiguous", () => {
    for (const value of [1.58, 1000, null, undefined]) expect(isAmbiguousNumberText(value)).toBe(false);
  });
});
