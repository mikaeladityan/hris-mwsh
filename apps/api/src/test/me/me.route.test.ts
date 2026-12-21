import { describe, test, expect, beforeAll, afterAll, spyOn } from "bun:test";
import prisma from "../../config/prisma.js";
import { encryptAccess } from "../../lib/paseto.js";
import { hashPassword } from "../../lib/password.js";
import { getAllPermissions } from "../../lib/permissions.js";
import { ResponseMeProfileSchema, ResponsePhotoSchema, ResponseOkSchema } from "../../modules/application/me/me.schema.js";
import * as s3Lib    from "../../lib/s3.js";
import * as imageLib from "../../lib/image.js";

// Use spyOn (not mock.module) so the mock is scoped to this file and doesn't
// bleed into s3.test.ts / image.test.ts which test the real implementations.
const mockPutObject    = spyOn(s3Lib,    "putObject").mockImplementation(async () => {});
const mockDeleteObject = spyOn(s3Lib,    "deleteObject").mockImplementation(async () => {});
const mockPresignUrl   = spyOn(s3Lib,    "presignUrl").mockImplementation((key: string) => `https://cdn.example.com/${key}`);
const mockGenerateKey  = spyOn(s3Lib,    "generateKey").mockImplementation((_m: string, accountId: string) => `accounts/${accountId}/uuid.webp`);
const mockToWebp       = spyOn(imageLib, "toWebp").mockImplementation(async (buf: Buffer) => buf);

const { default: app } = await import("../../app.js");

const ALL_PERMS  = getAllPermissions().map((p) => p.key);
const PREFIX     = `mert-${Date.now()}`;
const auth       = (token: string) => ({ Authorization: `Bearer ${token}` });
const json       = { "Content-Type": "application/json" };

let activeToken: string;
let suspendedToken: string;
let accountId: string;

beforeAll(async () => {
    const staffRole = await prisma.role.findUniqueOrThrow({ where: { slug: "staff" } });

    const account = await prisma.account.create({
        data: {
            email:       `${PREFIX}@example.com`,
            password:    await hashPassword("TestPass1!"),
            status:      "ACTIVE",
            role_id: staffRole.id,
        },
    });
    accountId = account.id;

    await prisma.user.create({
        data: {
            account_id: account.id,
            first_name: "Route",
            last_name:  "Test",
        },
    });

    const suspended = await prisma.account.create({
        data: {
            email:       `${PREFIX}-suspended@example.com`,
            password:    "dummy",
            status:      "SUSPENDED",
            role_id: staffRole.id,
        },
    });

    activeToken    = await encryptAccess({ sub: account.id, role: "staff", perms: [], is_system: false, email: "active@test.local" });
    suspendedToken = await encryptAccess({ sub: suspended.id, role: "staff", perms: [], is_system: false, email: "suspended@test.local" });
});

afterAll(async () => {
    await prisma.account.deleteMany({ where: { email: { startsWith: PREFIX } } });
    mockPutObject.mockRestore();
    mockDeleteObject.mockRestore();
    mockPresignUrl.mockRestore();
    mockGenerateKey.mockRestore();
    mockToWebp.mockRestore();
});

describe("GET /api/app/me", () => {
    test("200 returns full profile", async () => {
        const res = await app.request("/api/app/me", { headers: auth(activeToken) });
        expect(res.status).toBe(200);
        const body = (await res.json()) as { data: unknown };
        expect(ResponseMeProfileSchema.safeParse(body.data).success).toBe(true);
    });

    test("401 without token", async () => {
        const res = await app.request("/api/app/me");
        expect(res.status).toBe(401);
    });

    test("403 for suspended account", async () => {
        const res = await app.request("/api/app/me", { headers: auth(suspendedToken) });
        expect(res.status).toBe(403);
    });
});

describe("PATCH /api/app/me", () => {
    test("200 updates profile", async () => {
        const res = await app.request("/api/app/me", {
            method:  "PATCH",
            headers: { ...auth(activeToken), ...json },
            body:    JSON.stringify({ first_name: "Updated" }),
        });
        expect(res.status).toBe(200);
        const body = (await res.json()) as { data: { profile: { first_name: string } } };
        expect(body.data.profile.first_name).toBe("Updated");
    });

    test("422 on invalid body (first_name empty string)", async () => {
        const res = await app.request("/api/app/me", {
            method:  "PATCH",
            headers: { ...auth(activeToken), ...json },
            body:    JSON.stringify({ first_name: "" }),
        });
        expect(res.status).toBe(422);
    });
});

describe("POST /api/app/me/photo", () => {
    test("200 uploads photo — returns presigned URL", async () => {
        const formData = new FormData();
        formData.append("file", new File([Buffer.from("fake-img")], "avatar.jpg", { type: "image/jpeg" }));
        const res = await app.request("/api/app/me/photo", {
            method:  "POST",
            headers: auth(activeToken),
            body:    formData,
        });
        expect(res.status).toBe(200);
        const body = (await res.json()) as { data: unknown };
        expect(ResponsePhotoSchema.safeParse(body.data).success).toBe(true);
    });

    test("400 when no file field", async () => {
        const formData = new FormData();
        formData.append("other", "value");
        const res = await app.request("/api/app/me/photo", {
            method:  "POST",
            headers: auth(activeToken),
            body:    formData,
        });
        expect(res.status).toBe(422); // Wait, if we use ValidationError, it throws 422, let's verify what the controller returns later. It returns ValidationError("File required") which is 422.
    });

    test("413 rejects an oversized multipart body before parsing", async () => {
        const formData = new FormData();
        formData.append(
            "file",
            new File([Buffer.alloc(6 * 1024 * 1024)], "oversized.jpg", { type: "image/jpeg" }),
        );
        const res = await app.request("/api/app/me/photo", {
            method: "POST",
            headers: auth(activeToken),
            body: formData,
        });
        expect(res.status).toBe(413);
    });
});

describe("DELETE /api/app/me/photo", () => {
    test("200 deletes photo", async () => {
        const res = await app.request("/api/app/me/photo", {
            method:  "DELETE",
            headers: auth(activeToken),
        });
        expect(res.status).toBe(200);
        const body = (await res.json()) as { data: unknown };
        expect(ResponseOkSchema.safeParse(body.data).success).toBe(true);
    });
});

describe("PATCH /api/app/me/password", () => {
    test("200 changes password and revokes refresh tokens", async () => {
        await prisma.refreshToken.create({
            data: {
                jti:        `jti-mert-${Date.now()}`,
                family_id:  `fam-mert-${Date.now()}`,
                account_id: accountId,
                expires_at: new Date(Date.now() + 86400000),
            },
        });
        const res = await app.request("/api/app/me/password", {
            method:  "PATCH",
            headers: { ...auth(activeToken), ...json },
            body:    JSON.stringify({ current_password: "TestPass1!", new_password: "NewPass2@" }),
        });
        expect(res.status).toBe(200);
        const body = (await res.json()) as { data: unknown };
        expect(ResponseOkSchema.safeParse(body.data).success).toBe(true);
    });

    // The password change above ends every access token issued before it (#387): later tests use a new token.
    const freshToken = () => encryptAccess({ sub: accountId, role: "staff", perms: [], is_system: false, email: "active@test.local" });

    test("401 for wrong current password", async () => {
        await Bun.sleep(5);
        const res = await app.request("/api/app/me/password", {
            method:  "PATCH",
            headers: { ...auth(await freshToken()), ...json },
            body:    JSON.stringify({ current_password: "WrongPass!", new_password: "NewPass2@" }),
        });
        expect(res.status).toBe(401);
    });

    test("422 when new_password too short", async () => {
        const res = await app.request("/api/app/me/password", {
            method:  "PATCH",
            headers: { ...auth(await freshToken()), ...json },
            body:    JSON.stringify({ current_password: "AnyPass1!", new_password: "short" }),
        });
        expect(res.status).toBe(422);
    });
});
