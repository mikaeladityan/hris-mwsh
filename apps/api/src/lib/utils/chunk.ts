/**
 * Splits a list into consecutive batches of at most `size` items.
 * Returns a new array of new arrays. The input is not changed.
 * Returns `[]` for an empty list. Throws a RangeError when `size` is not a positive integer.
 */
export function chunk<T>(items: readonly T[], size: number): T[][] {
    if (!Number.isInteger(size) || size < 1) {
        throw new RangeError(`chunk size must be a positive integer, got ${size}`);
    }

    const batches: T[][] = [];
    for (let start = 0; start < items.length; start += size) {
        batches.push(items.slice(start, start + size));
    }
    return batches;
}
