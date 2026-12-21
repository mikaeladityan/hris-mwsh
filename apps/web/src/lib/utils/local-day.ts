/** The calendar day of `now` in the browser's time zone, as `YYYY-MM-DD`. `toISOString()` gives the UTC day instead. */
export const localDay = (now: Date): string =>
    `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}-${String(now.getDate()).padStart(2, "0")}`;
