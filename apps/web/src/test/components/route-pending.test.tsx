/** @vitest-environment jsdom */
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

const state = vi.hoisted(() => ({ status: "idle" as "idle" | "pending" }));
vi.mock("@tanstack/react-router", () => ({
    useRouterState: ({ select }: { select: (router: { status: string }) => unknown }) => select(state),
}));

import { NavigationProgress, RoutePending } from "@/components/route-pending";

afterEach(() => {
    cleanup();
    state.status = "idle";
});

describe("RoutePending", () => {
    it("renders a labelled page skeleton while a route loader runs", () => {
        render(<RoutePending />);
        const region = screen.getByRole("status", { name: "Memuat halaman" });
        expect(region.getAttribute("aria-busy")).toBe("true");
        expect(region.querySelectorAll("[data-slot='skeleton']").length).toBeGreaterThan(0);
    });
});

describe("NavigationProgress", () => {
    it("renders nothing while the router is idle", () => {
        render(<NavigationProgress />);
        expect(screen.queryByRole("progressbar")).toBeNull();
    });

    it("shows an accessible progress bar while the router is pending", () => {
        state.status = "pending";
        render(<NavigationProgress />);
        expect(screen.getByRole("progressbar", { name: "Memuat halaman" })).toBeTruthy();
    });
});
