import { z } from "zod";
import type { ContractSchema } from "../lib/contract.ts";
import { SettingsDateSchema, SettingsIdempotencyKeySchema, SettingsReasonSchema } from "./common.schema.js";
import { nameTidyKey } from "./name-tidy.key.js";

// Form of the tab "Perapian Nama" (docs/modules/employee/ui.md → Name tidy-up page, BR71, AC176). The browser check is
// advisory: the server validates the value against the schema of the parameter `name_tidy.rules`
// (docs/modules/employee/data.md → Name tidy-up). The bounds copy that schema. Messages are Indonesian (FU08).

export const NAME_TIDY_MAX_WORDS = 200;
export const NAME_TIDY_MAX_WORD_LETTERS = 30;
export const NAME_TIDY_MAX_SHORT_CAPITALS = 10;

/**
 * One definition of "a word with no separator" for the schema of the parameter, this page, and `Tidy`: a space, a
 * Unicode separator (`\p{Z}`, for example U+00A0 and U+2003), or a control or format character (`\p{C}`, for example
 * U+200B). It is the set of the pattern `^[^\s\p{Z}\p{C}]+$` of the parameter schema.
 */
const SEPARATOR = /[\s\p{Z}\p{C}]/u;

const MESSAGE_LIST_TOO_LONG = `Daftar terlalu panjang (maksimal ${NAME_TIDY_MAX_WORDS} kata).`;
const MESSAGE_NUMBER = `Isi angka 0 sampai ${NAME_TIDY_MAX_SHORT_CAPITALS}.`;

export interface FixedWordLineError {
  /** The line of the text as typed (a blank line counts), starting at 1. */
  line: number | null;
  message: string;
}

export interface FixedWordLines {
  /** The words in the typed order, trimmed, without blank lines. */
  words: string[];
  /** The line number of each word in `words`, as typed (a blank line counts). Maps a server index to a line. */
  lines: number[];
  errors: FixedWordLineError[];
}

/** Text of the textarea → words, with one error per bad line. Every line is checked, so the page shows all errors at once. */
export const parseFixedWordLines = (text: string): FixedWordLines => {
  const words: string[] = [];
  const lines: number[] = [];
  const errors: FixedWordLineError[] = [];
  const firstLineOfKey = new Map<string, number>();
  text.split(/\r\n|\n|\r/).forEach((raw, index) => {
    const word = raw.trim();
    if (word === "") return;
    const line = index + 1;
    if (SEPARATOR.test(word)) {
      errors.push({ line, message: `Baris ${line}: tulis satu kata tanpa spasi.` });
      return;
    }
    if ([...word].length > NAME_TIDY_MAX_WORD_LETTERS) {
      errors.push({ line, message: `Baris ${line}: kata terlalu panjang (maksimal ${NAME_TIDY_MAX_WORD_LETTERS} huruf).` });
      return;
    }
    const wordKey = nameTidyKey(word);
    const first = firstLineOfKey.get(wordKey);
    if (first !== undefined) {
      errors.push({ line, message: `Baris ${line}: kata ini sudah ada di baris ${first}.` });
      return;
    }
    firstLineOfKey.set(wordKey, line);
    words.push(word);
    lines.push(line);
  });
  if (words.length > NAME_TIDY_MAX_WORDS) errors.push({ line: null, message: MESSAGE_LIST_TOO_LONG });
  return { words, lines, errors };
};

/** Stored words → the text of the textarea: one word per line, in the stored order. */
export const fixedWordsToText = (words: readonly string[]): string => words.join("\n");

const SHORT_CAPITALS_TEXT = /^\d{1,2}$/;

/** The input text of the limit → a whole number from 0 to 10, or `null`. No coercion (FF04). */
const shortCapitalsOf = (text: string): number | null => {
  if (!SHORT_CAPITALS_TEXT.test(text)) return null;
  const value = Number.parseInt(text, 10);
  return value <= NAME_TIDY_MAX_SHORT_CAPITALS ? value : null;
};

// Export the base for a form that adds fields: Zod 4 forbids `.extend()` on a refined schema (L397).
export const NameTidyFormBaseSchema = z
  .object({
    fixed_words: z.string({ message: "Kata pengecualian harus berupa teks" }),
    short_capitals_max_letters: z.string({ message: MESSAGE_NUMBER }),
    effective_from: SettingsDateSchema,
    reason: SettingsReasonSchema,
    idempotency_key: SettingsIdempotencyKeySchema,
  })
  .strict();

export const NameTidyFormSchema = NameTidyFormBaseSchema.superRefine((form, ctx) => {
  for (const error of parseFixedWordLines(form.fixed_words).errors) {
    ctx.addIssue({ code: "custom", path: ["fixed_words"], message: error.message, params: { line: error.line } });
  }
  if (shortCapitalsOf(form.short_capitals_max_letters) === null) {
    ctx.addIssue({ code: "custom", path: ["short_capitals_max_letters"], message: MESSAGE_NUMBER });
  }
});
export type NameTidyFormValues = z.input<typeof NameTidyFormSchema>;

type NameTidyFormOutput = z.output<typeof NameTidyFormBaseSchema>;

/** The `value` object of the version: `{ fixed_words, short_capitals_max_letters }`. The form passed its schema first. */
export const nameTidyValueOf = (values: Pick<NameTidyFormOutput, "fixed_words" | "short_capitals_max_letters">) => ({
  fixed_words: parseFixedWordLines(values.fixed_words).words,
  short_capitals_max_letters: shortCapitalsOf(values.short_capitals_max_letters) ?? 0,
});

/** Form value → the generated request of the existing version route. A contract change that the form cannot build fails type check here. */
export const toRequestNameTidyVersion = (values: NameTidyFormOutput) =>
  ({
    scope_level: "global",
    scope_id: null,
    value: nameTidyValueOf(values),
    effective_from: values.effective_from,
    reason: values.reason,
    idempotency_key: values.idempotency_key,
  }) satisfies ContractSchema<"RequestSettingsVersion">;
