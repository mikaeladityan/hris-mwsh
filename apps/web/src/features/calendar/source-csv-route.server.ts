// The decisions of `POST /api/calendar/source-csv` (`calendar/api.md` endpoint 18, C-AC49). No framework import:
// `app/api/calendar/source-csv.ts` builds the deps, so every refusal here has a test. The browser sends the CSV text as the
// body; the route forwards it as `text/csv` through the API wrapper, so the path allowlist and the 401 handling stay.
import { isCsrfAllowed } from "@/lib/csrf";
import type { BffFailure, BffResult, Json } from "@/lib/bff-result";
import { SessionError } from "@/lib/session.server";
import { callAsSession, type SessionCallContext } from "@/lib/session-call.server";
import type { FileRouteDeps } from "@/features/me/file-route.server";

/** The contract limit of `RequestCalendarSourceCsv` (`maxLength: 65536`). */
export const SOURCE_CSV_MAX_BYTES = 64 * 1024;
const API_PATH = "/api/app/calendar/source/csv";

const respond = (result: BffResult<unknown>, status: number): Response =>
  new Response(JSON.stringify(result), {
    status,
    headers: { "Content-Type": "application/json", "Cache-Control": "private, no-store" },
  });

const refuse = (status: number, message: string, code?: string): Response => {
  const failure: BffFailure = { ok: false, status, message, ...(code ? { body: { code } as Json } : {}) };
  return respond(failure, status);
};

export async function handleSourceCsvUpload(deps: FileRouteDeps, request: Request): Promise<Response> {
  if (!isCsrfAllowed(request, deps.allowedOrigin)) return refuse(403, "Permintaan ditolak");

  let context: SessionCallContext;
  try {
    context = await deps.resolveContext();
  } catch (error) {
    if (error instanceof SessionError) return refuse(error.status, error.message);
    throw error;
  }

  const contentType = (request.headers.get("content-type") ?? "").split(";")[0].trim().toLowerCase();
  if (contentType !== "text/csv") return refuse(415, "Kirim file dengan tipe text/csv", "UNSUPPORTED_MEDIA_TYPE");

  // Refuse by the declared length before the body is read.
  const declared = request.headers.get("content-length");
  const length = declared === null ? Number.NaN : Number(declared);
  if (!Number.isInteger(length) || length < 0) return refuse(411, "Panjang permintaan wajib ada");
  if (length > SOURCE_CSV_MAX_BYTES) return refuse(413, "Ukuran file terlalu besar", "PAYLOAD_TOO_LARGE");

  const text = await request.text();
  // The declared length can lie: count the real body too.
  if (new TextEncoder().encode(text).length > SOURCE_CSV_MAX_BYTES) return refuse(413, "Ukuran file terlalu besar", "PAYLOAD_TOO_LARGE");

  const result = await callAsSession(deps.callDeps, context, API_PATH, "post", { textBody: text });
  return respond(result, result.ok ? 200 : result.status);
}
