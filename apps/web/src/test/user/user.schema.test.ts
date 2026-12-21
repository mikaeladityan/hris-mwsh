import { describe, expect, it } from "vitest";
import {
    QueryUserSchema,
    RequestUserSchema,
    ResponseUserSchema,
    USER_STATUS,
} from "@/features/user/user.schema";

describe("USER_STATUS", () => {
    it("is PENDING | ACTIVE | SUSPENDED (no FAVOURITE/BLOCK from shared STATUS)", () => {
        expect([...USER_STATUS]).toEqual(["PENDING", "ACTIVE", "SUSPENDED"]);
    });
});

describe("RequestUserSchema", () => {
    it("lowercases email and enforces the password policy", () => {
        const parsed = RequestUserSchema.parse({
            email: "ADMIN@Example.COM",
            password: "Passw0rd!",
            role_id: "11111111-1111-4111-8111-111111111111",
            first_name: "Budi",
            status: "ACTIVE",
        });
        expect(parsed.email).toBe("admin@example.com");
    });

    it("rejects a weak password (no symbol)", () => {
        const res = RequestUserSchema.safeParse({
            email: "a@b.com",
            password: "Password1",
            role_id: "11111111-1111-4111-8111-111111111111",
            first_name: "Budi",
            status: "ACTIVE",
        });
        expect(res.success).toBe(false);
    });
});

describe("QueryUserSchema", () => {
    it("parses page/take from strings (URL search params)", () => {
        const parsed = QueryUserSchema.parse({ page: "2", take: "50" });
        expect(parsed.page).toBe(2);
        expect(parsed.take).toBe(50);
    });

    it("caps take at 500", () => {
        expect(QueryUserSchema.safeParse({ take: "501" }).success).toBe(false);
    });
});

describe("ResponseUserSchema", () => {
    it("converts ISO date strings and keeps is_restricted", () => {
        const parsed = ResponseUserSchema.parse({
            id: "22222222-2222-4222-8222-222222222222",
            email: "a@b.com",
            status: "ACTIVE",
            is_restricted: true,
            role: { id: "33333333-3333-4333-8333-333333333333", name: "System · Developer", slug: "developer", is_system: true },
            profile: { first_name: "A", last_name: null, photo: null, phone: null, whatsapp: null },
            created_at: "2026-06-20T00:00:00.000Z",
            updated_at: "2026-06-20T00:00:00.000Z",
        });
        expect(parsed.created_at).toBeInstanceOf(Date);
        expect(parsed.is_restricted).toBe(true);
    });
});
