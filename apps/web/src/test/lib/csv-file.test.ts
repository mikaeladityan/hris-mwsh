import { describe, expect, it } from "vitest";
import { CSV_BOM, buildCsv, escapeCsvCell } from "@/lib/csv-file";

describe("escapeCsvCell (AA-AC22, S18)", () => {
  it("prefixes a single quote to a text cell that starts with =, +, -, @, tab, or CR", () => {
    expect(escapeCsvCell('=HYPERLINK("x")')).toBe(`"'=HYPERLINK(""x"")"`);
    expect(escapeCsvCell("+1")).toBe("'+1");
    expect(escapeCsvCell("-1")).toBe("'-1");
    expect(escapeCsvCell("@SUM(A1)")).toBe("'@SUM(A1)");
    expect(escapeCsvCell("\tcmd")).toBe("'\tcmd");
    expect(escapeCsvCell("\rcmd")).toBe(`"'\rcmd"`);
  });

  it("leaves a plain text cell and a number as they are", () => {
    expect(escapeCsvCell("Budi Santoso")).toBe("Budi Santoso");
    expect(escapeCsvCell(-5)).toBe("-5");
    expect(escapeCsvCell(12)).toBe("12");
  });

  it("writes an empty cell for null and undefined", () => {
    expect(escapeCsvCell(null)).toBe("");
    expect(escapeCsvCell(undefined)).toBe("");
  });

  it("quotes a cell with a comma, a quote, or a line break and doubles each quote", () => {
    expect(escapeCsvCell("a,b")).toBe('"a,b"');
    expect(escapeCsvCell('say "hi"')).toBe('"say ""hi"""');
    expect(escapeCsvCell("line1\nline2")).toBe('"line1\nline2"');
  });
});

describe("buildCsv (AA-AC22)", () => {
  it("starts with the UTF-8 BOM bytes EF BB BF", () => {
    const bytes = new TextEncoder().encode(buildCsv([["a"]]));
    expect(Array.from(bytes.slice(0, 3))).toEqual([0xef, 0xbb, 0xbf]);
    expect(CSV_BOM).toBe("\uFEFF");
  });

  it("ends every line with CRLF, the last line included", () => {
    expect(buildCsv([["h1", "h2"], ["a", "b"]])).toBe(`${CSV_BOM}h1,h2\r\na,b\r\n`);
  });

  it("escapes a name cell that starts with = so no spreadsheet reads it as a formula", () => {
    const text = buildCsv([["Nama"], ["=1+1"]]);
    expect(text).toContain("\r\n'=1+1\r\n");
  });
});
