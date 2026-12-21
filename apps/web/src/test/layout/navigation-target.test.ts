import { describe, expect, it } from "vitest";
import { navigationTarget } from "@/components/layout/navigation-target";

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
