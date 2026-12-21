import { describe, test, expect, beforeAll, afterAll, beforeEach, spyOn } from "bun:test";
import app from "../../../app.js";
import { encryptAccess } from "../../../lib/paseto.js";
import prisma from "../../../config/prisma.js";
import * as s3Lib from "../../../lib/s3.js";
import * as imageLib from "../../../lib/image.js";

const mockPutObject    = spyOn(s3Lib, "putObject").mockImplementation(async () => {});
const mockDeleteObject = spyOn(s3Lib, "deleteObject").mockImplementation(async () => {});
const mockPresignUrl   = spyOn(s3Lib, "presignUrl").mockImplementation((key: string) => `https://cdn.example.com/${key}`);
const mockToWebp       = spyOn(imageLib, "toWebp").mockImplementation(async (buf: Buffer) => buf);

const PREFIX = `sigrt-${Date.now()}`;
const URL_PATH = "/api/app/me/signature";
let tokenA: string;
let tokenB: string;
let userA: string;
let userB: string;

async function createOwner(suffix: string) {
    const staffRole = await prisma.role.findUniqueOrThrow({ where: { slug: "staff" } });
    const email = `${PREFIX}-${suffix}@example.com`;
    const account = await prisma.account.create({
        data: { email, password: "dummy", status: "ACTIVE", role_id: staffRole.id },
    });
    const user = await prisma.user.create({ data: { account_id: account.id, first_name: "Sig", last_name: suffix } });
    const token = await encryptAccess({ sub: account.id, role: "staff", perms: [], is_system: false, email });
    return { token, userId: user.id };
}

function upload(token: string, file?: File | string) {
    const form = new FormData();
    if (file !== undefined) form.append("file", file);
    return app.request(URL_PATH, { method: "POST", headers: { Authorization: `Bearer ${token}` }, body: form });
}

// Bun's multipart parser derives File.type from the filename extension, so the
// fixture name must carry the declared type's extension.
// Content starts with the PNG signature so the magic-byte check passes.
function png(bytes = 16, type = "image/png") {
    const buf = new Uint8Array(bytes);
    buf.set([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a].slice(0, bytes));
    return new File([buf], `ttd.${type.split("/")[1]}`, { type });
}

beforeAll(async () => {
    ({ token: tokenA, userId: userA } = await createOwner("a"));
    ({ token: tokenB, userId: userB } = await createOwner("b"));
});

beforeEach(async () => {
    await prisma.userSignature.deleteMany({ where: { user_id: { in: [userA, userB] } } });
});

afterAll(async () => {
    await prisma.account.deleteMany({ where: { email: { startsWith: PREFIX } } });
    mockPutObject.mockRestore();
    mockDeleteObject.mockRestore();
    mockPresignUrl.mockRestore();
    mockToWebp.mockRestore();
});

describe("auth", () => {
    test("401 without token", async () => {
        const res = await app.request(URL_PATH);
        expect(res.status).toBe(401);
    });
});

describe("GET /api/app/me/signature", () => {
    test("200 with null when no active signature", async () => {
        const res = await app.request(URL_PATH, { headers: { Authorization: `Bearer ${tokenA}` } });
        expect(res.status).toBe(200);
        const body = (await res.json()) as { data: unknown };
        expect(body.data).toBeNull();
    });
});

describe("POST /api/app/me/signature", () => {
    test("201 returns the active signature", async () => {
        const res = await upload(tokenA, png());
        expect(res.status).toBe(201);
        const body = (await res.json()) as { data: { id: string; url: string; created_at: string } };
        expect(body.data.url).toContain("signatures/");
        expect(typeof body.data.id).toBe("string");

        const get = await app.request(URL_PATH, { headers: { Authorization: `Bearer ${tokenA}` } });
        const getBody = (await get.json()) as { data: { id: string } };
        expect(getBody.data.id).toBe(body.data.id);
    });

    test("422 when the file field is missing", async () => {
        expect((await upload(tokenA)).status).toBe(422);
    });

    test("422 when the file field is not a file", async () => {
        expect((await upload(tokenA, "not-a-file")).status).toBe(422);
    });

    test("422 for non-image content named .png", async () => {
        const fake = new File([new TextEncoder().encode("not an image at all")], "ttd.png", { type: "image/png" });
        expect((await upload(tokenA, fake)).status).toBe(422);
    });

    test("422 for an unsupported MIME type", async () => {
        expect((await upload(tokenA, png(16, "image/gif"))).status).toBe(422);
    });

    test("413 for a file larger than 2 MB", async () => {
        expect((await upload(tokenA, png(2 * 1024 * 1024 + 1))).status).toBe(413);
    });

    test("413 when the multipart body exceeds 3 MB", async () => {
        expect((await upload(tokenA, png(3 * 1024 * 1024 + 1))).status).toBe(413);
    });
});

describe("DELETE /api/app/me/signature", () => {
    test("200 deactivates; GET then returns null", async () => {
        await upload(tokenA, png());
        const res = await app.request(URL_PATH, { method: "DELETE", headers: { Authorization: `Bearer ${tokenA}` } });
        expect(res.status).toBe(200);

        const get = await app.request(URL_PATH, { headers: { Authorization: `Bearer ${tokenA}` } });
        expect(((await get.json()) as { data: unknown }).data).toBeNull();
        expect(await prisma.userSignature.count({ where: { user_id: userA } })).toBe(1);
    });

    test("404 when there is no active signature", async () => {
        const res = await app.request(URL_PATH, { method: "DELETE", headers: { Authorization: `Bearer ${tokenA}` } });
        expect(res.status).toBe(404);
    });
});

describe("account isolation", () => {
    test("user B cannot see or delete user A's signature", async () => {
        await upload(tokenA, png());

        const getB = await app.request(URL_PATH, { headers: { Authorization: `Bearer ${tokenB}` } });
        expect(((await getB.json()) as { data: unknown }).data).toBeNull();

        const delB = await app.request(URL_PATH, { method: "DELETE", headers: { Authorization: `Bearer ${tokenB}` } });
        expect(delB.status).toBe(404);

        expect(await prisma.userSignature.count({ where: { user_id: userA, deactivated_at: null } })).toBe(1);
    });
});
