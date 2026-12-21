import { createHash } from "node:crypto";
import { ConflictError } from "./errors.js";

export const IDEMPOTENCY_CONFLICT_MESSAGE = "Idempotency key sudah dipakai untuk payload lain";

/** sha256 hex of the canonical request. The caller builds a stable payload (sorted lines, trimmed text). */
export const hashRequest = (canonical: unknown): string =>
    createHash("sha256").update(JSON.stringify(canonical)).digest("hex");

/** A stored request with the same key but another hash is a 409; the code stays per caller. */
export const assertSameRequest = (storedHash: string, requestHash: string, code: string): void => {
    if (storedHash !== requestHash) throw new ConflictError(IDEMPOTENCY_CONFLICT_MESSAGE, code);
};
