import { describe, test, expect, mock, beforeEach, afterAll } from "bun:test";
import { StorageError } from "../../lib/errors.js";

// --- Mock setup MUST come before any import of s3.ts ---
const mockWrite = mock(() => Promise.resolve());
const mockDelete = mock(() => Promise.resolve());
const mockPresign = mock(
    () => "https://bucket.r2.dev/test/id/uuid.webp?sig=abc",
);

import { S3Client } from "bun";
import { spyOn } from "bun:test";
import {
    generateKey,
    putObject,
    deleteObject,
    presignUrl,
    presignPutUrl,
    keyFromUrl,
} from "../../lib/s3.js";

const fileSpy = spyOn(S3Client.prototype, "file").mockImplementation((_key: string) => {
    return { write: mockWrite, delete: mockDelete, presign: mockPresign } as any;
});

// The spy patches the shared Bun prototype; a later file in the same process (s3.presign-limit.test.ts)
// needs the real presign, so restore it.
afterAll(() => {
    fileSpy.mockRestore();
});

beforeEach(() => {
    mockWrite.mockClear();
    mockDelete.mockClear();
    mockPresign.mockClear();
});

describe("generateKey", () => {
    test("returns module/entityId/uuid.ext format", () => {
        const key = generateKey("accounts", "entity-123", "webp");
        expect(key).toMatch(/^accounts\/entity-123\/[0-9a-f-]{36}\.webp$/);
    });

    test("strips leading dot from extension", () => {
        const key = generateKey("docs", "id1", ".pdf");
        expect(key).toMatch(/^docs\/id1\/[0-9a-f-]{36}\.pdf$/);
    });

    test("each call produces a unique key", () => {
        const a = generateKey("m", "e", "webp");
        const b = generateKey("m", "e", "webp");
        expect(a).not.toBe(b);
    });
});

describe("putObject", () => {
    test("calls file.write with buffer and content-type", async () => {
        const buf = Buffer.from("data");
        await putObject("accounts/id/uuid.webp", buf, "image/webp");
        expect(mockWrite).toHaveBeenCalledTimes(1);
        expect(mockWrite).toHaveBeenCalledWith(buf, { type: "image/webp" });
    });

    test("throws StorageError on S3 failure", async () => {
        mockWrite.mockImplementationOnce(() =>
            Promise.reject(new Error("network")),
        );
        const error = await putObject("k", Buffer.from("x"), "image/webp").catch((caught: unknown) => caught);
        expect(error).toBeInstanceOf(StorageError);
        expect((error as StorageError).message).toBe("Gagal mengunggah file. Coba lagi.");
        expect((error as StorageError).code).toBe("S3_UPLOAD_ERROR");
    });
});

describe("deleteObject", () => {
    test("calls file.delete", async () => {
        await deleteObject("accounts/id/uuid.webp");
        expect(mockDelete).toHaveBeenCalledTimes(1);
    });

    test("throws StorageError on S3 failure", async () => {
        mockDelete.mockImplementationOnce(() =>
            Promise.reject(new Error("forbidden")),
        );
        const error = await deleteObject("k").catch((caught: unknown) => caught);
        expect(error).toBeInstanceOf(StorageError);
        expect((error as StorageError).message).toBe("Gagal menghapus file. Coba lagi.");
        expect((error as StorageError).code).toBe("S3_DELETE_ERROR");
    });
});

describe("presignUrl", () => {
    test("calls file.presign with method GET and expiresIn", () => {
        presignUrl("accounts/id/uuid.webp");
        expect(mockPresign).toHaveBeenCalledWith({
            method: "GET",
            expiresIn: 3600,
        });
    });

    test("accepts custom expiresIn", () => {
        presignUrl("accounts/id/uuid.webp", 900);
        expect(mockPresign).toHaveBeenCalledWith({
            method: "GET",
            expiresIn: 900,
        });
    });

    test("returns the signed URL string", () => {
        const url = presignUrl("accounts/id/uuid.webp");
        expect(url).toBe("https://bucket.r2.dev/test/id/uuid.webp?sig=abc");
    });

    test("maps a signing error to StorageError S3_PRESIGN_ERROR", () => {
        mockPresign.mockImplementationOnce(() => {
            throw new Error("Failed to retrieve S3 content. Are the credentials correct?");
        });
        expect(() => presignUrl("accounts/id/uuid.webp")).toThrow(StorageError);
        mockPresign.mockImplementationOnce(() => {
            throw new Error("boom");
        });
        try {
            presignUrl("accounts/id/uuid.webp");
            throw new Error("expected presignUrl to throw");
        } catch (error) {
            expect(error).toMatchObject({ code: "S3_PRESIGN_ERROR", statusCode: 502 });
        }
    });
});

describe("presignPutUrl", () => {
    test("calls file.presign with method PUT, type, and expiresIn", () => {
        presignPutUrl("docs/id/uuid.pdf", "application/pdf");
        expect(mockPresign).toHaveBeenCalledWith({
            method: "PUT",
            type: "application/pdf",
            expiresIn: 3600,
        });
    });

    test("accepts custom expiresIn", () => {
        presignPutUrl("docs/id/uuid.pdf", "application/pdf", 1800);
        expect(mockPresign).toHaveBeenCalledWith({
            method: "PUT",
            type: "application/pdf",
            expiresIn: 1800,
        });
    });
});

describe("presignPutUrl errors", () => {
    test("maps a signing error to StorageError S3_PRESIGN_ERROR", () => {
        mockPresign.mockImplementationOnce(() => {
            throw new Error("boom");
        });
        expect(() => presignPutUrl("docs/id/uuid.pdf", "application/pdf")).toThrow(StorageError);
    });
});

describe("keyFromUrl", () => {
    test("extracts key from virtual-hosted presigned URL", () => {
        const url =
            "https://bucket.r2.dev/accounts/abc123/uuid.webp?X-Amz-Credential=xxx";
        expect(keyFromUrl(url)).toBe("accounts/abc123/uuid.webp");
    });

    test("strips leading slash", () => {
        const url = "https://bucket.r2.dev/docs/id/file.pdf";
        expect(keyFromUrl(url)).toBe("docs/id/file.pdf");
    });
});
