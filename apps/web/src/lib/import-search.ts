// The search of an import page: `import` keeps the `import_id` after execute, so a reload resumes the polling (ui.md → Import).
const GUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

export type ImportSearch = { import: string | undefined };

/** Lenient like `parseListSearch`: a value that is not a GUID falls back to none, so a bad URL never reaches the API. */
export function parseImportSearch(search: Record<string, unknown>): ImportSearch {
  const value = search.import;
  return { import: typeof value === "string" && GUID.test(value) ? value : undefined };
}
