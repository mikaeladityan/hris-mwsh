import { expect, test } from "bun:test";
import {
  NameTidyFormBaseSchema,
  NameTidyFormSchema,
  fixedWordsToText,
  nameTidyValueOf,
  parseFixedWordLines,
  toRequestNameTidyVersion,
} from "./name-tidy.schema.js";

const key = "3f2504e0-4f89-41d3-9a0c-0305e82c3301";

const form = {
  fixed_words: "bin\nbinti\nvan\nde\nal",
  short_capitals_max_letters: "3",
  effective_from: "2027-02-01",
  reason: "Tambah kata pengecualian",
  idempotency_key: key,
};

const errorsOf = (fixedWords: string, extra: Partial<typeof form> = {}) => {
  const parsed = NameTidyFormSchema.safeParse({ ...form, fixed_words: fixedWords, ...extra });
  return parsed.success ? [] : parsed.error.issues.map((issue) => issue.message);
};

test("name tidy form: the first value passes and builds the global version request", () => {
  const parsed = NameTidyFormSchema.safeParse(form);
  expect(parsed.success).toBe(true);
  if (!parsed.success) return;
  expect(toRequestNameTidyVersion(parsed.data)).toEqual({
    scope_level: "global",
    scope_id: null,
    value: { fixed_words: ["bin", "binti", "van", "de", "al"], short_capitals_max_letters: 3 },
    effective_from: "2027-02-01",
    reason: "Tambah kata pengecualian",
    idempotency_key: key,
  });
});

test("name tidy form: lines are trimmed, blank lines are dropped, the order stays", () => {
  const entries = parseFixedWordLines("  bin  \n\n\tSE\r\nMcDonald\n   \n");
  expect(entries.words).toEqual(["bin", "SE", "McDonald"]);
  expect(entries.lines).toEqual([1, 3, 4]);
  expect(entries.errors).toEqual([]);
  expect(fixedWordsToText(["bin", "SE"])).toBe("bin\nSE");
  expect(nameTidyValueOf({ ...form, fixed_words: "  bin \n\nSE" })).toEqual({
    fixed_words: ["bin", "SE"],
    short_capitals_max_letters: 3,
  });
});

test("name tidy form: an empty list is a valid value", () => {
  expect(NameTidyFormSchema.safeParse({ ...form, fixed_words: "" }).success).toBe(true);
  expect(NameTidyFormSchema.safeParse({ ...form, fixed_words: "  \n \n" }).success).toBe(true);
});

test("name tidy form: a space inside a word is refused with the line number", () => {
  expect(errorsOf("bin\nsa tu")).toEqual(["Baris 2: tulis satu kata tanpa spasi."]);
});

test("name tidy form: a no-break space, an em space, and a zero-width space are separators (AC176)", () => {
  expect(errorsOf("dua\u00A0kata")).toEqual(["Baris 1: tulis satu kata tanpa spasi."]);
  expect(errorsOf("dua\u2003kata")).toEqual(["Baris 1: tulis satu kata tanpa spasi."]);
  expect(errorsOf("dua\u200Bkata")).toEqual(["Baris 1: tulis satu kata tanpa spasi."]);
});

test("name tidy form: 30 letters pass and 31 letters fail", () => {
  expect(errorsOf("a".repeat(30))).toEqual([]);
  expect(errorsOf(`bin\n${"a".repeat(31)}`)).toEqual(["Baris 2: kata terlalu panjang (maksimal 30 huruf)."]);
});

test("name tidy form: the length counts letters, not UTF-16 units", () => {
  expect(errorsOf("\u{1D400}".repeat(30))).toEqual([]);
  expect(errorsOf("\u{1D400}".repeat(31))).toHaveLength(1);
});

test("name tidy form: 200 words pass and 201 words fail", () => {
  const words = (n: number) => Array.from({ length: n }, (_, i) => `w${i}`).join("\n");
  expect(errorsOf(words(200))).toEqual([]);
  expect(errorsOf(words(201))).toEqual(["Daftar terlalu panjang (maksimal 200 kata)."]);
});

test("name tidy form: two words with one match key name both lines (SE and se)", () => {
  expect(errorsOf("SE\nbin\nse")).toEqual(["Baris 3: kata ini sudah ada di baris 1."]);
});

test("name tidy form: the dotted and dotless i pairs are one word, like the Go loader", () => {
  expect(errorsOf("\u0130\ni")).toEqual(["Baris 2: kata ini sudah ada di baris 1."]);
  expect(errorsOf("i\n\u0130")).toEqual(["Baris 2: kata ini sudah ada di baris 1."]);
  expect(errorsOf("\u0131\ni")).toEqual(["Baris 2: kata ini sudah ada di baris 1."]);
  expect(errorsOf("\u0131\n\u0130")).toEqual(["Baris 2: kata ini sudah ada di baris 1."]);
});

test("name tidy form: the line number counts blank lines", () => {
  expect(errorsOf("bin\n\n\nsa tu")).toEqual(["Baris 4: tulis satu kata tanpa spasi."]);
});

test("name tidy form: the short capitals limit is a whole number from 0 to 10", () => {
  for (const ok of ["0", "3", "10"]) {
    expect(NameTidyFormSchema.safeParse({ ...form, short_capitals_max_letters: ok }).success).toBe(true);
  }
  for (const bad of ["", "11", "-1", "3.5", "abc", " "]) {
    const parsed = NameTidyFormSchema.safeParse({ ...form, short_capitals_max_letters: bad });
    expect(parsed.success).toBe(false);
    if (!parsed.success) expect(parsed.error.issues[0]?.message).toBe("Isi angka 0 sampai 10.");
  }
});

test("name tidy form: the reason and the date follow the Settings version form", () => {
  expect(NameTidyFormSchema.safeParse({ ...form, reason: "" }).success).toBe(false);
  expect(NameTidyFormSchema.safeParse({ ...form, effective_from: "2027-13-40" }).success).toBe(false);
});

test("name tidy form: the unrefined base schema is exported for a form that adds fields (L397)", () => {
  expect(typeof NameTidyFormBaseSchema.extend).toBe("function");
  expect(NameTidyFormBaseSchema.safeParse({ ...form, fixed_words: "sa tu" }).success).toBe(true);
});
