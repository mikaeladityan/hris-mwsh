// The decisions of the CSV import file routes (ADR 0033 §10, import-platform BR9, BR18, BR25). No framework import:
// `app/api/files/<module>-import*.ts` builds the deps, so every refusal here has a test. A route never forwards a
// request that failed a check. The image routes of `features/me/file-route.server.ts` stay as they are.
import { respond, refuse, type FileRouteDeps } from "@/features/me/file-route.server";
import type { ApiPath } from "@/lib/api-paths";
import { isCsrfAllowed } from "@/lib/csrf";
import { SessionError } from "@/lib/session.server";
import { callAsSession, callRawAsSession, type SessionCallContext } from "@/lib/session-call.server";

/** The most bytes of one declared text field. A module cannot raise it (platform BR25). */
export const MAX_CSV_FIELD_BYTES = 2048;

export type CsvUploadRule = {
  /** The module preview operation of the contract. */
  apiPath: ApiPath;
  /** Counts the multipart envelope; the file limit counts the CSV. */
  bodyLimitBytes: number;
  maxFileBytes: number;
  /** Text fields that may travel with the file (for example `reason`). No other field reaches the API. */
  fields?: readonly string[];
  /** Values of the `{name}` segments of `apiPath`. The module route checks them against a fixed list before it builds the rule. */
  params?: Readonly<Record<string, string>>;
};

export type CsvDownloadRule = {
  /** The module template operation of the contract. */
  apiPath: ApiPath;
  /** Values of the `{name}` segments of `apiPath`. The module route checks them against a fixed list before it builds the rule. */
  params?: Readonly<Record<string, string>>;
};

const textEncoder = new TextEncoder();

// The name decides: a browser types a .csv file as text/csv, application/vnd.ms-excel, or nothing. A CSV media type
// on another name (data.xlsx) is not accepted (T14).
const isCsvFile = (file: File): boolean => file.name.toLowerCase().endsWith(".csv");

/** The code of the API for a refused file or field (platform BR25, AC27). */
const FILE_INVALID_CODE = "IMPORT_FILE_INVALID";

async function resolveOrRefuse(deps: FileRouteDeps): Promise<SessionCallContext | Response> {
  try {
    return await deps.resolveContext();
  } catch (error) {
    if (error instanceof SessionError) return refuse(error.status, error.message);
    throw error;
  }
}

/** Handles `POST /api/files/<module>-import`: the checks, then one call to the API with the file and the declared fields. */
export async function handleCsvUpload(deps: FileRouteDeps, request: Request, rule: CsvUploadRule): Promise<Response> {
  // The global CSRF middleware of `start.ts` runs first; this check keeps the route safe without it.
  if (!isCsrfAllowed(request, deps.allowedOrigin)) return refuse(403, "Permintaan ditolak");

  const context = await resolveOrRefuse(deps);
  if (context instanceof Response) return context;

  // Refuse by the declared length before the body is read.
  const declared = request.headers.get("content-length");
  const length = declared === null ? Number.NaN : Number(declared);
  if (!Number.isInteger(length) || length < 0) return refuse(411, "Panjang permintaan wajib ada");
  if (length > rule.bodyLimitBytes) return refuse(413, "Berkas melebihi batas ukuran", "PAYLOAD_TOO_LARGE");

  let form: FormData;
  try {
    form = await request.formData();
  } catch {
    return refuse(400, "Permintaan unggah tidak valid");
  }

  const declaredFields = new Set(rule.fields ?? []);
  const forward = new FormData();
  const seen = new Set<string>();
  for (const [name, value] of form.entries()) {
    if (name === "file") continue;
    // A field that the rule does not name, a repeated field, or a file in a text field never reaches the API.
    if (!declaredFields.has(name) || seen.has(name) || typeof value !== "string") return refuse(400, "Isian formulir tidak dikenal", FILE_INVALID_CODE);
    if (textEncoder.encode(value).length > MAX_CSV_FIELD_BYTES) return refuse(400, "Isian formulir terlalu panjang", FILE_INVALID_CODE);
    seen.add(name);
    forward.append(name, value);
  }

  const files = form.getAll("file");
  const file = files[0];
  if (files.length !== 1 || !(file instanceof File)) return refuse(400, "Kirim tepat satu berkas");
  if (file.size > rule.maxFileBytes) return refuse(413, "Berkas melebihi batas ukuran", "FILE_TOO_LARGE");
  if (!isCsvFile(file)) return refuse(400, "Berkas harus berformat CSV", "UNSUPPORTED_FILE_TYPE");

  forward.append("file", file);
  // reason: the rule names a module operation by its contract path; the module owns its type, and the API checks the body.
  const result = await callAsSession(deps.callDeps, context, rule.apiPath, "post" as never, { formData: forward, params: rule.params } as never);
  return respond(result, result.ok ? 200 : result.status);
}

/** Handles `GET /api/files/<module>-import-template`: one raw call, then the CSV streams back with the API headers. */
export async function handleCsvDownload(deps: FileRouteDeps, _request: Request, rule: CsvDownloadRule): Promise<Response> {
  // A GET only reads, so CSRF does not apply (`isSafeMethod`). The session check still runs first.
  const context = await resolveOrRefuse(deps);
  if (context instanceof Response) return context;

  const result = await callRawAsSession(deps.callDeps, context, rule.apiPath, "get" as never, { params: rule.params } as never);
  if (!result.ok) return respond(result, result.status);

  const { response } = result;
  return new Response(response.body, {
    status: 200,
    headers: {
      "Content-Type": response.headers.get("Content-Type") ?? "text/csv; charset=utf-8",
      "Content-Disposition": response.headers.get("Content-Disposition") ?? "attachment",
      "Cache-Control": "private, no-store",
    },
  });
}
