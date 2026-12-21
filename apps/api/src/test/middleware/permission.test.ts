import { describe, test, expect } from "bun:test";
import { Hono } from "hono";
import type { PermissionKey } from "@hris/shared/rbac/permissions";
import { requirePerm, requireAnyPerm } from "../../middleware/permission.js";

// @ts-expect-error permission middleware must reject keys outside the shared registry
requirePerm("user:raed");
import { errorHandler } from "../../middleware/error.handler.js";
import type { RequestUser } from "../../types/index.js";

/**
 * Unit tests for the requirePerm authorization middleware — exercised directly
 * on a minimal Hono app (no PASETO / DB) so each claim shape is testable in
 * isolation from the auth stack.
 */

function appWith(user: RequestUser | undefined, key: PermissionKey = "user:read") {
    const app = new Hono<{ Variables: { user: RequestUser } }>();
    app.onError(errorHandler);
    app.use("*", async (c, next) => {
        if (user) c.set("user", user);
        await next();
    });
    app.get("/guarded", requirePerm(key), (c) => c.json({ ok: true }));
    return app;
}

function appWithAny(user: RequestUser | undefined, ...keys: PermissionKey[]) {
    const app = new Hono<{ Variables: { user: RequestUser } }>();
    app.onError(errorHandler);
    app.use("*", async (c, next) => {
        if (user) c.set("user", user);
        await next();
    });
    app.get("/guarded", requireAnyPerm(...keys), (c) => c.json({ ok: true }));
    return app;
}

const baseUser: RequestUser = {
    id: "acc-1",
    role: "staff",
    perms: [],
    is_system: false,
    email: "staff@test.local",
};

describe("requirePerm", () => {
    test("403 when user lacks the permission", async () => {
        const res = await appWith({ ...baseUser, perms: ["activity_log:read"] }).request("/guarded");
        expect(res.status).toBe(403);
    });

    test("200 when user holds the permission", async () => {
        const res = await appWith({ ...baseUser, perms: ["user:read"] }).request("/guarded");
        expect(res.status).toBe(200);
    });

    test("403 when no user set (unauthenticated context)", async () => {
        const res = await appWith(undefined).request("/guarded");
        expect(res.status).toBe(403);
    });

    test("200 for is_system user even with empty perms (bypass)", async () => {
        // System positions (superadmin/developer) must not depend on the seed
        // enumerating every key — a new permission key deployed without re-seeding
        // would otherwise 403 the superadmin.
        const res = await appWith({ ...baseUser, is_system: true, perms: [] }).request("/guarded");
        expect(res.status).toBe(200);
    });

    test("403 for non-system user with empty perms (no accidental bypass)", async () => {
        const res = await appWith({ ...baseUser, is_system: false, perms: [] }).request("/guarded");
        expect(res.status).toBe(403);
    });
});

describe("requirePerm with a key that has a longer key as prefix", () => {
    test("403 when the user holds only a longer key that starts with the required key", async () => {
        const res = await appWith({ ...baseUser, perms: ["user:read:extra"] }, "user:read").request("/guarded");
        expect(res.status).toBe(403);
    });
});

describe("requireAnyPerm", () => {
    const keyA: PermissionKey = "user:create";
    const keyB: PermissionKey = "user:update";
    const keys: PermissionKey[] = [keyA, keyB];

    test("403 when user holds neither key", async () => {
        const res = await appWithAny({ ...baseUser, perms: ["activity_log:read"] }, ...keys).request("/guarded");
        expect(res.status).toBe(403);
    });

    test("200 when user holds only the first key", async () => {
        const res = await appWithAny({ ...baseUser, perms: [keyA] }, ...keys).request("/guarded");
        expect(res.status).toBe(200);
    });

    test("200 when user holds only the second key", async () => {
        const res = await appWithAny({ ...baseUser, perms: [keyB] }, ...keys).request("/guarded");
        expect(res.status).toBe(200);
    });

    test("403 when no user set (unauthenticated context)", async () => {
        const res = await appWithAny(undefined, ...keys).request("/guarded");
        expect(res.status).toBe(403);
    });

    test("200 for is_system user even with empty perms (bypass)", async () => {
        const res = await appWithAny({ ...baseUser, is_system: true, perms: [] }, ...keys).request("/guarded");
        expect(res.status).toBe(200);
    });

    test("403 for non-system user with empty perms (no accidental bypass)", async () => {
        const res = await appWithAny({ ...baseUser, is_system: false, perms: [] }, ...keys).request("/guarded");
        expect(res.status).toBe(403);
    });
});
