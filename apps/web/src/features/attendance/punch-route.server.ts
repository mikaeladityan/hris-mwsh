// The decisions of the Clock In and Clock Out routes (ADR 0033 §10, attendance BR2, BR5, BR35, BR45, BR46). No framework
// import: `app/api/attendance/*.ts` builds the deps, so every refusal here has a test. A request that fails a check
// never reaches the API. Only the photo and the declared text fields are forwarded; a time, a zone result, an employee id,
// a period number, or a flag from the browser is refused with 422, like the API does (AC3, AC45, AC59).
import { respond, refuse, type FileRouteDeps } from "@/features/me/file-route.server";
import { isCsrfAllowed } from "@/lib/csrf";
import { SessionError } from "@/lib/session.server";
import type { PunchKind } from "./punch-upload";
import { callAsSession, type SessionCallContext } from "@/lib/session-call.server";

const MIB = 1024 * 1024;

/** The text fields of `RequestAttendancePunch` (contract). Nothing else travels with the photo. */
export const PUNCH_FIELDS = [
  "challenge",
  "latitude",
  "longitude",
  "accuracy_m",
  "position_at",
  "device_id",
  "idempotency_key",
  "note",
] as const;

/**
 * Limits of the contract: a photo of 2 MiB at most (BR45). The body limit counts the multipart envelope and the text
 * fields (eight fields of 2 KiB at most, plus the part headers).
 */
export const PUNCH_RULES = {
  "clock-in": { apiPath: "/api/app/attendance/me/clock-in" },
  "clock-out": { apiPath: "/api/app/attendance/me/clock-out" },
  maxPhotoBytes: 2 * MIB,
  bodyLimitBytes: 2 * MIB + 32 * 1024,
  maxFieldBytes: 2048,
} as const;

const PHOTO_TYPES: readonly string[] = ["image/jpeg", "image/png", "image/webp"];
const FIELDS: ReadonlySet<string> = new Set(PUNCH_FIELDS);
const textEncoder = new TextEncoder();

const invalid = (message: string): Response => refuse(422, message, "VALIDATION_ERROR");

/** Handles `POST /api/attendance/<kind>`: the checks, then one call to the API with the photo and the declared fields. */
export async function handlePunchUpload(deps: FileRouteDeps, request: Request, kind: PunchKind): Promise<Response> {
  const rule = PUNCH_RULES[kind];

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
  if (length > PUNCH_RULES.bodyLimitBytes) return refuse(413, "Ukuran foto terlalu besar", "PAYLOAD_TOO_LARGE");

  let form: FormData;
  try {
    form = await request.formData();
  } catch {
    return refuse(400, "Permintaan absen tidak valid");
  }

  const forward = new FormData();
  const seen = new Set<string>();
  for (const [name, value] of form.entries()) {
    if (name === "photo") continue;
    // A field that the rule does not name, a repeated field, or a file in a text field never reaches the API.
    if (!FIELDS.has(name) || seen.has(name) || typeof value !== "string") return invalid("Isian absen tidak dikenal");
    if (textEncoder.encode(value).length > PUNCH_RULES.maxFieldBytes) return invalid("Isian absen terlalu panjang");
    seen.add(name);
    forward.append(name, value);
  }

  const photos = form.getAll("photo");
  const photo = photos[0];
  if (photos.length !== 1 || !(photo instanceof File)) return refuse(400, "Kirim tepat satu foto");
  if (photo.size > PUNCH_RULES.maxPhotoBytes) return refuse(413, "Ukuran foto terlalu besar", "PAYLOAD_TOO_LARGE");
  if (!PHOTO_TYPES.includes(photo.type)) return refuse(422, "Tipe foto harus JPEG, PNG, atau WebP", "UNSUPPORTED_IMAGE_TYPE");

  forward.append("photo", photo);
  // The own token, never the act-as token: an acting admin cannot punch for the target (BR35).
  const result = await callAsSession(deps.callDeps, context, rule.apiPath, "post", { formData: forward, tokenKind: "own" });
  return respond(result, result.ok ? 200 : result.status);
}
