// An opaque query key part for an input that holds personal data (FS11): an employee id with a work window, a request kind with
// its dates, a name typed in a search. The cache key never carries the text; the input goes only through `queryFn`.
// The same input gives the same number, so a repeat call still hits the cache. The number never repeats for another input,
// also after an old input leaves the table, so two inputs never share one cache answer.
const MAX_REMEMBERED = 500;

const ids = new Map<string, number>();
let next = 1;

/** A short stable id of `input` for this page load, for example `preview-7`. */
export function opaqueKey(label: string, input: unknown): string {
    const text = JSON.stringify(input) ?? "";
    let id = ids.get(text);
    if (id === undefined) {
        id = next++;
        ids.set(text, id);
        if (ids.size > MAX_REMEMBERED) {
            const oldest = ids.keys().next();
            if (!oldest.done) ids.delete(oldest.value);
        }
    }
    return `${label}-${id}`;
}
