/** @vitest-environment jsdom */
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@tanstack/react-router", () => ({
    useRouter: () => ({ invalidate: vi.fn(() => Promise.resolve()) }),
    Link: ({ children }: { children: React.ReactNode }) => <a href="/">{children}</a>,
}));

import { TableLoadError } from "@/components/table-load-error";

afterEach(cleanup);

describe("TableLoadError", () => {
    it.each([
        ["satuan", "Gagal memuat data satuan. Silakan coba lagi."],
        ["log aktivitas", "Gagal memuat data log aktivitas. Silakan coba lagi."],
        ["rekap pengeluaran FG", "Gagal memuat data rekap pengeluaran FG. Silakan coba lagi."],
    ])("shows the exact text for the object %s", (object, text) => {
        render(<TableLoadError object={object} onRetry={vi.fn()} />);

        expect(screen.getByText(text)).toBeTruthy();
    });

    it("calls onRetry once when the user clicks Coba Lagi", () => {
        const onRetry = vi.fn();
        render(<TableLoadError object="satuan" onRetry={onRetry} />);

        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));

        expect(onRetry).toHaveBeenCalledTimes(1);
    });

    it("keeps the link to the home page and shows no server text or error code", () => {
        render(<TableLoadError object="satuan" onRetry={vi.fn()} />);

        expect(screen.getByRole("link", { name: "Kembali ke Beranda" })).toBeTruthy();
        expect(screen.queryByText(/HTTP|500|Request gagal/)).toBeNull();
    });

    it("names the failure as a data error, not a page error, because the page stays (DS-W03)", () => {
        render(<TableLoadError object="satuan" onRetry={vi.fn()} />);

        expect(screen.getByRole("heading", { name: "Gagal Memuat Data" })).toBeTruthy();
        expect(screen.queryByText("Gagal Memuat Halaman")).toBeNull();
    });
});
