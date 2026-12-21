import { describe, expect, test } from "bun:test";
import { csvNumberMessage, parseCsvNumber } from "./csv-number.js";

describe("parseCsvNumber accepted cells (BR4)", () => {
  test("reads a comma as the decimal mark", () => {
    expect(parseCsvNumber("1,5")).toEqual({ ok: true, value: 1.5 });
  });

  test("reads a dot as the decimal mark", () => {
    expect(parseCsvNumber("1.5")).toEqual({ ok: true, value: 1.5 });
  });

  test("removes spaces at the start and the end", () => {
    expect(parseCsvNumber(" 2,5 ")).toEqual({ ok: true, value: 2.5 });
  });

  test("reads a plain integer without a thousands separator", () => {
    expect(parseCsvNumber("10000")).toEqual({ ok: true, value: 10000 });
  });

  test("reads an integer part of four digits with three decimals", () => {
    expect(parseCsvNumber("1000,500")).toEqual({ ok: true, value: 1000.5 });
  });

  test("reads a zero integer part with three decimals", () => {
    expect(parseCsvNumber("0,125")).toEqual({ ok: true, value: 0.125 });
  });

  test("keeps the sign", () => {
    expect(parseCsvNumber("-0,5")).toEqual({ ok: true, value: -0.5 });
  });

  test("reads a dot without an integer part", () => {
    expect(parseCsvNumber(".5")).toEqual({ ok: true, value: 0.5 });
  });

  test("reads a comma without an integer part", () => {
    expect(parseCsvNumber(",5")).toEqual({ ok: true, value: 0.5 });
  });

  test("reads a plus sign", () => {
    expect(parseCsvNumber("+5")).toEqual({ ok: true, value: 5 });
  });

  test("reads a negative zero as a plain zero", () => {
    expect(parseCsvNumber("-0")).toEqual({ ok: true, value: 0 });
  });

  test("reads a zero-padded integer part with three decimals as a decimal", () => {
    expect(parseCsvNumber("00,500")).toEqual({ ok: true, value: 0.5 });
  });

  test("reads a longer zero-padded integer part with three decimals as a decimal", () => {
    expect(parseCsvNumber("0001,500")).toEqual({ ok: true, value: 1.5 });
  });

  test("removes a tab before the digits", () => {
    expect(parseCsvNumber("\t5")).toEqual({ ok: true, value: 5 });
  });

  test("returns no value for an empty cell", () => {
    expect(parseCsvNumber("")).toEqual({ ok: true, value: undefined });
  });

  test("returns no value for a cell with spaces only", () => {
    expect(parseCsvNumber("   ")).toEqual({ ok: true, value: undefined });
  });
});

describe("parseCsvNumber invalid cells (BR5)", () => {
  test("refuses 1.500,25 (two separators)", () => {
    expect(parseCsvNumber("1.500,25")).toEqual({ ok: false, reason: "invalid" });
  });

  test("refuses 10,000.5 (two separators)", () => {
    expect(parseCsvNumber("10,000.5")).toEqual({ ok: false, reason: "invalid" });
  });

  test("refuses 1.000.000 (two separators)", () => {
    expect(parseCsvNumber("1.000.000")).toEqual({ ok: false, reason: "invalid" });
  });

  test("refuses a space inside the number", () => {
    expect(parseCsvNumber("1 000")).toEqual({ ok: false, reason: "invalid" });
  });

  test("refuses text", () => {
    expect(parseCsvNumber("abc")).toEqual({ ok: false, reason: "invalid" });
  });

  test("refuses exponent notation", () => {
    expect(parseCsvNumber("1e2")).toEqual({ ok: false, reason: "invalid" });
  });

  test("refuses hexadecimal notation", () => {
    expect(parseCsvNumber("0x10")).toEqual({ ok: false, reason: "invalid" });
  });

  test("refuses a separator without digits after it", () => {
    expect(parseCsvNumber("1,")).toEqual({ ok: false, reason: "invalid" });
  });

  test("refuses a dot without digits after it", () => {
    expect(parseCsvNumber("5.")).toEqual({ ok: false, reason: "invalid" });
  });

  test("refuses a tab inside the number", () => {
    expect(parseCsvNumber("1\t5")).toEqual({ ok: false, reason: "invalid" });
  });

  test("refuses 400 digits because the value is not finite", () => {
    expect(parseCsvNumber("9".repeat(400))).toEqual({ ok: false, reason: "invalid" });
  });
});

describe("parseCsvNumber ambiguous cells (BR8)", () => {
  test("refuses 1,500", () => {
    expect(parseCsvNumber("1,500")).toEqual({ ok: false, reason: "ambiguous" });
  });

  test("refuses 10.000", () => {
    expect(parseCsvNumber("10.000")).toEqual({ ok: false, reason: "ambiguous" });
  });

  test("refuses -999,999", () => {
    expect(parseCsvNumber("-999,999")).toEqual({ ok: false, reason: "ambiguous" });
  });

  test("refuses 999.999", () => {
    expect(parseCsvNumber("999.999")).toEqual({ ok: false, reason: "ambiguous" });
  });
});

describe("csvNumberMessage", () => {
  test("states BR4 for an invalid cell", () => {
    expect(csvNumberMessage("1.500,25", "invalid")).toBe(
      "Angka '1.500,25' tidak valid. Pakai koma atau titik untuk desimal, tanpa pemisah ribuan (contoh: 10000 atau 1,5).",
    );
  });

  test("names both readings of 10.000", () => {
    expect(csvNumberMessage("10.000", "ambiguous")).toBe("Angka '10.000' ambigu. Tulis 10000 atau 10.");
  });

  test("names both readings of 1,500", () => {
    expect(csvNumberMessage("1,500", "ambiguous")).toBe("Angka '1,500' ambigu. Tulis 1500 atau 1,5.");
  });

  test("does not suggest a decimal reading that is ambiguous again", () => {
    expect(csvNumberMessage("999.999", "ambiguous")).toBe("Angka '999.999' ambigu. Tulis 999999 atau 999.9990.");
  });

  test("keeps the sign in both readings of -999,999", () => {
    expect(csvNumberMessage("-999,999", "ambiguous")).toBe("Angka '-999,999' ambigu. Tulis -999999 atau -999,9990.");
  });

  test("trims the cell in the message", () => {
    expect(csvNumberMessage(" abc ", "invalid")).toContain("Angka 'abc' tidak valid.");
  });
});
