import { describe, expect, test } from "bun:test";
import { hasMaxDecimals } from "./decimal.js";

// Deterministic LCG so the sweep is reproducible.
const seeded = (seed: number) => () => {
  seed = (seed * 1103515245 + 12345) % 2147483648;
  return seed / 2147483648;
};

describe("hasMaxDecimals", () => {
  test("accepts valid 2-decimal values of 10,000,000 or more (#144)", () => {
    for (const value of [8456892.37, 163170507.45, 564111902.18, 999999999.99]) expect(hasMaxDecimals(2)(value)).toBe(true);
  });
  test("accepts valid 4- and 6-decimal values that the scaled epsilon rejected", () => {
    expect(hasMaxDecimals(4)(699016852.0212)).toBe(true);
    expect(hasMaxDecimals(6)(539845.180138)).toBe(true);
  });
  test("rejects one decimal too many", () => {
    for (const value of [1.005, 3.255, 0.001, 12_345_678.901]) expect(hasMaxDecimals(2)(value)).toBe(false);
    expect(hasMaxDecimals(4)(1.23456)).toBe(false);
    expect(hasMaxDecimals(6)(1.0000001)).toBe(false);
  });
  test("accepts every n / 100 up to 1,000,000,000 in a seeded sweep", () => {
    const next = seeded(42);
    const rejected: number[] = [];
    for (let i = 0; i < 20_000; i += 1) {
      const value = Math.floor(next() * 100_000_000_000) / 100;
      if (!hasMaxDecimals(2)(value)) rejected.push(value);
    }
    expect(rejected).toEqual([]);
  });
});
