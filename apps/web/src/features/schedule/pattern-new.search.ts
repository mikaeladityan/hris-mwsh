/** `?form=lanjutan` opens the full form of the first design; no value opens the quick form "Atur Jam Kerja" (BR57). */
export const validatePatternNewSearch = (search: Record<string, unknown>): { form?: "lanjutan" } => (search.form === "lanjutan" ? { form: "lanjutan" } : {});
