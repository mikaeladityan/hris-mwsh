import { describe, test, expect, beforeAll, afterAll, beforeEach, spyOn } from "bun:test";
import prisma from "../../../config/prisma.js";
import * as s3Lib from "../../../lib/s3.js";
import * as imageLib from "../../../lib/image.js";
import {
    getSignature,
    uploadSignature,
    deleteSignature,
} from "../../../modules/application/me/signature/signature.service.js";
import {
    AppError, ConflictError, ImageProcessError, NotFoundError, StorageError, ValidationError,
} from "../../../lib/errors.js";

// spyOn (not mock.module) keeps mocks scoped to this file.
const mockPutObject    = spyOn(s3Lib, "putObject").mockImplementation(async () => {});
const mockDeleteObject = spyOn(s3Lib, "deleteObject").mockImplementation(async () => {});
const mockPresignUrl   = spyOn(s3Lib, "presignUrl").mockImplementation((key: string) => `https://cdn.example.com/${key}`);
const mockToWebp       = spyOn(imageLib, "toWebp").mockImplementation(async (buf: Buffer) => buf);
let keySeq = 0;
const mockGenerateKey  = spyOn(s3Lib, "generateKey").mockImplementation(
    (module: string, entityId: string) => `${module}/${entityId}/key-${++keySeq}.webp`,
);

const PREFIX = `sigsvc-${Date.now()}`;
let ownerA: { accountId: string; userId: string };
let ownerB: { accountId: string; userId: string };

async function createOwner(suffix: string) {
    const staffRole = await prisma.role.findUniqueOrThrow({ where: { slug: "staff" } });
    const account = await prisma.account.create({
        data: { email: `${PREFIX}-${suffix}@example.com`, password: "dummy", status: "ACTIVE", role_id: staffRole.id },
    });
    const user = await prisma.user.create({ data: { account_id: account.id, first_name: "Sig", last_name: suffix } });
    return { accountId: account.id, userId: user.id };
}

const PNG_MAGIC = [0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a];

// Content starts with the PNG signature so the magic-byte check passes;
// toWebp is mocked, so the rest of the bytes do not need to decode.
function pngFile(bytes = 16, type = "image/png") {
    const buf = new Uint8Array(bytes);
    buf.set(PNG_MAGIC.slice(0, bytes));
    return new File([buf], "ttd.png", { type });
}

beforeAll(async () => {
    ownerA = await createOwner("a");
    ownerB = await createOwner("b");
});

beforeEach(async () => {
    await prisma.userSignature.deleteMany({ where: { user_id: { in: [ownerA.userId, ownerB.userId] } } });
    mockPutObject.mockClear();
    mockDeleteObject.mockClear();
});

afterAll(async () => {
    await prisma.account.deleteMany({ where: { email: { startsWith: PREFIX } } });
    mockPutObject.mockRestore();
    mockDeleteObject.mockRestore();
    mockPresignUrl.mockRestore();
    mockToWebp.mockRestore();
    mockGenerateKey.mockRestore();
});

describe("getSignature", () => {
    test("returns null when the user has no active signature", async () => {
        expect(await getSignature(ownerA.userId)).toBeNull();
    });
});

describe("uploadSignature", () => {
    test("first upload stores the object and creates one active row", async () => {
        const result = await uploadSignature(ownerA, pngFile());

        expect(mockPutObject).toHaveBeenCalledTimes(1);
        const [key, , contentType] = mockPutObject.mock.calls[0]!;
        expect(key).toStartWith(`signatures/${ownerA.accountId}/`);
        expect(contentType).toBe("image/webp");

        const rows = await prisma.userSignature.findMany({ where: { user_id: ownerA.userId } });
        expect(rows).toHaveLength(1);
        expect(rows[0]!.deactivated_at).toBeNull();
        expect(result).toEqual({ id: rows[0]!.id, url: `https://cdn.example.com/${key}`, created_at: rows[0]!.created_at });
        expect(await getSignature(ownerA.userId)).toEqual(result);
    });

    test("second upload deactivates the old row, keeps it, and never deletes its object", async () => {
        const first = await uploadSignature(ownerA, pngFile());
        const second = await uploadSignature(ownerA, pngFile());

        const rows = await prisma.userSignature.findMany({ where: { user_id: ownerA.userId }, orderBy: { created_at: "asc" } });
        expect(rows).toHaveLength(2);
        expect(rows.find((r) => r.id === first.id)!.deactivated_at).toBeInstanceOf(Date);
        expect(rows.find((r) => r.id === second.id)!.deactivated_at).toBeNull();
        expect(mockDeleteObject).not.toHaveBeenCalled();
    });

    test("rejects an unsupported MIME type with 422 and stores nothing", async () => {
        const err = await uploadSignature(ownerA, pngFile(16, "image/gif")).catch((e: unknown) => e);
        expect(err).toBeInstanceOf(ValidationError);
        expect((err as ValidationError).statusCode).toBe(422);
        expect(mockPutObject).not.toHaveBeenCalled();
    });

    test("rejects a file larger than 2 MB with 413", async () => {
        const err = await uploadSignature(ownerA, pngFile(2 * 1024 * 1024 + 1)).catch((e: unknown) => e);
        expect(err).toBeInstanceOf(AppError);
        expect((err as AppError).statusCode).toBe(413);
        expect((err as AppError).code).toBe("IMAGE_TOO_LARGE");
        expect(mockPutObject).not.toHaveBeenCalled();
    });

    test("removes the just-uploaded object when the transaction fails", async () => {
        const missingUser = { accountId: ownerA.accountId, userId: "00000000-0000-0000-0000-000000000099" };
        await expect(uploadSignature(missingUser, pngFile())).rejects.toThrow();
        const [uploadedKey] = mockPutObject.mock.calls[0]!;
        expect(mockDeleteObject).toHaveBeenCalledWith(uploadedKey);
    });

    test("concurrent uploads leave exactly one active row; losers get 409", async () => {
        const results = await Promise.allSettled([
            uploadSignature(ownerA, pngFile()),
            uploadSignature(ownerA, pngFile()),
            uploadSignature(ownerA, pngFile()),
        ]);
        const active = await prisma.userSignature.count({ where: { user_id: ownerA.userId, deactivated_at: null } });
        expect(active).toBe(1);
        for (const r of results) {
            if (r.status === "rejected") expect(r.reason).toBeInstanceOf(ConflictError);
        }
        expect(results.some((r) => r.status === "fulfilled")).toBe(true);
    });

    test("presign failure after commit keeps the committed row and its object", async () => {
        mockPresignUrl.mockImplementationOnce(() => { throw new Error("presign boom"); });

        await expect(uploadSignature(ownerA, pngFile())).rejects.toThrow("presign boom");

        const active = await prisma.userSignature.findFirstOrThrow({ where: { user_id: ownerA.userId, deactivated_at: null } });
        const [uploadedKey] = mockPutObject.mock.calls[0]!;
        expect(active.file_key).toBe(uploadedKey);
        expect(mockDeleteObject).not.toHaveBeenCalled();
    });
});

describe("uploadSignature rejections keep the existing active signature", () => {
    let existing: { id: string; file_key: string };

    beforeEach(async () => {
        const uploaded = await uploadSignature(ownerA, pngFile());
        existing = await prisma.userSignature.findUniqueOrThrow({ where: { id: uploaded.id }, select: { id: true, file_key: true } });
        mockPutObject.mockClear();
        mockDeleteObject.mockClear();
    });

    async function expectExistingUnchanged() {
        const rows = await prisma.userSignature.findMany({ where: { user_id: ownerA.userId } });
        expect(rows).toHaveLength(1);
        expect(rows[0]!.id).toBe(existing.id);
        expect(rows[0]!.deactivated_at).toBeNull();
        expect(mockDeleteObject).not.toHaveBeenCalledWith(existing.file_key);
    }

    test("unsupported MIME", async () => {
        await expect(uploadSignature(ownerA, pngFile(16, "image/gif"))).rejects.toThrow(ValidationError);
        expect(mockPutObject).not.toHaveBeenCalled();
        await expectExistingUnchanged();
    });

    test("file larger than 2 MB", async () => {
        await expect(uploadSignature(ownerA, pngFile(2 * 1024 * 1024 + 1))).rejects.toThrow(AppError);
        expect(mockPutObject).not.toHaveBeenCalled();
        await expectExistingUnchanged();
    });

    test("non-image content declared as image/png (422, nothing stored)", async () => {
        const fake = new File([new TextEncoder().encode("not an image at all")], "ttd.png", { type: "image/png" });
        const err = await uploadSignature(ownerA, fake).catch((e: unknown) => e);
        expect(err).toBeInstanceOf(ValidationError);
        expect(mockPutObject).not.toHaveBeenCalled();
        await expectExistingUnchanged();
    });

    test("GIF content renamed to .png (422)", async () => {
        const gif = new File([new TextEncoder().encode("GIF89a\x01\x00\x01\x00")], "ttd.png", { type: "image/png" });
        await expect(uploadSignature(ownerA, gif)).rejects.toThrow(ValidationError);
        expect(mockPutObject).not.toHaveBeenCalled();
    });

    test("corrupt image (toWebp fails)", async () => {
        mockToWebp.mockImplementationOnce(async () => { throw new ImageProcessError(); });
        await expect(uploadSignature(ownerA, pngFile())).rejects.toThrow(ImageProcessError);
        expect(mockPutObject).not.toHaveBeenCalled();
        await expectExistingUnchanged();
    });

    test("S3 upload failure", async () => {
        mockPutObject.mockImplementationOnce(async () => { throw new StorageError("Gagal mengunggah file. Coba lagi.", "S3_UPLOAD_ERROR"); });
        await expect(uploadSignature(ownerA, pngFile())).rejects.toThrow(StorageError);
        await expectExistingUnchanged();
    });

    test("real transaction failure rolls back the deactivation and removes only the new object", async () => {
        // Real DB error inside the transaction (no Prisma mock): file_key is VARCHAR(255), so a
        // 300-char key makes the INSERT fail AFTER updateMany deactivated the existing row.
        const tooLongKey = `signatures/${ownerA.accountId}/${"x".repeat(300)}.webp`;
        mockGenerateKey.mockImplementationOnce(() => tooLongKey);

        await expect(uploadSignature(ownerA, pngFile())).rejects.toThrow();

        expect(mockPutObject).toHaveBeenCalledWith(tooLongKey, expect.anything(), "image/webp");
        expect(mockDeleteObject).toHaveBeenCalledTimes(1);
        expect(mockDeleteObject).toHaveBeenCalledWith(tooLongKey);
        // Rollback: the previously active row is active again and untouched.
        await expectExistingUnchanged();
    });
});

describe("deleteSignature", () => {
    test("deactivates the active row without deleting the object", async () => {
        const uploaded = await uploadSignature(ownerA, pngFile());
        expect(await deleteSignature(ownerA.userId)).toEqual({ ok: true });

        const row = await prisma.userSignature.findUniqueOrThrow({ where: { id: uploaded.id } });
        expect(row.deactivated_at).toBeInstanceOf(Date);
        expect(await getSignature(ownerA.userId)).toBeNull();
        expect(mockDeleteObject).not.toHaveBeenCalled();
    });

    test("throws 404 when there is no active signature", async () => {
        await expect(deleteSignature(ownerA.userId)).rejects.toThrow(NotFoundError);
    });

    test("is scoped to its owner", async () => {
        await uploadSignature(ownerB, pngFile());
        await expect(deleteSignature(ownerA.userId)).rejects.toThrow(NotFoundError);
        expect(await getSignature(ownerB.userId)).not.toBeNull();
    });
});
