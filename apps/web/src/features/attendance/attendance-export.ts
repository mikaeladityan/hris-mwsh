// Browser side of the CSV data pull (ADR 0033 §10). The file comes from one server route of this app, never from the API.
// A refusal arrives as a `BffResult`, so it keeps its status and body (`RANGE_TOO_LONG`, 403).
import { ApiClientError } from "@/lib/api-error";
import { unwrapBff, type BffResult, type Json } from "@/lib/bff-result";
import type { QueryAttendanceExportDTO } from "@/lib/contract-types";
import { downloadTableReportCsv } from "@/lib/utils/table-report";

const ROUTE = "/api/attendance/export";

const isBffResult = (value: unknown): value is BffResult<Json> =>
  typeof value === "object" && value !== null && "ok" in value && typeof value.ok === "boolean";

/** The route with the three declared keys only. A format key does not exist: the pull is CSV (AC40). */
export function exportCsvUrl(query: QueryAttendanceExportDTO): string {
  const params = new URLSearchParams({ from: query.from, until: query.until });
  if (query.division_id) params.set("division_id", query.division_id);
  return `${ROUTE}?${params.toString()}`;
}

/** Downloads the CSV of the range. A refusal throws `ApiClientError`; nothing is downloaded then. */
export async function downloadAttendanceCsv(query: QueryAttendanceExportDTO): Promise<void> {
  const response = await fetch(exportCsvUrl(query), { credentials: "same-origin" });
  if (!response.ok) {
    const payload: unknown = await response.json().catch(() => null);
    if (isBffResult(payload)) unwrapBff(payload);
    // A proxy answered with text or HTML: there is no BFF body to read.
    throw new ApiClientError(response.status, `Unduh gagal (${response.status})`);
  }
  downloadTableReportCsv(await response.blob(), `absensi-${query.from}-${query.until}.csv`);
}
