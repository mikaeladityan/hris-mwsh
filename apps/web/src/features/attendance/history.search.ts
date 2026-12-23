// URL state of `/me/attendance/history` (ui.md → List state in the URL): the month only (FD04). It never throws and returns
// every known key, `undefined` when the value is invalid (L324).
const MONTH = /^\d{4}-(0[1-9]|1[0-2])$/;

export type HistorySearch = { month: string | undefined };

export function parseHistorySearch(search: unknown): HistorySearch {
  const month = typeof search === "object" && search !== null && "month" in search ? search.month : undefined;
  return { month: typeof month === "string" && MONTH.test(month) ? month : undefined };
}
