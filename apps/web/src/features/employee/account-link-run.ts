// The bulk account-link run (AA-BR14, AA-BR15): the in-memory result, the rules around it, and the CSV of its links.
// Pure helpers and one atom. The result holds live links, so it never enters a query cache or storage (AA-AC22).
import { atom } from "jotai";
import { formatLinkDateTime } from "@/components/account-link";
import type { AccountLinkBulkItem, AccountLinkBulkResult } from "@/lib/account-link";
import { ApiClientError } from "@/lib/api-error";
import { buildCsv } from "@/lib/csv-file";

/** The most ids of one preview and one run (contract `maxItems`). */
export const ACCOUNT_LINK_RUN_LIMIT = 200;

/**
 * The result of the last run, for the result page only. `accountId` ties it to the session that made it: a page read by
 * another account shows the empty state. The route clears the atom when it unmounts (AA-AC22).
 */
export const accountLinkRunAtom = atom<{ accountId: string; result: AccountLinkBulkResult } | null>(null);

/** The summary line of the result page (AA-AC20). A zero failed count stays out of the text. */
export function runSummary(counts: AccountLinkBulkResult["counts"]): string {
  const failed = counts.failed > 0 ? `, ${counts.failed} gagal` : "";
  return `${counts.selected} karyawan dipilih. ${counts.created} tautan dibuat, ${counts.skipped} dilewati${failed}. Daftar tautan hanya tersedia di halaman ini.`;
}

/**
 * True when the API answered before any link was made: 4xx and 503. A retry is safe then. A network error, a timeout,
 * and any other 5xx are an unknown outcome: some links may exist and cannot be read again.
 */
export function isBulkRefused(error: unknown): boolean {
  return error instanceof ApiClientError && (error.status < 500 || error.status === 503);
}

type ListFilters = {
  /** `page` and `take` are accepted so the caller can pass the whole query; they stay out of the key. */
  page?: number;
  take?: number;
  search?: string;
  company_id?: string;
  status?: string;
  division_id?: string;
  location_id?: string;
  account_state?: string;
  sortBy?: string;
  sortOrder?: string;
};

/**
 * The key of a selection (AA-AC38). A filter, a search text, or a sort change makes it differ, so the ids of an old
 * view never stay. The page and the page size are not part of it: a selection survives a page change.
 */
export function selectionFingerprint(filters: ListFilters): string {
  const { search, company_id, status, division_id, location_id, account_state, sortBy, sortOrder } = filters;
  return JSON.stringify([search, company_id, status, division_id, location_id, account_state, sortBy, sortOrder]);
}

const CSV_HEADER = ["Nomor", "Nama", "Divisi", "Nomor HP", "Tautan", "Berlaku Sampai"] as const;

/** The file of the links (AA-AC22): one row for each created link. A skipped or failed item has no link. */
export function buildLinkListCsv(items: readonly AccountLinkBulkItem[]): string {
  const rows = items
    .filter((item) => item.result === "CREATED" && item.link !== undefined)
    .map((item) => [
      item.employee_number,
      item.full_name,
      item.division_name,
      item.phone,
      item.link,
      item.expires_at ? formatLinkDateTime(item.expires_at) : "",
    ]);
  return buildCsv([[...CSV_HEADER], ...rows]);
}

/** `daftar-tautan-<YYYYMMDD-HHmm>.csv`, in WIB. */
export function linkListFilename(now: Date): string {
  const parts = new Intl.DateTimeFormat("en-CA", {
    timeZone: "Asia/Jakarta",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  }).formatToParts(now);
  const value = (type: string) => parts.find((part) => part.type === type)?.value ?? "";
  return `daftar-tautan-${value("year")}${value("month")}${value("day")}-${value("hour")}${value("minute")}.csv`;
}
