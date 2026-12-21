import { describe, test, expect, beforeAll } from "bun:test";
import app from "../../app.js";
import { ResponsePermissionItemSchema } from "../../modules/application/rbac/permission/permission.schema.js";
import { encryptAccess } from "../../lib/paseto.js";
import { getAllPermissions } from "../../lib/permissions.js";
import { TEST_SUPERADMIN_ID, TEST_STAFF_ID } from "../setup.js";
import { listPermissionItems } from "../../modules/application/rbac/permission/permission.service.js";

const ALL_PERMS = getAllPermissions().map((p) => p.key);
let superToken: string;
let noPermToken: string;

beforeAll(async () => {
    superToken = await encryptAccess({ sub: TEST_SUPERADMIN_ID, role: "superadmin", perms: ALL_PERMS, is_system: true, email: "superadmin@test.local" });
    noPermToken = await encryptAccess({ sub: TEST_STAFF_ID, role: "staff", perms: [], is_system: false, email: "staff@test.local" });
});

const auth = (token: string) => ({ Authorization: `Bearer ${token}` });

describe("GET /api/app/rbac/permissions", () => {
    test("200 with all permission items", async () => {
        const res = await app.request("/api/app/rbac/permissions", { headers: auth(superToken) });
        expect(res.status).toBe(200);
        const body = (await res.json()) as { data: Array<{ key: string; module: string }> };
        expect(body.data.length).toBeGreaterThan(0);
        expect(body.data[0]).toHaveProperty("key");
        expect(body.data[0]).toHaveProperty("module");
    });

    test("401 without token", async () => {
        const res = await app.request("/api/app/rbac/permissions");
        expect(res.status).toBe(401);
    });

    test("403 without permission", async () => {
        const res = await app.request("/api/app/rbac/permissions", { headers: auth(noPermToken) });
        expect(res.status).toBe(403);
    });

    test("200 for each RBAC_READ_KEYS key alone", async () => {
        for (const key of ["system:division:manage", "system:position:manage", "system:role:manage", "system:account:assign"]) {
            const token = await encryptAccess({ sub: TEST_STAFF_ID, role: "staff", perms: [key], is_system: false, email: "staff@test.local" });
            expect((await app.request("/api/app/rbac/permissions", { headers: auth(token) })).status).toBe(200);
        }
    });
});

describe("listPermissionItems", () => {
    test("one item per registry key, each with its level and prerequisites", async () => {
        const items = await listPermissionItems();

        expect(items.map((item) => item.key)).toEqual(ALL_PERMS);
        for (const item of items) expect(ResponsePermissionItemSchema.safeParse(item).success).toBe(true);
        expect(items.find((item) => item.key === "activity_log:read")).toMatchObject({ module: "activityLog", level: "view", depends_on: [] });
        expect(items.find((item) => item.key === "activity_log:clean")).toMatchObject({ level: "full", depends_on: ["activity_log:read"] });
    });
});
