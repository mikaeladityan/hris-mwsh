const GUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

export interface PatternNewSearch {
    /** `lanjutan` opens the full form of the first design; no value opens the quick form "Atur Jam Kerja" (BR57). */
    form?: "lanjutan";
    /** The id of a pattern that `Duplikat` copies into the first group of the quick form. */
    salin?: string;
}

/** A value that does not fit is dropped, so a bad link opens the plain quick form. */
export const validatePatternNewSearch = (search: Record<string, unknown>): PatternNewSearch => ({
    ...(search.form === "lanjutan" ? { form: "lanjutan" as const } : {}),
    ...(typeof search.salin === "string" && GUID.test(search.salin) ? { salin: search.salin } : {}),
});
