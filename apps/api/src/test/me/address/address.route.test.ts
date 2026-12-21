import { describe, test, expect, beforeAll, afterAll } from "bun:test";
import app from "../../../app.js";
import { encryptAccess } from "../../../lib/paseto.js";
import prisma from "../../../config/prisma.js";
import { TEST_STAFF_ID } from "../../setup.js";

const PREFIX = `addrrt-${Date.now()}`;
let token: string;
let userId: string;
let accountId: string;

beforeAll(async () => {
    const staffRole = await prisma.role.findUniqueOrThrow({ where: { slug: "staff" } });
    const account = await prisma.account.create({
        data: {
            email:       `${PREFIX}@example.com`,
            password:    "dummy",
            status:      "ACTIVE",
            role_id: staffRole.id,
        },
    });
    accountId = account.id;
    token = await encryptAccess({ sub: accountId, role: "staff", perms: [], is_system: false, email: "staff@test.local" });

    const user = await prisma.user.create({
        data: { account_id: accountId, first_name: "Route", last_name: "Test" },
    });
    userId = user.id;
});

afterAll(async () => {
    await prisma.account.deleteMany({ where: { email: { startsWith: PREFIX } } });
});

const baseAddress = {
    label:    `${PREFIX}-Rumah`,
    street:   "Jl. Test Route 1",
    city:     "Jakarta",
    province: "DKI Jakarta",
};

describe("POST /api/app/me/addresses", () => {
    test("201 creates address", async () => {
        const res = await app.request("/api/app/me/addresses", {
            method: "POST",
            headers: { "Content-Type": "application/json", "Authorization": `Bearer ${token}` },
            body: JSON.stringify(baseAddress),
        });
        expect(res.status).toBe(201);
        const body = (await res.json()) as any;
        expect(body.status).toBe("success");
        expect(body.data.label).toBe(baseAddress.label);
    });

    test("422 for invalid schema", async () => {
        const res = await app.request("/api/app/me/addresses", {
            method: "POST",
            headers: { "Content-Type": "application/json", "Authorization": `Bearer ${token}` },
            body: JSON.stringify({ label: "" }), // min(1) violated
        });
        expect(res.status).toBe(422);
    });
});

describe("GET /api/app/me/addresses", () => {
    test("200 lists addresses", async () => {
        const res = await app.request("/api/app/me/addresses", {
            method: "GET",
            headers: { "Authorization": `Bearer ${token}` },
        });
        expect(res.status).toBe(200);
        const body = (await res.json()) as any;
        expect(body.status).toBe("success");
        expect(Array.isArray(body.data)).toBe(true);
        expect(body.data.length).toBeGreaterThan(0);
    });
});

describe("PATCH /api/app/me/addresses/:id", () => {
    test("200 updates partial fields", async () => {
        // Find existing address
        const list = await app.request("/api/app/me/addresses", {
            headers: { "Authorization": `Bearer ${token}` },
        });
        const listBody = (await list.json()) as any;
        const addressId = listBody.data[0].id;

        const res = await app.request(`/api/app/me/addresses/${addressId}`, {
            method: "PATCH",
            headers: { "Content-Type": "application/json", "Authorization": `Bearer ${token}` },
            body: JSON.stringify({ city: "Bandung" }),
        });
        expect(res.status).toBe(200);
        const body = (await res.json()) as any;
        expect(body.data.city).toBe("Bandung");
        expect(body.data.province).toBe("DKI Jakarta"); // Unchanged
    });
});

describe("PATCH /api/app/me/addresses/:id/default", () => {
    test("200 sets as default and unsets others", async () => {
        const a = await app.request("/api/app/me/addresses", {
            method: "POST",
            headers: { "Content-Type": "application/json", "Authorization": `Bearer ${token}` },
            body: JSON.stringify({ ...baseAddress, label: `${PREFIX}-A` }),
        });
        const b = await app.request("/api/app/me/addresses", {
            method: "POST",
            headers: { "Content-Type": "application/json", "Authorization": `Bearer ${token}` },
            body: JSON.stringify({ ...baseAddress, label: `${PREFIX}-B` }),
        });
        const aBody = (await a.json()) as any;
        const bBody = (await b.json()) as any;

        await app.request(`/api/app/me/addresses/${aBody.data.id}/default`, {
            method: "PATCH",
            headers: { "Authorization": `Bearer ${token}` },
        });
        const res = await app.request(`/api/app/me/addresses/${bBody.data.id}/default`, {
            method: "PATCH",
            headers: { "Authorization": `Bearer ${token}` },
        });

        expect(res.status).toBe(200);
        
        const list = await app.request("/api/app/me/addresses", {
            headers: { "Authorization": `Bearer ${token}` },
        });
        const listBody = (await list.json()) as any;
        const defaults = listBody.data.filter((d: any) => d.is_default);
        expect(defaults.length).toBe(1);
        expect(defaults[0].id).toBe(bBody.data.id);
    });
});

describe("DELETE /api/app/me/addresses/:id", () => {
    test("200 deletes address", async () => {
        const created = await app.request("/api/app/me/addresses", {
            method: "POST",
            headers: { "Content-Type": "application/json", "Authorization": `Bearer ${token}` },
            body: JSON.stringify({ ...baseAddress, label: `${PREFIX}-Del` }),
        });
        const createdBody = (await created.json()) as any;

        const res = await app.request(`/api/app/me/addresses/${createdBody.data.id}`, {
            method: "DELETE",
            headers: { "Authorization": `Bearer ${token}` },
        });
        expect(res.status).toBe(200);

        const check = await prisma.address.findUnique({ where: { id: createdBody.data.id } });
        expect(check).toBeNull();
    });

    test("404 for unknown or unowned address", async () => {
        const res = await app.request("/api/app/me/addresses/00000000-0000-0000-0000-000000000000", {
            method: "DELETE",
            headers: { "Authorization": `Bearer ${token}` },
        });
        expect(res.status).toBe(404);
    });
});
