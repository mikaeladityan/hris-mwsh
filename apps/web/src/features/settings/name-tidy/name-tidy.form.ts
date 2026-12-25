import {
    NAME_TIDY_MAX_SHORT_CAPITALS,
    NAME_TIDY_MAX_WORDS,
    NameTidyFormBaseSchema,
    fixedWordsToText,
    nameTidyValueOf,
    parseFixedWordLines,
} from "@hris/shared/settings/name-tidy.schema";
import type { z } from "zod";
import { ApiClientError } from "@/lib/api-error";
import type { RequestSettingsVersionDTO } from "@/lib/contract-types";

/** The Settings parameter that holds the rules (`docs/modules/employee/data.md` → Name tidy-up). */
export const NAME_TIDY_KEY = "name_tidy.rules";

/** The value of the parameter `name_tidy.rules`. */
export interface NameTidyValue {
    fixed_words: string[];
    short_capitals_max_letters: number;
}

/** The first value of the catalog entry, for the limit field when no version exists yet. */
const DEFAULT_SHORT_CAPITALS = "3";
/** The summary shows this many words and then "dan n lainnya" (`ui.md` → Elements). */
const SUMMARY_WORDS = 10;
const MESSAGE_NUMBER = `Isi angka 0 sampai ${NAME_TIDY_MAX_SHORT_CAPITALS}.`;
const NUMBER_TEXT = /^\d{1,2}$/;

/** A stored word meets the item schema when the shared line check finds one word and no error in it. */
const isStoredWord = (word: string): boolean => {
    const check = parseFixedWordLines(word);
    return check.errors.length === 0 && check.words.length === 1 && check.words[0] === word;
};

/**
 * Reads a stored value with the parameter schema (`data.md` → Name tidy-up): exactly the two properties, at most 200
 * words of 1 to 30 letters without a separator, no exact duplicate, and a whole number from 0 to 10. A value that
 * breaks a rule gives `null`. Two words with the same match key are valid: the loader keeps the first (BR72).
 */
export function parseNameTidyValue(value: unknown): NameTidyValue | null {
    if (typeof value !== "object" || value === null || Array.isArray(value)) return null;
    const names = Object.keys(value);
    if (names.length !== 2 || !names.includes("fixed_words") || !names.includes("short_capitals_max_letters")) return null;
    const { fixed_words, short_capitals_max_letters } = value as Record<string, unknown>;
    if (!Array.isArray(fixed_words) || !fixed_words.every((word): word is string => typeof word === "string")) return null;
    if (fixed_words.length > NAME_TIDY_MAX_WORDS || new Set(fixed_words).size !== fixed_words.length) return null;
    if (!fixed_words.every(isStoredWord)) return null;
    if (typeof short_capitals_max_letters !== "number" || !Number.isInteger(short_capitals_max_letters)) return null;
    if (short_capitals_max_letters < 0 || short_capitals_max_letters > NAME_TIDY_MAX_SHORT_CAPITALS) return null;
    return { fixed_words, short_capitals_max_letters };
}

/** The two lines of the summary "Aturan Saat Ini". */
export function formatNameTidySummary(value: NameTidyValue): { words: string; limit: string } {
    const { fixed_words: words } = value;
    const shown = words.slice(0, SUMMARY_WORDS).join(", ");
    const rest = words.length - SUMMARY_WORDS;
    const list = rest > 0 ? `${shown} dan ${rest} lainnya` : shown;
    return {
        words: words.length === 0 ? "Tidak ada kata pengecualian" : `${words.length} kata pengecualian (${list})`,
        limit: `Huruf kapital pendek: ${value.short_capitals_max_letters}`,
    };
}

// The page form is the shared form schema without `idempotency_key`: the command hook adds the key (FS10).
// Zod 4 forbids `.omit()` on a refined schema, so it starts from the base and repeats the refinement of the shared schema.
export const NameTidyPageFormSchema = NameTidyFormBaseSchema.omit({ idempotency_key: true }).superRefine((form, ctx) => {
    for (const error of parseFixedWordLines(form.fixed_words).errors) {
        ctx.addIssue({ code: "custom", path: ["fixed_words"], message: error.message });
    }
    const limit = NUMBER_TEXT.test(form.short_capitals_max_letters) ? Number.parseInt(form.short_capitals_max_letters, 10) : null;
    if (limit === null || limit > NAME_TIDY_MAX_SHORT_CAPITALS) {
        ctx.addIssue({ code: "custom", path: ["short_capitals_max_letters"], message: MESSAGE_NUMBER });
    }
});

export type NameTidyFormInput = z.input<typeof NameTidyPageFormSchema>;

/** Stored value → form values: one word per line in the stored order. `effective_from` is the lower bound of the catalog entry. */
export function nameTidyFormDefaults(value: NameTidyValue | null, effectiveFrom: string): NameTidyFormInput {
    return {
        fixed_words: value ? fixedWordsToText(value.fixed_words) : "",
        short_capitals_max_letters: value ? String(value.short_capitals_max_letters) : DEFAULT_SHORT_CAPITALS,
        effective_from: effectiveFrom,
        reason: "",
    };
}

/** Form values → the version body of the global scope. The command hook adds the `idempotency_key`. */
export function toNameTidyBody(values: NameTidyFormInput): Omit<RequestSettingsVersionDTO, "idempotency_key"> {
    return {
        scope_level: "global",
        scope_id: null,
        value: nameTidyValueOf(values),
        effective_from: values.effective_from,
        reason: values.reason,
    };
}

export type NameTidyFormField = "fixed_words" | "short_capitals_max_letters" | "effective_from" | "reason";
const FORM_FIELDS: readonly string[] = ["fixed_words", "short_capitals_max_letters", "effective_from", "reason"];

export interface NameTidyIssues {
    /** An issue that names a form field: it shows under that field. */
    fields: { name: NameTidyFormField; message: string }[];
    /** Every other issue: it shows in the form-level `Alert`. */
    form: string[];
}

const segmentsOf = (path: unknown): (string | number)[] => {
    if (Array.isArray(path)) return path.filter((part): part is string | number => typeof part === "string" || typeof part === "number");
    if (typeof path !== "string") return [];
    return path
        .split(/[.[\]]+/)
        .filter((part) => part !== "")
        .map((part) => (/^\d+$/.test(part) ? Number(part) : part));
};

/**
 * Splits the issues of a 400 or 422 answer (`ui.md`, AC176). `value.<property>` shows under that field, and an index
 * in the word list shows as "Baris n" (the typed line of the word, or index + 1 without a line map). `effective_from`
 * and `reason` map to their fields. Every other issue goes to the form level. It returns `null` without an issue.
 */
export function splitNameTidyIssues(error: unknown, lines: readonly number[] = []): NameTidyIssues | null {
    if (!(error instanceof ApiClientError) || (error.status !== 400 && error.status !== 422)) return null;
    const body: unknown = error.body;
    const details = typeof body === "object" && body !== null && "details" in body ? (body as { details: unknown }).details : undefined;
    if (!Array.isArray(details)) return null;
    const result: NameTidyIssues = { fields: [], form: [] };
    for (const issue of details) {
        if (typeof issue !== "object" || issue === null) continue;
        const { path, message } = issue as { path?: unknown; message?: unknown };
        if (typeof message !== "string") continue;
        const [first, second, third] = segmentsOf(path);
        let property: string | number | undefined = first === "value" ? second : first;
        let index: string | number | undefined = first === "value" ? third : second;
        if (first === "value" && property === undefined) {
            // The Check hook gives the location `value` and names the property in the message, for example `fixed_words[0]`.
            const named = /(fixed_words|short_capitals_max_letters)(?:\[(\d+)\])?/.exec(message);
            property = named?.[1];
            index = named?.[2] === undefined ? undefined : Number(named[2]);
        }
        if (typeof property === "string" && FORM_FIELDS.includes(property)) {
            const text = typeof index === "number" ? `Baris ${lines[index] ?? index + 1}: ${message}` : message;
            result.fields.push({ name: property as NameTidyFormField, message: text });
        } else {
            result.form.push(message);
        }
    }
    return result.fields.length + result.form.length > 0 ? result : null;
}
