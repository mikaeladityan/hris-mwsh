// The decisions of the file routes (ADR 0033 §10, BR4, BR5). No framework import: `app/api/files/*.ts` builds the deps,
// so every refusal here has a test. One route per file action. A route never forwards a request that failed a check.
import { isCsrfAllowed } from "@/lib/csrf";
import type { BffFailure, BffResult, Json } from "@/lib/bff-result";
import { SessionError } from "@/lib/session.server";
import { callAsSession, type SessionCallContext, type SessionCallDeps } from "@/lib/session-call.server";

const MIB = 1024 * 1024;

export type FileKind = "avatar" | "signature";

/**
 * Today's limits (contract: `meUploadPhoto`, `meUploadSignature`). The body limit counts the multipart envelope; the
 * file limit counts the image. JPEG, PNG, and WebP only.
 */
export const FILE_RULES = {
  avatar: { apiPath: "/api/app/me/photo", bodyLimitBytes: 6 * MIB, maxFileBytes: 5 * MIB },
  signature: { apiPath: "/api/app/me/signature", bodyLimitBytes: 3 * MIB, maxFileBytes: 2 * MIB },
} as const;

const IMAGE_TYPES: readonly string[] = ["image/jpeg", "image/png", "image/webp"];

export type FileRouteDeps = {
  /** Public origin of this app, without a trailing slash. */
  allowedOrigin: string;
  /** The session of the request. It throws `SessionError` when there is none (BR4). */
  resolveContext: () => Promise<SessionCallContext>;
  callDeps: SessionCallDeps;
};

export const respond = (result: BffResult<unknown>, status: number): Response =>
  new Response(JSON.stringify(result), {
    status,
    headers: { "Content-Type": "application/json", "Cache-Control": "private, no-store" },
  });

export const refuse = (status: number, message: string, code?: string): Response => {
  const failure: BffFailure = { ok: false, status, message, ...(code ? { body: { code } as Json } : {}) };
  return respond(failure, status);
};

/** Handles `POST /api/files/<kind>`: the checks, then one call to the API with only the file. */
export async function handleFileUpload(deps: FileRouteDeps, request: Request, kind: FileKind): Promise<Response> {
  const rules = FILE_RULES[kind];

  // The global CSRF middleware of `start.ts` runs first; this check keeps the route safe without it (BR5).
  if (!isCsrfAllowed(request, deps.allowedOrigin)) return refuse(403, "Permintaan ditolak");

  let context: SessionCallContext;
  try {
    context = await deps.resolveContext();
  } catch (error) {
    if (error instanceof SessionError) return refuse(error.status, error.message);
    throw error;
  }

  // Refuse by the declared length before the body is read.
  const declared = request.headers.get("content-length");
  const length = declared === null ? Number.NaN : Number(declared);
  if (!Number.isInteger(length) || length < 0) return refuse(411, "Panjang permintaan wajib ada");
  if (length > rules.bodyLimitBytes) return refuse(413, "Ukuran file terlalu besar", "PAYLOAD_TOO_LARGE");

  let form: FormData;
  try {
    form = await request.formData();
  } catch {
    return refuse(400, "Permintaan upload tidak valid");
  }
  const files = form.getAll("file");
  const file = files[0];
  if (files.length !== 1 || !(file instanceof File)) return refuse(400, "Kirim tepat satu file");
  if (file.size > rules.maxFileBytes) return refuse(413, "Ukuran gambar terlalu besar", "IMAGE_TOO_LARGE");
  if (!IMAGE_TYPES.includes(file.type)) return refuse(422, "Tipe gambar harus JPEG, PNG, atau WebP", "UNSUPPORTED_IMAGE_TYPE");

  // Forward only the file: no other field of the browser reaches the API.
  const forward = new FormData();
  forward.append("file", file);
  const result = await callAsSession(deps.callDeps, context, rules.apiPath, "post", { formData: forward });
  return respond(result, result.ok ? 200 : result.status);
}
