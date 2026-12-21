const SUFFIX_ROOM = 8;

// A name such as "Staff +" normalizes to "staff-"; both helpers must use "staff".
const trimTrailingDashes = (value: string): string => value.replace(/-+$/, "");

/**
 * Return `base`, or `base-2`, `base-3`, … — the first value not in `taken`
 * (spec §3 rules 4–5). Cut `base` so the result fits `maxLength`.
 */
export function nextAvailableSlug(base: string, taken: Iterable<string>, maxLength: number): string {
    const used = new Set(taken);
    const clean = trimTrailingDashes(base);
    for (let n = 1; ; n += 1) {
        const suffix = n === 1 ? "" : `-${n}`;
        const candidate = `${trimTrailingDashes(clean.slice(0, maxLength - suffix.length))}${suffix}`;
        if (!used.has(candidate)) return candidate;
    }
}

/** Prefix for the `startsWith` query that loads the taken slugs for `nextAvailableSlug`. */
export function slugLookupPrefix(base: string, maxLength: number): string {
    return trimTrailingDashes(base).slice(0, Math.max(1, maxLength - SUFFIX_ROOM));
}
