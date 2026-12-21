/** A response with user data is never stored by a shared cache (ADR 0033 §9, BR16, AC19). */
export const USER_DATA_CACHE_CONTROL = "private, no-store";

/** Value for the `headers` option of a route whose document or data belongs to one user. */
export const userDataHeaders = (): Record<string, string> => ({ "Cache-Control": USER_DATA_CACHE_CONTROL });
