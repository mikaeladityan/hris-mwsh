// Browser side of the two file transfers of attendance (ADR 0033 §10, FA02): the punch with its live photo, and the CSV pull.
// A file travels between the browser and one server route of this app, never to or from the API. The routes answer with a
// `BffResult`, so a refusal keeps its status and body (`NOTE_REQUIRED`, `SUSPICIOUS_PUNCH`, `RANGE_TOO_LONG`). A network failure
// of a punch is not an `ApiClientError`: the answer is lost, and the caller treats the outcome as unknown (FS12). The photo and
// the fields live in memory only (BR31, BR49): nothing is stored on the phone.
import { ApiClientError } from "@/lib/api-error";
import { unwrapBff, type BffResult, type Json } from "@/lib/bff-result";
import type { QueryAttendanceExportDTO, RequestAttendancePunchDTO, ResponseAttendancePunchDTO } from "@/lib/contract-types";
import { downloadTableReportCsv } from "@/lib/utils/table-report";

const isBffResult = (value: unknown): value is BffResult<Json> =>
  typeof value === "object" && value !== null && "ok" in value && typeof value.ok === "boolean";

// ── The punch ─────────────────────────────────────────────────────────────────
export type PunchKind = "clock-in" | "clock-out";

/**
 * The punch as the screen holds it. It has the fields of the contract and nothing else: no time, no zone result, no
 * employee id, no period number (BR2, BR5, BR35). The photo is a `File` for the multipart body.
 */
export type PunchInput = Omit<RequestAttendancePunchDTO, "photo"> & { photo: File };

const PUNCH_ROUTES: Record<PunchKind, string> = {
  "clock-in": "/api/attendance/clock-in",
  "clock-out": "/api/attendance/clock-out",
};

const TOO_LARGE_MESSAGE = "Ukuran foto terlalu besar";

/** Posts the punch as multipart and returns the stored punch (the first one again for a replay of the same key). */
export async function postPunch(kind: PunchKind, input: PunchInput): Promise<ResponseAttendancePunchDTO> {
  const form = new FormData();
  form.append("photo", input.photo);
  form.append("challenge", input.challenge);
  form.append("latitude", String(input.latitude));
  form.append("longitude", String(input.longitude));
  form.append("accuracy_m", String(input.accuracy_m));
  form.append("position_at", input.position_at);
  form.append("device_id", input.device_id);
  form.append("idempotency_key", input.idempotency_key);
  if (input.note !== undefined) form.append("note", input.note);
  // No manual Content-Type: `fetch` sets the multipart boundary.
  const response = await fetch(PUNCH_ROUTES[kind], { method: "POST", body: form, credentials: "same-origin" });
  const payload: unknown = await response.json().catch(() => null);
  // reason: `response.json()` is untyped at the fetch boundary; the punch route answers with the data of the contract.
  if (isBffResult(payload)) return unwrapBff(payload) as ResponseAttendancePunchDTO;
  // A proxy or the CSRF check answered with text or HTML: there is no BFF body to read.
  throw new ApiClientError(response.status, response.status === 413 ? TOO_LARGE_MESSAGE : `Absen gagal dikirim (${response.status})`);
}

// ── The CSV pull ──────────────────────────────────────────────────────────────
const EXPORT_ROUTE = "/api/attendance/export";

/** The route with the three declared keys only. A format key does not exist: the pull is CSV (AC40). */
export function exportCsvUrl(query: QueryAttendanceExportDTO): string {
  const params = new URLSearchParams({ from: query.from, until: query.until });
  if (query.division_id) params.set("division_id", query.division_id);
  return `${EXPORT_ROUTE}?${params.toString()}`;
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
