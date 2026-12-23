// Browser side of Clock In and Clock Out (ADR 0033 §10). The photo travels to one server route of this app, never to the
// API. The route answers with a `BffResult`, so a refusal keeps its status and body (`NOTE_REQUIRED`, `SUSPICIOUS_PUNCH`).
// A network failure is not an `ApiClientError`: the answer is lost, and the caller treats the outcome as unknown (FS12).
// The photo and the fields live in memory only (BR31, BR49): nothing is stored on the phone.
import { ApiClientError } from "@/lib/api-error";
import { unwrapBff, type BffResult, type Json } from "@/lib/bff-result";
import type { RequestAttendancePunchDTO, ResponseAttendancePunchDTO } from "@/lib/contract-types";

export type PunchKind = "clock-in" | "clock-out";

/**
 * The punch as the screen holds it. It has the fields of the contract and nothing else: no time, no zone result, no
 * employee id, no period number (BR2, BR5, BR35). The photo is a `File` for the multipart body.
 */
export type PunchInput = Omit<RequestAttendancePunchDTO, "photo"> & { photo: File };

const ROUTES: Record<PunchKind, string> = {
  "clock-in": "/api/attendance/clock-in",
  "clock-out": "/api/attendance/clock-out",
};

const TOO_LARGE_MESSAGE = "Ukuran foto terlalu besar";

const isBffResult = (value: unknown): value is BffResult<Json> =>
  typeof value === "object" && value !== null && "ok" in value && typeof value.ok === "boolean";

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
  const response = await fetch(ROUTES[kind], { method: "POST", body: form, credentials: "same-origin" });
  const payload: unknown = await response.json().catch(() => null);
  // reason: `response.json()` is untyped at the fetch boundary; the punch route answers with the data of the contract.
  if (isBffResult(payload)) return unwrapBff(payload) as ResponseAttendancePunchDTO;
  // A proxy or the CSRF check answered with text or HTML: there is no BFF body to read.
  throw new ApiClientError(response.status, response.status === 413 ? TOO_LARGE_MESSAGE : `Absen gagal dikirim (${response.status})`);
}
