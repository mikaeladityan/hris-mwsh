import { describe, expect, it } from "vitest";
import { isInternalNavigationUrl, navigationTarget } from "@/components/layout/navigation-target";

describe("navigation destinations", () => {
    it("keeps ordinary destinations unchanged", () => {
        for (const to of ["/", "/me", "/settings", "/user", "/activity-log"]) {
            expect(navigationTarget({ url: to }, "/user", { page: 8 })).toEqual({ to, search: undefined });
        }
    });

    it("adds the badge search only while the item has a badge", () => {
        expect(navigationTarget({ url: "/user", badge: 2, badgeSearch: { status: "PENDING" } }, "/", {}))
            .toEqual({ to: "/user", search: { status: "PENDING" } });
        expect(navigationTarget({ url: "/user", badgeSearch: { status: "PENDING" } }, "/", {}))
            .toEqual({ to: "/user", search: undefined });
    });

    it.each([undefined, "https://example.com", "//example.com", "javascript:alert(1)"])("rejects a missing or external destination %s", url => {
        expect(navigationTarget({ url }, "/", {})).toBeNull();
    });
});

describe("isInternalNavigationUrl", () => {
    it("accepts a same-origin path", () => {
        for (const url of ["/", "/me", "/user?page=2"]) expect(isInternalNavigationUrl(url)).toBe(true);
    });

    it("refuses an empty, external, protocol-relative, or backslash link", () => {
        for (const url of [undefined, "", "me", "https://evil.example", "//evil.example", "/\\evil.example", "/\\/evil.example"]) {
            expect(isInternalNavigationUrl(url)).toBe(false);
        }
    });
});
