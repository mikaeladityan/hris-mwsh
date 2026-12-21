import { describe, expect, test } from "bun:test";
import { serializeLogValue } from "../../lib/logger.js";

describe("logger metadata serialization", () => {
    test("serializes Date values as ISO strings while preserving redaction", () => {
        expect(serializeLogValue({
            po_date: new Date("2026-09-25T00:00:00.000Z"),
            nested: {
                expected_delivery_date: new Date("2026-10-02T00:00:00.000Z"),
                authorization: "Bearer private-token",
            },
        })).toEqual({
            po_date: "2026-09-25T00:00:00.000Z",
            nested: {
                expected_delivery_date: "2026-10-02T00:00:00.000Z",
                authorization: "[REDACTED]",
            },
        });
    });

    test("redacts integration api keys even when nested under a non-sensitive name", () => {
        expect(serializeLogValue({
            api_key: "erp_abcdefgh_secret",
            data: { api_key: "erp_abcdefgh_secret", label: "prod" },
        })).toEqual({
            api_key: "[REDACTED]",
            data: { api_key: "[REDACTED]", label: "prod" },
        });
    });

    test("redacts an ID token, an ID token hint, and a PKCE verifier (S03)", () => {
        expect(serializeLogValue({
            query: { id_token_hint: "eyJhbGciOi.x.y", id_token: "eyJhbGciOi.x.z", code_verifier: "v".repeat(43), state: "abc" },
        })).toEqual({
            query: { id_token_hint: "[REDACTED]", id_token: "[REDACTED]", code_verifier: "[REDACTED]", state: "abc" },
        });
    });

    test("redacts the customer reference of a stock document, a personal identifier (S03, review F9)", () => {
        expect(serializeLogValue({
            document_id: "0b6f5c1e-8a0e-4d6c-9a39-6d1f2f0a7c01",
            customer_ref: "CUST-0812345678",
            location: { type: "outlet", code: "MKG" },
        })).toEqual({
            document_id: "0b6f5c1e-8a0e-4d6c-9a39-6d1f2f0a7c01",
            customer_ref: "[REDACTED]",
            location: { type: "outlet", code: "MKG" },
        });
    });

    // BR2, AC4: one word of the key is on the list, in any case and at any position.
    test("redacts a credential key whose sensitive word is not the first word (BR2, AC4)", () => {
        expect(serializeLogValue({
            current_password: "a",
            new_password: "b",
            refreshToken: "c",
            client_secret: "d",
            nested: { accessToken: "e" },
        })).toEqual({
            current_password: "[REDACTED]",
            new_password: "[REDACTED]",
            refreshToken: "[REDACTED]",
            client_secret: "[REDACTED]",
            nested: { accessToken: "[REDACTED]" },
        });
    });

    // BR2, AC5: a key split into words is redacted only when one word matches; a substring does not count.
    test("keeps a key whose words are not on the list, such as author and monkey (BR2, AC5)", () => {
        expect(serializeLogValue({ status: 401, path: "/x", method: "PUT", author: "Ani", monkey: 1 })).toEqual({
            status: 401,
            path: "/x",
            method: "PUT",
            author: "Ani",
            monkey: 1,
        });
    });

    // BR2: the words split at `_`, `-`, and a lower-to-upper case change.
    test("splits a key at every separator and case change (BR2)", () => {
        expect(serializeLogValue({
            "x-api-key": "1",
            apiKey: "2",
            ClientSecret: "3",
            codeVerifier: "4",
            author_name: "5",
            "monkey-business": "6",
        })).toEqual({
            "x-api-key": "[REDACTED]",
            apiKey: "[REDACTED]",
            ClientSecret: "[REDACTED]",
            codeVerifier: "[REDACTED]",
            author_name: "5",
            "monkey-business": "6",
        });
    });
});
