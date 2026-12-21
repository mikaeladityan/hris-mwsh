import { describe, test, expect } from "bun:test";
import {
    encryptAccess,
    encryptRefresh,
    decryptAccess,
    decryptRefresh,
    newJti,
    newFamilyId,
} from "./paseto.js";

describe("encryptAccess / decryptAccess", () => {
    test("roundtrip preserves all claims", async () => {
        const token = await encryptAccess({
            sub: "acc-1",
            role: "staff",
            perms: ["auth:login"],
            is_system: false,
            email: "staff@test.local",
        });
        expect(token).toMatch(/^v3\.local\./);
        const claims = await decryptAccess(token);
        expect(claims.sub).toBe("acc-1");
        expect(claims.role).toBe("staff");
        expect(claims.perms).toEqual(["auth:login"]);
        expect(claims.is_system).toBe(false);
        expect(claims.type).toBe("access");
    });

    test("roundtrip preserves is_system: true", async () => {
        const token = await encryptAccess({
            sub: "sys-1",
            role: "superadmin",
            perms: [],
            is_system: true,
            email: "superadmin@test.local",
        });
        const claims = await decryptAccess(token);
        expect(claims.is_system).toBe(true);
        expect(claims.email).toBe("superadmin@test.local");
    });

    test("throws if token is a refresh token", async () => {
        const token = await encryptRefresh({
            sub: "acc-1",
            jti: "j1",
            fid: "f1",
        });
        expect(decryptAccess(token)).rejects.toThrow("Not an access token");
    });

    test("throws on tampered token", () => {
        expect(decryptAccess("v3.local.AAAA")).rejects.toThrow();
    });

    test("throws on garbage input", () => {
        expect(decryptAccess("not-a-paseto-token")).rejects.toThrow();
    });
});

describe("encryptRefresh / decryptRefresh", () => {
    test("roundtrip preserves all claims", async () => {
        const token = await encryptRefresh({
            sub: "acc-1",
            jti: "jti-abc",
            fid: "fid-xyz",
        });
        const claims = await decryptRefresh(token);
        expect(claims.sub).toBe("acc-1");
        expect(claims.jti).toBe("jti-abc");
        expect(claims.fid).toBe("fid-xyz");
        expect(claims.type).toBe("refresh");
    });

    test("throws if token is an access token", async () => {
        const token = await encryptAccess({
            sub: "acc-123",
            role: "staff",
            perms: ["test:read"],
            is_system: false,
            email: "staff@test.local",
        });
        expect(decryptRefresh(token)).rejects.toThrow("Not a refresh token");
    });
});

describe("newJti", () => {
    test("returns 64-char hex string", () => {
        const jti = newJti();
        expect(jti).toHaveLength(64);
        expect(jti).toMatch(/^[0-9a-f]+$/);
    });

    test("unique on each call", () => {
        expect(newJti()).not.toBe(newJti());
    });
});

describe("newFamilyId", () => {
    test("returns 32-char hex string", () => {
        const fid = newFamilyId();
        expect(fid).toHaveLength(32);
        expect(fid).toMatch(/^[0-9a-f]+$/);
    });

    test("unique on each call", () => {
        expect(newFamilyId()).not.toBe(newFamilyId());
    });
});
