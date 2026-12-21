import { describe, expect, test } from "bun:test";
import { z } from "zod";
import { sanitizeNumber } from "./sanitize-number.js";

const required = z.preprocess(sanitizeNumber, z.number());
const optionalWithDefault = z.preprocess(sanitizeNumber, z.number().min(0).optional().default(0));

const messages = (schema: z.ZodType, value: unknown): string[] => {
  const result = schema.safeParse(value);
  return result.success ? [] : result.error.issues.map((issue) => issue.message);
};

describe("sanitizeNumber", () => {
  test("reads a comma and a dot as the decimal mark (BR4)", () => {
    expect(required.parse("1,5")).toBe(1.5);
    expect(required.parse("1.5")).toBe(1.5);
    expect(required.parse("-.5")).toBe(-0.5);
  });

  test("removes spaces at the start and the end (BR4)", () => {
    expect(required.parse(" 2,5 ")).toBe(2.5);
  });

  test("passes a number through", () => {
    expect(required.parse(25)).toBe(25);
  });

  test("treats a blank cell as no value", () => {
    expect(optionalWithDefault.parse("")).toBe(0);
    expect(optionalWithDefault.parse("   ")).toBe(0);
    expect(optionalWithDefault.parse(undefined)).toBe(0);
    expect(optionalWithDefault.parse(null)).toBe(0);
  });

  test("refuses English thousands with one issue that states BR4 (BR5)", () => {
    const result = messages(required, " 1,250.50 ");
    expect(result).toHaveLength(1);
    expect(result[0]).toContain("Angka '1,250.50' tidak valid");
    expect(result[0]).toContain("tanpa pemisah ribuan");
  });

  test("refuses a space inside the number (BR5)", () => {
    expect(messages(required, "1 000")).toEqual([
      "Angka '1 000' tidak valid. Pakai koma atau titik untuk desimal, tanpa pemisah ribuan (contoh: 10000 atau 1,5).",
    ]);
  });

  test("refuses an ambiguous cell with both readings in one issue (BR8)", () => {
    expect(messages(required, "10.000")).toEqual(["Angka '10.000' ambigu. Tulis 10000 atau 10."]);
  });

  test("refuses non-decimal numeric notation", () => {
    for (const value of ["0x10", "1e2", "abc"]) {
      expect(messages(required, value)).toHaveLength(1);
    }
  });

  test("an optional column refuses bad text and does not fall back to the default", () => {
    expect(optionalWithDefault.safeParse("abc").success).toBe(false);
    expect(messages(optionalWithDefault, "abc")).toHaveLength(1);
    expect(optionalWithDefault.safeParse("1,500").success).toBe(false);
  });

  test("a refusal adds one issue and returns z.NEVER when called directly", () => {
    const issues: unknown[] = [];
    const ctx = { addIssue: (issue: unknown) => void issues.push(issue), issues } as unknown as z.core.$RefinementCtx;
    expect(sanitizeNumber("abc", ctx)).toBe(z.NEVER);
    expect(issues).toHaveLength(1);
  });
});
