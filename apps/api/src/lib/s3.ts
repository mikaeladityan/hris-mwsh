import { S3Client } from "bun";
import { env } from "../config/env.js";
import { StorageError } from "./errors.js";

const client = new S3Client({
    bucket: env.S3_BUCKET,
    region: env.S3_REGION,
    accessKeyId: env.S3_ACCESS_KEY_ID,
    secretAccessKey: env.S3_SECRET_ACCESS_KEY,
    ...(env.S3_ENDPOINT ? { endpoint: env.S3_ENDPOINT } : {}),
});

export function generateKey(module: string, entityId: string, ext: string): string {
    const clean = ext.replace(/^\./, "");
    return `${module}/${entityId}/${crypto.randomUUID()}.${clean}`;
}

export async function putObject(key: string, buf: Buffer, contentType: string): Promise<void> {
    try {
        await client.file(key).write(buf, { type: contentType });
    } catch {
        throw new StorageError("Gagal mengunggah file. Coba lagi.", "S3_UPLOAD_ERROR");
    }
}

export async function deleteObject(key: string): Promise<void> {
    try {
        await client.file(key).delete();
    } catch {
        throw new StorageError("Gagal menghapus file. Coba lagi.", "S3_DELETE_ERROR");
    }
}

/**
 * Bun 1.4.5 `S3File.presign()` throws "Failed to retrieve S3 content. Are the credentials correct?"
 * when the query-encoded Content-Disposition is more than 512 characters. Bun keeps only
 * A-Z a-z 0-9 - _ . ~ raw; every other byte (including % ' ( ) * ; = space) counts as 3 characters.
 * The key length has no effect. Keep every header within this limit.
 */
export const CONTENT_DISPOSITION_QUERY_LIMIT = 512;

// A real document or image extension is short (.pdf, .jpeg, .xlsx). A longer suffix after the last dot is
// part of the name (for example "Laporan.Bulanan Desember 2026"), so it is trimmed like the rest of the name.
const MAX_EXTENSION_LENGTH = 16;

// Length of a header after Bun encodes it for the presigned query string.
const queryEncodedLength = (header: string): number =>
    Array.from(new TextEncoder().encode(header)).reduce(
        (sum, byte) => sum + (/[A-Za-z0-9\-_.~]/.test(String.fromCharCode(byte)) ? 1 : 3),
        0,
    );

// encodeURIComponent keeps ' ( ) * raw; RFC 5987 attr-char excludes them, so encode these four too.
const encodeRfc5987 = (value: string): string =>
    encodeURIComponent(value).replace(/['()*]/g, (char) => `%${char.charCodeAt(0).toString(16).toUpperCase()}`);

/**
 * Builds a Content-Disposition header with an RFC 5987 `filename*`. The encoding keeps quotes, CR/LF,
 * and other control characters in the file name out of the header. When the header is too long for
 * Bun to sign, characters leave the end of the base name (by code point); the extension stays. The
 * extension is the suffix from the last dot, when that dot is not the first character and the suffix
 * has at most MAX_EXTENSION_LENGTH characters. A name without such an extension is trimmed from its end.
 */
export function buildContentDisposition(
    disposition: "inline" | "attachment",
    fileName: string,
    fallbackName: string,
): string {
    const prefix = `${disposition}; filename*=UTF-8''`;
    const fits = (name: string) => queryEncodedLength(prefix + encodeRfc5987(name)) <= CONTENT_DISPOSITION_QUERY_LIMIT;
    const name = fileName || fallbackName;
    if (fits(name)) return prefix + encodeRfc5987(name);

    const dot = name.lastIndexOf(".");
    const hasExtension = dot > 0 && name.length - dot <= MAX_EXTENSION_LENGTH;
    const extension = hasExtension ? name.slice(dot) : "";
    const base = Array.from(hasExtension ? name.slice(0, dot) : name);
    while (base.length > 1 && !fits(base.join("") + extension)) base.pop();
    return prefix + encodeRfc5987(base.join("") + extension);
}

export function presignUrl(
    key: string,
    expiresIn: number = env.S3_PRESIGNED_TTL_SEC,
    options: { contentDisposition?: string } = {},
): string {
    try {
        return client.file(key).presign({ method: "GET", expiresIn, ...options });
    } catch {
        throw new StorageError("Gagal membuat tautan file. Coba lagi.", "S3_PRESIGN_ERROR");
    }
}

export function presignPutUrl(
    key: string,
    contentType: string,
    expiresIn: number = env.S3_PRESIGNED_TTL_SEC,
): string {
    try {
        return client.file(key).presign({ method: "PUT", type: contentType, expiresIn });
    } catch {
        throw new StorageError("Gagal membuat tautan file. Coba lagi.", "S3_PRESIGN_ERROR");
    }
}

export function keyFromUrl(url: string): string {
    return new URL(url).pathname.replace(/^\/+/, "");
}
