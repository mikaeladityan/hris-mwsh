import { BadRequestError, PayloadTooLargeError } from "./errors.js";

// Neutral document file checks (contract §10): 50 MiB, PDF/JPEG/PNG/WebP, magic bytes must match the MIME.
export const DOCUMENT_FILE_MAX_BYTES = 50 * 1024 * 1024;
export const DOCUMENT_FILE_MIME_TYPES = ["application/pdf", "image/jpeg", "image/png", "image/webp"] as const;

export type DocumentFileMime = (typeof DOCUMENT_FILE_MIME_TYPES)[number];
export type DetectedDocumentFile = { mime: DocumentFileMime; extension: "pdf" | "jpg" | "png" | "webp" };

const startsWith = (buf: Buffer, signature: readonly number[], offset = 0): boolean =>
    buf.length >= offset + signature.length && signature.every((byte, index) => buf[offset + index] === byte);

function sniff(buf: Buffer): DetectedDocumentFile | null {
    if (startsWith(buf, [0x25, 0x50, 0x44, 0x46, 0x2d])) return { mime: "application/pdf", extension: "pdf" };
    if (startsWith(buf, [0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])) return { mime: "image/png", extension: "png" };
    if (startsWith(buf, [0xff, 0xd8, 0xff])) return { mime: "image/jpeg", extension: "jpg" };
    if (buf.length >= 12 && buf.toString("ascii", 0, 4) === "RIFF" && buf.toString("ascii", 8, 12) === "WEBP") {
        return { mime: "image/webp", extension: "webp" };
    }
    return null;
}

// Browsers derive File.type from the extension, so the declared MIME must agree with the magic bytes.
export function detectDocumentFile(buf: Buffer, declaredMime: string): DetectedDocumentFile | null {
    const detected = sniff(buf);
    return detected !== null && detected.mime === declaredMime ? detected : null;
}

export function assertDocumentFile(buf: Buffer, declaredMime: string, sizeBytes: number): DetectedDocumentFile {
    if (sizeBytes > DOCUMENT_FILE_MAX_BYTES) throw new PayloadTooLargeError("Ukuran file maksimal 50 MB", "DOCUMENT_FILE_TOO_LARGE");
    const detected = sizeBytes > 0 ? detectDocumentFile(buf, declaredMime) : null;
    if (!detected) throw new BadRequestError("File harus PDF, JPEG, PNG, atau WebP dan isinya sesuai format", "DOCUMENT_FILE_INVALID");
    return detected;
}
