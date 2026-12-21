import { describe, expect, test } from "bun:test";
import { assertDocumentFile, detectDocumentFile, DOCUMENT_FILE_MAX_BYTES, DOCUMENT_FILE_MIME_TYPES } from "../../lib/document-file.js";

const bytes = (...values: number[]) => Buffer.from(values);
const PDF = Buffer.concat([Buffer.from("%PDF-1.7\n"), Buffer.alloc(8)]);
const PNG = bytes(0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0, 0);
const JPEG = bytes(0xff, 0xd8, 0xff, 0xe0, 0, 0);
const WEBP = Buffer.concat([Buffer.from("RIFF"), bytes(0, 0, 0, 0), Buffer.from("WEBPVP8 ")]);

describe("detectDocumentFile", () => {
    test.each([
        [PDF, "application/pdf", "pdf"], [PNG, "image/png", "png"], [JPEG, "image/jpeg", "jpg"], [WEBP, "image/webp", "webp"],
    ] as const)("accepts matching magic bytes and MIME (%#)", (buffer, mime, extension) => {
        expect(detectDocumentFile(buffer, mime)).toEqual({ mime, extension });
    });

    test("rejects content that does not match the declared MIME", () => {
        expect(detectDocumentFile(PNG, "application/pdf")).toBeNull();
        expect(detectDocumentFile(PDF, "image/png")).toBeNull();
    });

    test("rejects unsupported, empty, and truncated content", () => {
        expect(detectDocumentFile(Buffer.from("PK\u0003\u0004zip"), "application/zip")).toBeNull();
        expect(detectDocumentFile(Buffer.from("<svg/>"), "image/svg+xml")).toBeNull();
        expect(detectDocumentFile(Buffer.alloc(0), "application/pdf")).toBeNull();
        expect(detectDocumentFile(bytes(0x89, 0x50), "image/png")).toBeNull();
        expect(detectDocumentFile(Buffer.from("RIFF"), "image/webp")).toBeNull();
    });
});

describe("assertDocumentFile", () => {
    test("uses the contract limit and formats", () => {
        expect(DOCUMENT_FILE_MAX_BYTES).toBe(50 * 1024 * 1024);
        expect(DOCUMENT_FILE_MIME_TYPES).toEqual(["application/pdf", "image/jpeg", "image/png", "image/webp"]);
    });

    test("returns the detected format for a valid file", () => {
        expect(assertDocumentFile(PDF, "application/pdf", PDF.length)).toEqual({ mime: "application/pdf", extension: "pdf" });
    });

    test("rejects a file above 50 MiB with DOCUMENT_FILE_TOO_LARGE (413)", () => {
        expect(() => assertDocumentFile(PDF, "application/pdf", DOCUMENT_FILE_MAX_BYTES + 1))
            .toThrow(expect.objectContaining({ code: "DOCUMENT_FILE_TOO_LARGE", statusCode: 413 }));
    });

    test("accepts a file of exactly 50 MiB", () => {
        expect(assertDocumentFile(PDF, "application/pdf", DOCUMENT_FILE_MAX_BYTES).mime).toBe("application/pdf");
    });

    test("rejects an empty file and a mismatched format with DOCUMENT_FILE_INVALID (400)", () => {
        expect(() => assertDocumentFile(Buffer.alloc(0), "application/pdf", 0))
            .toThrow(expect.objectContaining({ code: "DOCUMENT_FILE_INVALID", statusCode: 400 }));
        expect(() => assertDocumentFile(PNG, "application/pdf", PNG.length))
            .toThrow(expect.objectContaining({ code: "DOCUMENT_FILE_INVALID", statusCode: 400 }));
    });
});
