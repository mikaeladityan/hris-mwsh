// The decisions of the three employee import file routes (ADR 0033 §10, BR4, BR5; `employee/api.md` → Import).
// No framework import: `app/api/files/employee-import*.ts` builds the deps, so every refusal here has a test.
// A route never forwards a request that failed a check. The CSV downloads stream: no copy of a file stays here (BR55).
import { isCsrfAllowed } from "@/lib/csrf";
import type { BffFailure, BffResult, Json } from "@/lib/bff-result";
import { SessionError } from "@/lib/session.server";
import {
  callAsSession,
  callRawAsSession,
  type RawSessionCallDeps,
  type SessionCallContext,
  type SessionCallDeps,
} from "@/lib/session-call.server";

const MIB = 1024 * 1024;

/** The file limit of the contract (`ResponseEmployeeImportConfig.max_file_bytes`, BR24). The screen reads the live value. */
export const IMPORT_FILE_LIMIT_BYTES = 5 * MIB;
/** The file limit plus the room of the multipart envelope (the Talenta fields and the boundaries). */
const IMPORT_BODY_LIMIT_BYTES = IMPORT_FILE_LIMIT_BYTES + 64 * 1024;

// Contract limits of `RequestEmployeeImportUpload`.
const COMPANY_CODE_MAX = 20;
const WORK_ARRANGEMENT_MAX = 100;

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

/** Handles `POST /api/files/employee-import`: the checks, then one call to the API with the file and the Talenta fields. */
export async function handleImportUpload(deps: ImportFileRouteDeps, request: Request): Promise<Response> {
  // The global CSRF middleware of `start.ts` runs first; this check keeps the route safe without it (BR5).
  if (!isCsrfAllowed(request, deps.allowedOrigin)) return refuse(403, "Permintaan ditolak");

  const context = await sessionOrRefusal(deps);
  if (context instanceof Response) return context;

  // Refuse by the declared length before the body is read.
  const declared = request.headers.get("content-length");
  const length = declared === null ? Number.NaN : Number(declared);
  if (!Number.isInteger(length) || length < 0) return refuse(411, "Panjang permintaan wajib ada");
  if (length > IMPORT_BODY_LIMIT_BYTES) return refuse(413, "Ukuran file melebihi batas 5 MiB", "IMPORT_FILE_TOO_LARGE");

  let form: FormData;
  try {
    form = await request.formData();
  } catch {
    return refuse(400, "Permintaan upload tidak valid");
  }
  const files = form.getAll("file");
  const file = files[0];
  if (files.length !== 1 || !(file instanceof File)) return refuse(400, "Kirim tepat satu file");
  if (file.size > IMPORT_FILE_LIMIT_BYTES) return refuse(413, "Ukuran file melebihi batas 5 MiB", "IMPORT_FILE_TOO_LARGE");
  if (file.size === 0) return refuse(400, "File kosong", "IMPORT_FILE_INVALID");

  const companyCode = String(form.get("company_code") ?? "").trim();
  const workArrangement = String(form.get("work_arrangement") ?? "").trim();
  if (companyCode.length > COMPANY_CODE_MAX || workArrangement.length > WORK_ARRANGEMENT_MAX) {
    return refuse(400, "Parameter Talenta terlalu panjang");
  }

  // Forward the file and the two Talenta fields only: no other field of the browser reaches the API.
  const forward = new FormData();
  forward.append("file", file);
  if (companyCode) forward.append("company_code", companyCode);
  if (workArrangement) forward.append("work_arrangement", workArrangement);
  const result = await callAsSession(deps.callDeps, context, "/api/app/employee/import/batches", "post", { formData: forward });
  return respond(result, result.ok ? 201 : result.status);
}

/** A file answer: only three headers of the API pass. `noStore` forces `no-store` (BR55). The body streams, no copy. */
function streamFile(upstream: Response, noStore: boolean): Response {
  const headers = new Headers();
  for (const name of PASS_THROUGH_HEADERS) {
    const value = upstream.headers.get(name);
    if (value !== null) headers.set(name, value);
  }
  if (noStore || !headers.has("Cache-Control")) headers.set("Cache-Control", noStore ? "no-store" : "private, no-store");
  return new Response(upstream.body, { status: 200, headers });
}

/** Handles `GET /api/files/employee-import-template`. It reads only, so a safe method is enough. */
export async function handleImportTemplate(deps: ImportFileRouteDeps, request: Request): Promise<Response> {
  if (!isCsrfAllowed(request, deps.allowedOrigin)) return refuse(403, "Permintaan ditolak");
  const context = await sessionOrRefusal(deps);
  if (context instanceof Response) return context;

  const result = await callRawAsSession(deps.rawCallDeps, context, "/api/app/employee/import/template", "get");
  return result.ok ? streamFile(result.response, false) : respond(result, result.status);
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
  return result.ok ? streamFile(result.response, true) : respond(result, result.status);
}
