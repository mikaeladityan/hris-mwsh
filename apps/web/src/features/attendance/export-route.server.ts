// The decisions of the CSV data pull route (ADR 0033 §10, attendance BR29, S18). No framework import: `app/api/attendance/export.ts`
// builds the deps, so every refusal here has a test. The route forwards only `from`, `until`, and `division_id`. A format key
// or any other key is refused with 422, so no XLSX request reaches the API (AC40). The API owns the row cap, the 366 days
// limit, the permission `attendance:export`, and the activity line.
import { respond, refuse, type FileRouteDeps } from "@/features/me/file-route.server";
import { SessionError } from "@/lib/session.server";
import { callRawAsSession, type SessionCallContext } from "@/lib/session-call.server";

export const EXPORT_QUERY_KEYS = ["from", "until", "division_id"] as const;

const DATE = /^(\d{4})-(\d{2})-(\d{2})$/;
const GUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;

const invalid = (message: string): Response => refuse(422, message, "VALIDATION_ERROR");

function isRealDate(value: string): boolean {
  const match = DATE.exec(value);
  if (!match) return false;
  return new Date(Date.UTC(Number(match[1]), Number(match[2]) - 1, Number(match[3]))).toISOString().slice(0, 10) === value;
}

/**
 * A pull writes an activity line (S18), and a GET is a safe method, so the global CSRF middleware lets a cross-site link
 * through. This route refuses it: `Sec-Fetch-Site` must be same-origin, or the Origin must be the app (BR5).
 */
function isSameOriginRead(request: Request, allowedOrigin: string): boolean {
  const site = request.headers.get("Sec-Fetch-Site");
  if (site !== null) return site === "same-origin";
  const origin = request.headers.get("Origin");
  return origin === null || origin === allowedOrigin;
}

/** Handles `GET /api/attendance/export`: the checks, then one raw call, then the CSV streams back with the API headers. */
export async function handleAttendanceExport(deps: FileRouteDeps, request: Request): Promise<Response> {
  if (!isSameOriginRead(request, deps.allowedOrigin)) return refuse(403, "Permintaan ditolak");

  let context: SessionCallContext;
  try {
    context = await deps.resolveContext();
  } catch (error) {
    if (error instanceof SessionError) return refuse(error.status, error.message);
    throw error;
  }

  const params = new URL(request.url).searchParams;
  const allowed: ReadonlySet<string> = new Set(EXPORT_QUERY_KEYS);
  const seen = new Set<string>();
  for (const key of params.keys()) {
    // A key that the contract does not name (a format, a filter), or a repeated key, never reaches the API.
    if (!allowed.has(key) || seen.has(key)) return invalid("Parameter tidak dikenal");
    seen.add(key);
  }
  const from = params.get("from");
  const until = params.get("until");
  const division = params.get("division_id");
  if (from === null || until === null || !isRealDate(from) || !isRealDate(until)) return invalid("Rentang tanggal tidak valid");
  if (division !== null && !GUID.test(division)) return invalid("Divisi tidak valid");

  const result = await callRawAsSession(deps.callDeps, context, "/api/app/attendance/export", "get", {
    query: { from, until, ...(division === null ? {} : { division_id: division }) },
  });
  if (!result.ok) return respond(result, result.status);

  const { response } = result;
  return new Response(response.body, {
    status: 200,
    headers: {
      // The pull is CSV and nothing else: the type is ours, so a changed API answer never renders as a page.
      "Content-Type": "text/csv; charset=utf-8",
      "X-Content-Type-Options": "nosniff",
      "Content-Disposition": safeDisposition(response.headers.get("Content-Disposition")),
      "Cache-Control": "private, no-store",
    },
  });
}

const DEFAULT_DISPOSITION = 'attachment; filename="absensi.csv"';
const PLAIN_ATTACHMENT = /^attachment; filename="[A-Za-z0-9._-]{1,100}\.csv"$/;

/** Only a plain attachment with a safe file name passes. Any other API value gives the default (no path, no extra parameter). */
function safeDisposition(value: string | null): string {
  if (value === null || !PLAIN_ATTACHMENT.test(value) || value.includes("..")) return DEFAULT_DISPOSITION;
  return value;
}
