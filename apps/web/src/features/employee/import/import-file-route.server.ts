// The rules of the employee import upload and template routes, and the decisions of the credential route (ADR 0033 §10,
// BR4, BR5, BR66; `employee/api.md` → Import). The upload and the template routes use the platform handlers
// `handleCsvUpload` and `handleCsvDownload` with these rules. No framework import: `app/api/files/employee-import*.ts` builds
// the deps, so every refusal has a test. A route never forwards a request that failed a check. The credential download
// streams: no copy of a file stays here (BR55).
import { handleCsvDownload, handleCsvUpload, type CsvDownloadRule, type CsvUploadRule } from "@/lib/import-file-route.server";
import { isCsrfAllowed } from "@/lib/csrf";
import type { BffFailure, BffResult, Json } from "@/lib/bff-result";
import { SessionError } from "@/lib/session.server";
import { callRawAsSession, type RawSessionCallDeps, type SessionCallContext, type SessionCallDeps } from "@/lib/session-call.server";

const MIB = 1024 * 1024;

/** The file limit of the contract (`ResponseEmployeeImportConfig.max_file_bytes`, BR24). The screen reads the live value. */
export const IMPORT_FILE_LIMIT_BYTES = 5 * MIB;
/** The file limit plus the room of the multipart envelope (the Talenta fields and the boundaries). */
const IMPORT_BODY_LIMIT_BYTES = IMPORT_FILE_LIMIT_BYTES + 64 * 1024;

/** The upload: the file and the two declared fields `company_code` and `work_arrangement` (BR60, BR66). No other field passes. */
export const EMPLOYEE_IMPORT_UPLOAD_RULE: CsvUploadRule = {
  apiPath: "/api/app/employee/import/batches",
  bodyLimitBytes: IMPORT_BODY_LIMIT_BYTES,
  maxFileBytes: IMPORT_FILE_LIMIT_BYTES,
  fields: ["company_code", "work_arrangement"],
};

/** The template download (BR62, BR66). The API sends the bytes; the route streams them. */
export const EMPLOYEE_IMPORT_DOWNLOAD_RULE: CsvDownloadRule = {
  apiPath: "/api/app/employee/import/template",
};

/** The handler of `POST /api/files/employee-import`: the platform upload with the employee rule. The route file calls it. */
export const handleImportUpload = (deps: ImportFileRouteDeps, request: Request): Promise<Response> =>
  handleCsvUpload(deps, request, EMPLOYEE_IMPORT_UPLOAD_RULE);

/** The handler of `GET /api/files/employee-import-template`: the platform download with the employee rule. */
export const handleImportTemplate = (deps: ImportFileRouteDeps, request: Request): Promise<Response> =>
  handleCsvDownload(deps, request, EMPLOYEE_IMPORT_DOWNLOAD_RULE);

const BATCH_ID_PATTERN = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const PASS_THROUGH_HEADERS = ["Content-Type", "Content-Disposition", "Cache-Control"] as const;

export type ImportFileRouteDeps = {
  /** Public origin of this app, without a trailing slash. */
  allowedOrigin: string;
  /** The session of the request. It throws `SessionError` when there is none (BR4). */
  resolveContext: () => Promise<SessionCallContext>;
  callDeps: SessionCallDeps;
  rawCallDeps: RawSessionCallDeps;
};

const respond = (result: BffResult<unknown>, status: number): Response =>
  new Response(JSON.stringify(result), {
    status,
    headers: { "Content-Type": "application/json", "Cache-Control": "private, no-store" },
  });

const refuse = (status: number, message: string, code?: string): Response => {
  const failure: BffFailure = { ok: false, status, message, ...(code ? { body: { code } as Json } : {}) };
  return respond(failure, status);
};

/** The session of the request, or the refusal to send back. */
async function sessionOrRefusal(deps: ImportFileRouteDeps): Promise<SessionCallContext | Response> {
  try {
    return await deps.resolveContext();
  } catch (error) {
    if (error instanceof SessionError) return refuse(error.status, error.message);
    throw error;
  }
}

/** The credential file answer: only three headers of the API pass, and `Cache-Control` is always `no-store` (BR55). The body streams, no copy. */
function streamFile(upstream: Response): Response {
  const headers = new Headers();
  for (const name of PASS_THROUGH_HEADERS) {
    const value = upstream.headers.get(name);
    if (value !== null) headers.set(name, value);
  }
  headers.set("Cache-Control", "no-store");
  return new Response(upstream.body, { status: 200, headers });
}

/**
 * Handles `POST /api/files/employee-import-credentials?batch=<id>`. The first success deletes the stored file, so only
 * a POST runs it: the CSRF check then refuses a cross-site request (BR5, BR55). A second call answers 404 (AB32).
 */
export async function handleImportCredentials(deps: ImportFileRouteDeps, request: Request): Promise<Response> {
  if (request.method.toUpperCase() !== "POST") return refuse(405, "Metode tidak diizinkan");
  if (!isCsrfAllowed(request, deps.allowedOrigin)) return refuse(403, "Permintaan ditolak");
  const context = await sessionOrRefusal(deps);
  if (context instanceof Response) return context;

  const batchId = new URL(request.url).searchParams.get("batch") ?? "";
  if (!BATCH_ID_PATTERN.test(batchId)) return refuse(400, "ID batch tidak valid");

  const result = await callRawAsSession(deps.rawCallDeps, context, "/api/app/employee/import/batches/{id}/credentials", "get", {
    params: { id: batchId },
  });
  return result.ok ? streamFile(result.response) : respond(result, result.status);
}
