// The decisions of the create route of the employee form (ADR 0033 §10, permohonan BR13, file-upload skill). No framework
// import: `app/api/permohonan/me/requests.ts` builds the deps, so every refusal here has a test. A request that fails a
// check never reaches the API. Only the part `payload` and up to 3 parts `files` are forwarded; the API checks the
// magic bytes and the business rules again.
import { respond, refuse, type FileRouteDeps } from "@/features/me/file-route.server";
import { isCsrfAllowed } from "@/lib/csrf";
import { SessionError } from "@/lib/session.server";
import { callAsSession, type SessionCallContext } from "@/lib/session-call.server";

const MIB = 1024 * 1024;

/** Limits of the contract (`permohonanMeCreate`): 5 MiB per file, 3 files, JPEG, PNG, PDF. The payload is small JSON. */
export const PERMOHONAN_UPLOAD_RULES = {
    apiPath: "/api/app/permohonan/me/requests",
    /** HR on behalf of an employee (`permohonanCreate`): same parts, same limits. */
    onBehalfApiPath: "/api/app/permohonan/requests",
    maxFileBytes: 5 * MIB,
    maxFiles: 3,
    fileTypes: ["image/jpeg", "image/png", "application/pdf"],
    maxPayloadBytes: 16 * 1024,
    /** Three files, the payload, and the multipart envelope. */
    bodyLimitBytes: 3 * 5 * MIB + 64 * 1024,
} as const;

const textEncoder = new TextEncoder();

/** A JSON object text, or null. An array, a string, a number, and `null` are not a payload. */
function isJsonObject(text: string): boolean {
    try {
        const value: unknown = JSON.parse(text);
        return typeof value === "object" && value !== null && !Array.isArray(value);
    } catch {
        return false;
    }
}

/** Handles `POST /api/permohonan/me/requests`: the checks, then one call to the API with the payload and the files. */
export const handlePermohonanCreateUpload = (deps: FileRouteDeps, request: Request): Promise<Response> =>
    forwardCreate(deps, request, PERMOHONAN_UPLOAD_RULES.apiPath);

/** Handles `POST /api/permohonan/requests` (HR on behalf of an employee, BR11): the same checks, forwarded to the HR operation. */
export const handlePermohonanOnBehalfUpload = (deps: FileRouteDeps, request: Request): Promise<Response> =>
    forwardCreate(deps, request, PERMOHONAN_UPLOAD_RULES.onBehalfApiPath);

async function forwardCreate(
    deps: FileRouteDeps,
    request: Request,
    apiPath: typeof PERMOHONAN_UPLOAD_RULES.apiPath | typeof PERMOHONAN_UPLOAD_RULES.onBehalfApiPath,
): Promise<Response> {
    const rules = PERMOHONAN_UPLOAD_RULES;

    // The global CSRF middleware of `start.ts` runs first; this check keeps the route safe without it.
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
    if (length > rules.bodyLimitBytes) return refuse(413, "Ukuran lampiran terlalu besar", "PAYLOAD_TOO_LARGE");

    let form: FormData;
    try {
        form = await request.formData();
    } catch {
        return refuse(400, "Permintaan permohonan tidak valid");
    }

    // Only `payload` and `files` exist. Any other part, a repeated payload, or a payload that is a file is refused.
    for (const name of new Set(form.keys())) {
        if (name !== "payload" && name !== "files") return refuse(400, "Isian permohonan tidak dikenal");
    }
    const payloads = form.getAll("payload");
    const payload = payloads[0];
    if (payloads.length !== 1 || typeof payload !== "string") return refuse(400, "Kirim tepat satu isian permohonan");
    if (textEncoder.encode(payload).length > rules.maxPayloadBytes) return refuse(413, "Isian permohonan terlalu panjang", "PAYLOAD_TOO_LARGE");
    if (!isJsonObject(payload)) return refuse(422, "Isian permohonan tidak valid", "VALIDATION_ERROR");

    const files = form.getAll("files");
    if (files.length > rules.maxFiles) return refuse(400, "Lampiran paling banyak 3 file");
    const forward = new FormData();
    forward.append("payload", new Blob([payload], { type: "application/json" }));
    for (const item of files) {
        if (!(item instanceof File)) return refuse(400, "Lampiran harus berupa file");
        if (item.size > rules.maxFileBytes) return refuse(413, "Ukuran lampiran terlalu besar", "FILE_TOO_LARGE");
        if (!rules.fileTypes.some((type) => type === item.type)) return refuse(422, "Tipe lampiran harus JPG, PNG, atau PDF", "UNSUPPORTED_FILE_TYPE");
        forward.append("files", item);
    }

    // The own token, never the act-as token: the API route forbids act-as (`x-guards: forbid-act-as`).
    const result = await callAsSession(deps.callDeps, context, apiPath, "post", { formData: forward, tokenKind: "own" });
    return respond(result, result.ok ? 200 : result.status);
}
