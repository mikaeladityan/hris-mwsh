// One CSV writer for files that the browser builds from data that exists only there (the bulk account-link result,
// AA-BR15). It follows the API writer: UTF-8 BOM, CRLF line ends, RFC 4180 quoting, and a formula escape (S18).
// `exportToCSV` in `components/ui/table/export.ts` has no formula escape: do not use it for this data.

/** Written as a character escape: an editor can normalize a raw U+FEFF (L187). */
export const CSV_BOM = "\uFEFF";

export type CsvCell = string | number | null | undefined;

const FORMULA_PREFIX = /^[=+\-@\t\r]/;
const NEEDS_QUOTES = /[",\r\n]/;

/** A text cell that starts with `=`, `+`, `-`, `@`, tab, or CR gets a leading `'`. A number stays a number. */
export function escapeCsvCell(cell: CsvCell): string {
  if (cell === null || cell === undefined) return "";
  const text = typeof cell === "number" ? String(cell) : FORMULA_PREFIX.test(cell) ? `'${cell}` : cell;
  return NEEDS_QUOTES.test(text) ? `"${text.replaceAll('"', '""')}"` : text;
}

/** The text of the file: BOM first, every row ends with CRLF. */
export function buildCsv(rows: readonly (readonly CsvCell[])[]): string {
  return CSV_BOM + rows.map((row) => `${row.map(escapeCsvCell).join(",")}\r\n`).join("");
}

/** Starts a browser download of `text`. The Blob lives only until the click ends. */
export function downloadCsv(filename: string, text: string): void {
  const url = URL.createObjectURL(new Blob([text], { type: "text/csv;charset=utf-8" }));
  const anchor = document.createElement("a");
  anchor.href = url;
  anchor.download = filename;
  anchor.rel = "noopener";
  document.body.appendChild(anchor);
  anchor.click();
  anchor.remove();
  URL.revokeObjectURL(url);
}
