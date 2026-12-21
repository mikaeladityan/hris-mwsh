import { describe, test, expect, beforeAll, afterAll, spyOn } from "bun:test";
import prisma from "../../config/prisma.js";
import { hashPassword } from "../../lib/password.js";
import * as s3Lib    from "../../lib/s3.js";
import * as imageLib from "../../lib/image.js";
import {
    getProfile, updateProfile, changePassword, uploadPhoto, deletePhoto,
} from "../../modules/application/me/me.service.js";
import { UnauthorizedError, ValidationError, AppError } from "../../lib/errors.js";
import { ResponseMeProfileSchema } from "../../modules/application/me/me.schema.js";

// Use spyOn (not mock.module) so the mock is scoped to this file and doesn't
// bleed into s3.test.ts / image.test.ts which test the real implementations.
const mockPutObject    = spyOn(s3Lib,    "putObject").mockImplementation(async () => {});
const mockDeleteObject = spyOn(s3Lib,    "deleteObject").mockImplementation(async () => {});
const mockPresignUrl   = spyOn(s3Lib,    "presignUrl").mockImplementation((key: string) => `https://cdn.example.com/${key}`);
const mockGenerateKey  = spyOn(s3Lib,    "generateKey").mockImplementation(() => "accounts/acc-id/uuid.webp");
const mockToWebp       = spyOn(imageLib, "toWebp").mockImplementation(async (buf: Buffer) => buf);

const PREFIX = `mesvc-${Date.now()}`;
let accountId: string;
let userId: string;

beforeAll(async () => {
    const staffRole = await prisma.role.findUniqueOrThrow({ where: { slug: "staff" } });

    const account = await prisma.account.create({
        data: {
            email:       `${PREFIX}@example.com`,
            password:    await hashPassword("OldPassword1!"),
            status:      "ACTIVE",
            role_id: staffRole.id,
        },
    });
    accountId = account.id;

    const user = await prisma.user.create({
        data: {
            account_id: account.id,
            first_name: "Test",
            last_name:  "User",
            phone:      "08111",
            whatsapp:   "08222",
        },
    });
    userId = user.id;
});

afterAll(async () => {
    await prisma.account.deleteMany({ where: { email: { startsWith: PREFIX } } });
    mockPutObject.mockRestore();
    mockDeleteObject.mockRestore();
    mockPresignUrl.mockRestore();
    mockGenerateKey.mockRestore();
    mockToWebp.mockRestore();
});

describe("getProfile", () => {
    test("returns full profile shape", async () => {
        const result = await getProfile(accountId);
        expect(result.account.id).toBe(accountId);
        expect(result.account.email).toBe(`${PREFIX}@example.com`);
        expect(result.account.status).toBe("ACTIVE");
        expect(result.account.role).toEqual({
            slug: "staff",
            name: "Test Unit · Staff",
            division: { name: "Test Unit", slug: "test-unit" },
            position: { name: "Staff", slug: "staff" },
        });
        expect(ResponseMeProfileSchema.safeParse(result).success).toBe(true);
        expect(result.profile.first_name).toBe("Test");
        expect(result.profile.last_name).toBe("User");
        expect(result.profile.phone).toBe("08111");
        expect(result.profile.whatsapp).toBe("08222");
        expect(result.profile.photo).toBeNull();
    });

    test("generates presigned URL when photo key exists", async () => {
        await prisma.user.update({ where: { id: userId }, data: { photo: "accounts/acc/key.webp" } });
        const result = await getProfile(accountId);
        expect(result.profile.photo).toContain("cdn.example.com");
        await prisma.user.update({ where: { id: userId }, data: { photo: null } });
    });

    test("throws UnauthorizedError for unknown accountId", async () => {
        await expect(getProfile("00000000-0000-0000-0000-000000000000")).rejects.toThrow(UnauthorizedError);
    });
});

describe("updateProfile", () => {
    test("updates first_name and last_name", async () => {
        const result = await updateProfile(accountId, { first_name: "Updated", last_name: "Name" });
        expect(result.profile.first_name).toBe("Updated");
        expect(result.profile.last_name).toBe("Name");
    });

    test("absent field is not changed", async () => {
        const before = await getProfile(accountId);
        const result = await updateProfile(accountId, { first_name: "NewFirst" });
        expect(result.profile.last_name).toBe(before.profile.last_name);
    });

    test("null clears nullable field", async () => {
        const result = await updateProfile(accountId, { last_name: null });
        expect(result.profile.last_name).toBeNull();
    });

    test("null clears phone", async () => {
        const result = await updateProfile(accountId, { phone: null });
        expect(result.profile.phone).toBeNull();
    });
});

describe("changePassword", () => {
    test("happy path — updates password and revokes all refresh tokens", async () => {
        // Create a refresh token to verify revocation
        await prisma.refreshToken.create({
            data: {
                jti:        `jti-${PREFIX}`,
                family_id:  `fam-${PREFIX}`,
                account_id: accountId,
                expires_at: new Date(Date.now() + 86400000),
            },
        });

        const result = await changePassword(accountId, {
            current_password: "OldPassword1!",
            new_password:     "NewPassword2@",
        });
        expect(result.ok).toBe(true);

        const token = await prisma.refreshToken.findUnique({ where: { jti: `jti-${PREFIX}` } });
        expect(token?.revoked_at).not.toBeNull();
    });

    test("wrong current_password throws UnauthorizedError", async () => {
        await expect(
            changePassword(accountId, { current_password: "WrongPassword!", new_password: "NewPass1@" })
        ).rejects.toThrow(UnauthorizedError);
    });
});

describe("uploadPhoto", () => {
    test("calls toWebp, generateKey, putObject and returns presigned URL", async () => {
        mockPutObject.mockClear();
        mockGenerateKey.mockClear();
        mockToWebp.mockClear();
        mockPresignUrl.mockClear();

        const file = new File([Buffer.from("fake-image")], "avatar.jpg", { type: "image/jpeg" });
        const result = await uploadPhoto(accountId, file);

        expect(mockToWebp).toHaveBeenCalledTimes(1);
        expect(mockGenerateKey).toHaveBeenCalledWith("accounts", accountId, "webp");
        expect(mockPutObject).toHaveBeenCalledTimes(1);
        expect(result.photo).toContain("cdn.example.com");
    });

    test("deletes old photo key when replacing", async () => {
        await prisma.user.update({ where: { id: userId }, data: { photo: "accounts/acc/old.webp" } });
        mockDeleteObject.mockClear();

        const file = new File([Buffer.from("img")], "a.jpg", { type: "image/jpeg" });
        await uploadPhoto(accountId, file);

        expect(mockDeleteObject).toHaveBeenCalledWith("accounts/acc/old.webp");
    });

    test("throws ValidationError for unsupported mime", async () => {
        const file = new File([Buffer.from("x")], "doc.pdf", { type: "application/pdf" });
        await expect(uploadPhoto(accountId, file)).rejects.toThrow(ValidationError);
    });

    test("throws AppError 413 for file over 5MB", async () => {
        const big = new File([Buffer.alloc(6 * 1024 * 1024)], "big.jpg", { type: "image/jpeg" });
        await expect(uploadPhoto(accountId, big)).rejects.toThrow(AppError);
        const err = await uploadPhoto(accountId, big).catch((e) => e);
        expect(err.statusCode).toBe(413);
    });
});

describe("deletePhoto", () => {
    test("sets photo to null and calls deleteObject", async () => {
        await prisma.user.update({ where: { id: userId }, data: { photo: "accounts/acc/del.webp" } });
        mockDeleteObject.mockClear();

        const result = await deletePhoto(accountId);
        expect(result.ok).toBe(true);

        const user = await prisma.user.findUnique({ where: { id: userId } });
        expect(user?.photo).toBeNull();
        expect(mockDeleteObject).toHaveBeenCalledWith("accounts/acc/del.webp");
    });

    test("returns ok:true even when no photo exists", async () => {
        await prisma.user.update({ where: { id: userId }, data: { photo: null } });
        const result = await deletePhoto(accountId);
        expect(result.ok).toBe(true);
    });
});
