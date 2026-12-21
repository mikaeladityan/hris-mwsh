// @vitest-environment jsdom
import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { UserAvatar } from "@/components/layout/user-avatar";

vi.mock("@/features/me/use.me", () => ({
    useMe: () => ({ data: { account: { email: "pian.purchaseexim@mandalika.web.id" }, profile: { photo: null } } }),
}));
afterEach(cleanup);

describe("UserAvatar", () => {
    it("renders a plain avatar without a decorative frame or storm for any account", () => {
        const { container } = render(<UserAvatar initials="PP" />);
        expect(container.querySelector('[data-slot="avatar"]')).not.toBeNull();
        expect(container.querySelector('[data-slot="zeus-frame"]')).toBeNull();
        expect(document.body.querySelector('[data-slot="zeus-storm"]')).toBeNull();
    });
});
