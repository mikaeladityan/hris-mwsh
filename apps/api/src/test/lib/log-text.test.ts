import { describe, expect, test } from "bun:test";
import { withoutControlChars } from "../../lib/log-text.js";

// S26, L139: a user value that reaches an activity log loses its control characters first.
describe("withoutControlChars", () => {
    test("removes a line break, a carriage return, a tab, a bell, and DEL", () => {
        expect(withoutControlChars("a\nb\rc\td\u0007e\u007ff")).toBe("abcdef");
    });

    test("keeps spaces and non-ASCII letters", () => {
        expect(withoutControlChars("Koreksi stok Ü ünit")).toBe("Koreksi stok Ü ünit");
    });
});
