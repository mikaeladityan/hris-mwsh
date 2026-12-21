import { describe, expect, test } from "bun:test";
import { ConflictError } from "../../lib/errors.js";
import { assertSameRequest, hashRequest, IDEMPOTENCY_CONFLICT_MESSAGE } from "../../lib/idempotency.js";

describe("hashRequest", () => {
    test("returns the same sha256 hex for the same canonical payload", () => {
        const first = hashRequest({ po: "po-1", qty: "2.00" });
        expect(first).toMatch(/^[0-9a-f]{64}$/);
        expect(hashRequest({ po: "po-1", qty: "2.00" })).toBe(first);
    });

    test("returns another hash when one field changes", () => {
        expect(hashRequest({ po: "po-1", qty: "2.00" })).not.toBe(hashRequest({ po: "po-1", qty: "3.00" }));
    });
});

describe("assertSameRequest (BR6)", () => {
    test("accepts a replay with the same hash", () => {
        expect(() => assertSameRequest("abc", "abc", "IDEMPOTENCY_CONFLICT")).not.toThrow();
    });

    test("rejects another payload with 409, the caller's code, and one Indonesian message", () => {
        let caught: unknown;
        try {
            assertSameRequest("abc", "def", "PURCHASE_RECEIPT_IDEMPOTENCY_CONFLICT");
        } catch (error) {
            caught = error;
        }
        expect(caught).toBeInstanceOf(ConflictError);
        expect(caught).toMatchObject({ statusCode: 409, code: "PURCHASE_RECEIPT_IDEMPOTENCY_CONFLICT", message: IDEMPOTENCY_CONFLICT_MESSAGE });
        expect(IDEMPOTENCY_CONFLICT_MESSAGE).toBe("Idempotency key sudah dipakai untuk payload lain");
    });
});
