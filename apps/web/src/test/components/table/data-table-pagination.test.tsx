/** @vitest-environment jsdom */
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { DataTablePagination } from "@/components/ui/table/data-table-pagination";

afterEach(() => {
    cleanup();
});

/** The page indicator splits its text over a span, so match the normalized text of the whole box. */
const pageIndicator = (expected: string) => (_content: string, element: Element | null): boolean =>
    element?.tagName === "DIV" && element.children.length === 1 && element.textContent?.replace(/\s+/g, " ").trim() === expected;

describe("DataTablePagination", () => {
    it("renders page info correctly when total > 0", () => {
        render(
            <DataTablePagination
                page={2}
                take={25}
                total={120}
                onPageChange={vi.fn()}
                onPageSizeChange={vi.fn()}
            />,
        );
        expect(screen.getByText("26-50")).toBeDefined();
        expect(screen.getByText("120")).toBeDefined();
    });

    it("renders 0-0 when total is 0 and disables navigation", () => {
        render(
            <DataTablePagination
                page={1}
                take={25}
                total={0}
                onPageChange={vi.fn()}
                onPageSizeChange={vi.fn()}
            />,
        );
        expect(screen.getByText("0-0")).toBeDefined();
        const buttons = screen.getAllByRole("button");
        expect(buttons.filter((b) => (b as HTMLButtonElement).disabled).length).toBeGreaterThanOrEqual(4);
    });

    it("names the four icon buttons for screen readers (QA Q9)", () => {
        render(<DataTablePagination page={2} take={25} total={120} onPageChange={vi.fn()} onPageSizeChange={vi.fn()} />);
        for (const name of ["Halaman pertama", "Halaman sebelumnya", "Halaman berikutnya", "Halaman terakhir"]) {
            expect(screen.getByRole("button", { name })).toBeDefined();
        }
    });

    it("invokes onPageChange when clicking next/prev buttons", () => {
        const onPageChange = vi.fn();
        render(
            <DataTablePagination
                page={2}
                take={25}
                total={120}
                onPageChange={onPageChange}
                onPageSizeChange={vi.fn()}
            />,
        );
        const buttons = screen.getAllByRole("button");
        // buttons[0]: first, buttons[1]: prev, buttons[2]: next, buttons[3]: last
        fireEvent.click(buttons[2]!);
        expect(onPageChange).toHaveBeenCalledWith(3);
    });

    const CAPPED_INFO = "Hanya 10.000 data pertama yang bisa dibuka. Persempit pencarian atau filter untuk melihat data lain.";

    it("caps the page count at the list window and shows the info text (AC11)", () => {
        const onPageChange = vi.fn();
        render(<DataTablePagination page={1} take={20} total={25000} onPageChange={onPageChange} onPageSizeChange={vi.fn()} />);
        expect(screen.getByText(pageIndicator("1 / 500"))).toBeDefined();
        expect(screen.getByText(CAPPED_INFO)).toBeDefined();
        fireEvent.click(screen.getByRole("button", { name: "Halaman terakhir" }));
        expect(onPageChange).toHaveBeenCalledWith(500);
    });

    const footerText = () => screen.getByText(/^Menampilkan/).textContent?.replace(/\s+/g, " ").trim();

    it.each([
        { take: 20, last: 500 },
        { take: 30, last: 333 },
        { take: 500, last: 20 },
    ])("with totalCapped shows 10.000+, the info text, and last page $last at take $take (BR10, BR11)", ({ take, last }) => {
        const onPageChange = vi.fn();
        render(<DataTablePagination page={1} take={take} total={10000} totalCapped onPageChange={onPageChange} onPageSizeChange={vi.fn()} />);
        expect(footerText()).toBe(`Menampilkan 1-${take} dari 10.000+`);
        expect(screen.getByText(CAPPED_INFO)).toBeDefined();
        fireEvent.click(screen.getByRole("button", { name: "Halaman terakhir" }));
        expect(onPageChange).toHaveBeenCalledWith(last);
    });

    it("without totalCapped keeps the raw total and no info text at total 10000 and take 20", () => {
        render(<DataTablePagination page={1} take={20} total={10000} onPageChange={vi.fn()} onPageSizeChange={vi.fn()} />);
        expect(footerText()).toBe("Menampilkan 1-20 dari 10.000");
        expect(screen.queryByText(CAPPED_INFO)).toBeNull();
    });

    it("with totalCapped false at total 10000 and take 30 shows the raw total and no info text (BR10)", () => {
        const onPageChange = vi.fn();
        render(<DataTablePagination page={1} take={30} total={10000} totalCapped={false} onPageChange={onPageChange} onPageSizeChange={vi.fn()} />);
        expect(footerText()).toBe("Menampilkan 1-30 dari 10.000");
        expect(screen.queryByText(CAPPED_INFO)).toBeNull();
        fireEvent.click(screen.getByRole("button", { name: "Halaman terakhir" }));
        expect(onPageChange).toHaveBeenCalledWith(333);
    });

    it("without totalCapped falls back to the window heuristic at total 10000 and take 30", () => {
        render(<DataTablePagination page={1} take={30} total={10000} onPageChange={vi.fn()} onPageSizeChange={vi.fn()} />);
        expect(screen.getByText(CAPPED_INFO)).toBeDefined();
    });

    it("shows all pages and no info text when the data fits the window (AC12)", () => {
        const onPageChange = vi.fn();
        render(<DataTablePagination page={1} take={20} total={180} onPageChange={onPageChange} onPageSizeChange={vi.fn()} />);
        expect(screen.getByText(pageIndicator("1 / 9"))).toBeDefined();
        expect(screen.queryByText(CAPPED_INFO)).toBeNull();
        fireEvent.click(screen.getByRole("button", { name: "Halaman terakhir" }));
        expect(onPageChange).toHaveBeenCalledWith(9);
    });
});
