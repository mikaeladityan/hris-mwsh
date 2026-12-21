import { describe, expect, it } from "vitest";
import {
    masterUserLabel,
    QueryMasterUserSchema,
    ResponseMasterUserSchema,
} from "@/features/master/user/user.schema";

describe("QueryMasterUserSchema", () => {
    it("parses numeric strings and trims search", () => {
        const parsed = QueryMasterUserSchema.parse({ search: "  ana  ", page: "2", take: "50" });
        expect(parsed).toEqual({ search: "ana", page: 2, take: 50 });
    });

    it("rejects take above 500", () => {
        expect(QueryMasterUserSchema.safeParse({ take: 501 }).success).toBe(false);
    });

    it("rejects page below 1", () => {
        expect(QueryMasterUserSchema.safeParse({ page: 0 }).success).toBe(false);
    });

    it("accepts an empty object", () => {
        expect(QueryMasterUserSchema.safeParse({}).success).toBe(true);
    });
});

describe("ResponseMasterUserSchema", () => {
    const base = {
        id: "11111111-1111-4111-8111-111111111111",
        email: "ana@test.com",
        first_name: "Ana",
        last_name: "Lestari",
    };

    it("accepts a valid row", () => {
        expect(ResponseMasterUserSchema.parse(base)).toEqual(base);
    });

    it("allows null last_name", () => {
        expect(ResponseMasterUserSchema.safeParse({ ...base, last_name: null }).success).toBe(true);
    });

    it("rejects a non-uuid id", () => {
        expect(ResponseMasterUserSchema.safeParse({ ...base, id: "not-a-uuid" }).success).toBe(false);
    });
});

describe("masterUserLabel", () => {
    it("joins first and last name when last_name is present", () => {
        expect(masterUserLabel({ first_name: "Ana", last_name: "Lestari" })).toBe("Ana Lestari");
    });

    it("falls back to first_name when last_name is null", () => {
        expect(masterUserLabel({ first_name: "Ana", last_name: null })).toBe("Ana");
    });
});
