import { describe, expect, test } from "bun:test";
import { escapeSpreadsheetFormula, startsWithSpreadsheetFormula } from "./spreadsheet-formula.js";

describe("startsWithSpreadsheetFormula", () => {
  test("flags text that a spreadsheet reads as a formula", () => {
    for (const value of ["=1+1", "+SUM(A1)", "-2+3", "@cmd", "'=x", "\t=1", "\r=1"]) {
      expect(startsWithSpreadsheetFormula(value)).toBe(true);
    }
  });

  test("passes plain text and a value with the sign later in the text", () => {
    for (const value of ["RM-001", "A=B", "kain-katun", "", " =1"]) {
      expect(startsWithSpreadsheetFormula(value)).toBe(false);
    }
  });
});

describe("escapeSpreadsheetFormula", () => {
  test("prefixes formula text and keeps numbers, plain text, and an escaped cell", () => {
    expect(escapeSpreadsheetFormula("=1+1")).toBe("'=1+1");
    expect(escapeSpreadsheetFormula("-A")).toBe("'-A");
    expect(escapeSpreadsheetFormula("\t=1")).toBe("'\t=1");
    expect(escapeSpreadsheetFormula("-5")).toBe("-5");
    expect(escapeSpreadsheetFormula("+1.25")).toBe("+1.25");
    expect(escapeSpreadsheetFormula("Kain Katun")).toBe("Kain Katun");
    expect(escapeSpreadsheetFormula("'=FG-CODE")).toBe("'=FG-CODE");
    expect(escapeSpreadsheetFormula("")).toBe("");
  });

  test("escapes a formula after leading whitespace and keeps a spaced number (CODE r9 F1)", () => {
    expect(escapeSpreadsheetFormula(" =1+1")).toBe("' =1+1");
    expect(escapeSpreadsheetFormula("\u00A0@cmd")).toBe("'\u00A0@cmd");
    expect(escapeSpreadsheetFormula("  -A")).toBe("'  -A");
    expect(escapeSpreadsheetFormula(" -5")).toBe(" -5");
  });
});
