import { describe, expect, it } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import { apiErrorCode, POSITION_ORDER_STALE } from "@/features/rbac/rbac-error";

describe("apiErrorCode", () => {
    it("reads the code from an API error body", () => {
        const error = new ApiClientError(409, "Urutan berubah", { success: false, code: POSITION_ORDER_STALE });
        expect(apiErrorCode(error)).toBe("POSITION_ORDER_STALE");
    });

    it("returns undefined for other errors and bodies", () => {
        expect(apiErrorCode(new ApiClientError(409, "x"))).toBeUndefined();
        expect(apiErrorCode(new ApiClientError(409, "x", { code: 409 }))).toBeUndefined();
        expect(apiErrorCode(new ApiClientError(409, "x", "CONFLICT"))).toBeUndefined();
        expect(apiErrorCode(new Error("x"))).toBeUndefined();
        expect(apiErrorCode(null)).toBeUndefined();
    });
});
