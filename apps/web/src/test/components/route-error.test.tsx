/** @vitest-environment jsdom */
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

const router = vi.hoisted(() => ({ invalidate: vi.fn(() => Promise.resolve()) }));
vi.mock("@tanstack/react-router", () => ({
    useRouter: () => router,
    Link: ({ children }: { children: React.ReactNode }) => <a href="/">{children}</a>,
}));

import { DefaultRouteError, RouteError } from "@/components/route-error";
import { ApiClientError } from "@/lib/api-error";

afterEach(() => {
    cleanup();
    router.invalidate.mockClear();
});

describe("DefaultRouteError", () => {
    it("reloads the route loader through router.invalidate on Coba Lagi, not only the error boundary", () => {
        const reset = vi.fn();
        render(<DefaultRouteError error={new Error("QA simulated failure")} reset={reset} />);

        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));

        expect(router.invalidate).toHaveBeenCalledTimes(1);
    });

    it("keeps the heading Gagal Memuat Halaman when no title is given", () => {
        render(<RouteError error={new Error("QA simulated failure")} reset={vi.fn()} />);

        expect(screen.getByRole("heading", { name: "Gagal Memuat Halaman" })).toBeTruthy();
    });

    it("shows a given title for a non-403 error", () => {
        render(<RouteError error={new Error("QA simulated failure")} title="Gagal Memuat Data" reset={vi.fn()} />);

        expect(screen.getByRole("heading", { name: "Gagal Memuat Data" })).toBeTruthy();
        expect(screen.queryByText("Gagal Memuat Halaman")).toBeNull();
    });

    it("keeps Akses Ditolak for a 403 even when a title is given", () => {
        render(<RouteError error={new ApiClientError(403, "Forbidden")} title="Gagal Memuat Data" reset={vi.fn()} />);

        expect(screen.getByRole("heading", { name: "Akses Ditolak" })).toBeTruthy();
        expect(screen.queryByText("Gagal Memuat Data")).toBeNull();
    });

    it("shows no Coba Lagi for a 403", () => {
        const error = new ApiClientError(403, "Forbidden");
        render(<DefaultRouteError error={error} reset={vi.fn()} />);

        expect(screen.getByText("Akses Ditolak")).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Coba Lagi" })).toBeNull();
    });
});
