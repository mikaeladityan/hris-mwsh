import { describe, expect, it } from "vitest";
import { applyMarkdownFormat } from "@/features/announcement/markdown-toolbar";

const MAX = 20000;
const apply = (kind: Parameters<typeof applyMarkdownFormat>[0], value: string, start: number, end: number) =>
  applyMarkdownFormat(kind, { value, selectionStart: start, selectionEnd: end }, MAX);

describe("applyMarkdownFormat bold (AC53)", () => {
  it("wraps the selection in ** and keeps it selected", () => {
    const result = apply("bold", "Halo tim baru", 5, 8);
    expect(result).toEqual({ value: "Halo **tim** baru", selectionStart: 7, selectionEnd: 10 });
  });

  it("inserts a placeholder with no selection and selects it", () => {
    const result = apply("bold", "Halo ", 5, 5);
    expect(result).toEqual({ value: "Halo **teks**", selectionStart: 7, selectionEnd: 11 });
  });
});

describe("applyMarkdownFormat list", () => {
  it("prefixes the current line when nothing is selected", () => {
    expect(apply("list", "satu\ndua\ntiga", 6, 6)).toEqual({ value: "satu\n- dua\ntiga", selectionStart: 5, selectionEnd: 10 });
  });

  it("prefixes every selected line and skips a line that is already a bullet", () => {
    const result = apply("list", "a\n- b\nc\nd", 0, 7);
    expect(result.value).toBe("- a\n- b\n- c\nd");
  });

  it("makes a bullet on an empty text", () => {
    expect(apply("list", "", 0, 0)).toEqual({ value: "- ", selectionStart: 0, selectionEnd: 2 });
  });
});

describe("applyMarkdownFormat link (BR28)", () => {
  it("wraps the selection as the link text and puts the cursor after https://", () => {
    const result = apply("link", "Lihat situs kami", 6, 11);
    expect(result.value).toBe("Lihat [situs](https://) kami");
    expect(result.selectionStart).toBe(result.selectionEnd);
    expect(result.value.slice(0, result.selectionStart)).toBe("Lihat [situs](https://");
  });

  it("uses a placeholder text with no selection", () => {
    expect(apply("link", "", 0, 0).value).toBe("[teks](https://)");
  });
});

describe("applyMarkdownFormat list: a selection that ends after its last newline (q03-F1)", () => {
  it("does not prefix the line after a selection of whole lines", () => {
    // "satu\ndua\n" selected: the end sits at the start of "tiga".
    const result = apply("list", "satu\ndua\ntiga", 0, 9);
    expect(result.value).toBe("- satu\n- dua\ntiga");
  });

  it("does not prefix the next line when a single line is selected with its newline", () => {
    expect(apply("list", "satu\ndua", 0, 5).value).toBe("- satu\ndua");
  });
});

describe("applyMarkdownFormat limit", () => {
  it("changes nothing when the result passes the body limit", () => {
    const value = "a".repeat(MAX - 1);
    const result = apply("bold", value, 0, 0);
    expect(result).toEqual({ value, selectionStart: 0, selectionEnd: 0 });
  });
});
