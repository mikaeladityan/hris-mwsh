import { LIST_TAKE_DEFAULT, withListWindow, zListTake, zQueryNumber } from "@hris/shared/lib/boundary";
import { z } from "zod";

export interface ListSearchOptions {
    /** Keys that hold text: a number from the URL (`123`, parsed JSON) is read back as text for these keys. */
    textKeys?: readonly string[];
    /** Values for a missing or invalid key, used before the schema default. */
    defaults?: Record<string, unknown>;
}

// The one lenient search helper for every validateSearch (ADR 0026 §4, FD04).
// A key that fails the schema is removed, so its default applies and the valid keys stay.
// A key the schema does not know is dropped. The caller sets the unset keys itself when a parent route merges its raw search (A16).
// It never throws for a URL value. When the defaults alone do not parse (a required key is missing), it returns the known
// keys from the defaults and `undefined` for the rest, so a bad URL never shows the route error page (BR33).
function fallbackFromDefaults<T extends z.ZodType>(schema: T, defaults: Record<string, unknown>, known: string[] | null): z.output<T> {
    const parsed = schema.safeParse(defaults);
    if (parsed.success) return parsed.data;
    const keys = known ?? Object.keys(defaults);
    return Object.fromEntries(keys.map((key) => [key, defaults[key]])) as z.output<T>;
}

export function parseListSearch<T extends z.ZodType>(schema: T, search: Record<string, unknown>, options: ListSearchOptions = {}): z.output<T> {
    const textKeys = options.textKeys ?? [];
    const defaults = options.defaults ?? {};
    const known = schema instanceof z.ZodObject ? Object.keys(schema.shape) : null;
    let candidate = Object.fromEntries(
        Object.entries(search)
            .filter(([key, value]) => value !== undefined && (known === null || known.includes(key)))
            .map(([key, value]) => [key, textKeys.includes(key) && typeof value === "number" ? String(value) : value]),
    );
    for (;;) {
        const result = schema.safeParse({ ...defaults, ...candidate });
        if (result.success) return result.data;
        const invalid = new Set(
            result.error.issues.flatMap((issue) => {
                const key = issue.path[0];
                return typeof key === "string" && key in candidate ? [key] : [];
            }),
        );
        // A failure on a key that the candidate does not hold would loop for ever: the defaults must parse.
        if (invalid.size === 0) return fallbackFromDefaults(schema, defaults, known);
        candidate = Object.fromEntries(Object.entries(candidate).filter(([key]) => !invalid.has(key)));
    }
}

const PageSearchSchema = withListWindow(
    z.object({
        page: zQueryNumber.pipe(z.number().int().min(1)).default(1),
        take: zListTake,
    }),
);

/**
 * The `page` and `take` of a hand-written validator. A value that does not fit (an array, an object, text, zero) drops to its
 * default and never throws (FD04). A `take` equal to the default is left out, so the URL stays short.
 */
export function readPageSearch(search: Record<string, unknown>): { page: number; take?: number } {
    const { page, take } = parseListSearch(PageSearchSchema, search);
    return take === LIST_TAKE_DEFAULT ? { page } : { page, take };
}
