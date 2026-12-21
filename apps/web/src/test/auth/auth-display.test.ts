import { describe, expect, it } from "vitest";
import { roleDisplayName } from "@/features/auth/auth-display";
import type { AuthUser } from "@/features/auth/auth.schema";

const base: AuthUser = {
    id: "account-1",
    email: "staff@example.test",
    status: "ACTIVE",
    role: "produksi-staff",
    permissions: [],
    profile: { first_name: "Staff", last_name: null, photo: null },
};

describe("roleDisplayName", () => {
    it("joins the Division and Position names with a middle dot", () => {
        expect(roleDisplayName({
            ...base,
            division: { name: "Produksi", slug: "produksi" },
            position: { name: "Staff", slug: "staff" },
        })).toBe("Produksi · Staff");
    });

    it("falls back to the Position name when a cached session has no division", () => {
        expect(roleDisplayName({ ...base, position: { name: "Staff", slug: "staff" } })).toBe("Staff");
    });

    it("falls back to the Role slug for a session cached before position and division shipped", () => {
        expect(roleDisplayName(base)).toBe("produksi-staff");
    });

    it("ignores blank names and tolerates a missing user", () => {
        expect(roleDisplayName({
            ...base,
            division: { name: " ", slug: "x" },
            position: { name: "", slug: "y" },
        })).toBe("produksi-staff");
        expect(roleDisplayName(null)).toBe("");
        expect(roleDisplayName(undefined)).toBe("");
    });

    it("does not throw on a malformed cached shape", () => {
        const stale = JSON.parse('{"role":"legacy","position":{"slug":"staff"},"division":null}') as Partial<AuthUser>;
        expect(roleDisplayName(stale)).toBe("legacy");
    });
});
