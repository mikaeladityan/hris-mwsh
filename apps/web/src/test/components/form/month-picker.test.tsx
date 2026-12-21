/** @vitest-environment jsdom */
import { describe, expect, test, vi } from "vitest";
import { render, screen, fireEvent } from "@testing-library/react";
import { MonthPicker } from "@/components/ui/form/month-picker";

const MONTHS = ["Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"];

function openPicker() {
    fireEvent.click(screen.getByRole("button", { name: /Pilih Bulan|\d{4}/ }));
}

function monthButton(name: string) {
    return screen.getByRole("button", { name }) as HTMLButtonElement;
}

describe("MonthPicker open state", () => {
    test("closes the month grid after a month pick and calls onChange once", () => {
        const onChange = vi.fn();
        render(<MonthPicker value={{ month: 3, year: 2026 }} onChange={onChange} />);
        openPicker();

        fireEvent.click(monthButton("Sep"));

        expect(onChange).toHaveBeenCalledTimes(1);
        expect(onChange).toHaveBeenCalledWith({ month: 9, year: 2026 });
        expect(screen.queryByRole("button", { name: "Sep" })).toBeNull();
    });

    test("keeps the month grid open after year navigation", () => {
        const onChange = vi.fn();
        render(<MonthPicker value={{ month: 3, year: 2026 }} onChange={onChange} />);
        openPicker();

        fireEvent.click(screen.getByRole("button", { name: "Tahun sebelumnya" }));
        expect(screen.getByText("2025")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Tahun berikutnya" }));

        expect(screen.getByText("2026")).toBeTruthy();
        expect(screen.getByRole("button", { name: "Sep" })).toBeTruthy();
        expect(onChange).not.toHaveBeenCalled();
    });

    test("keeps the month grid open when a disabled month is clicked", () => {
        const onChange = vi.fn();
        render(<MonthPicker value={{ month: 3, year: 2026 }} max={{ year: 2026, month: 10 }} onChange={onChange} />);
        openPicker();

        fireEvent.click(monthButton("Nov"));

        expect(onChange).not.toHaveBeenCalled();
        expect(screen.getByRole("button", { name: "Nov" })).toBeTruthy();
    });
});

describe("MonthPicker max", () => {
    test("disables months after max in the max year", () => {
        render(<MonthPicker value={{ month: 3, year: 2026 }} max={{ year: 2026, month: 10 }} onChange={vi.fn()} />);
        openPicker();

        MONTHS.forEach((name, index) => {
            expect(monthButton(name).disabled).toBe(index + 1 > 10);
        });
    });

    test("does not call onChange for a disabled month", () => {
        const onChange = vi.fn();
        render(<MonthPicker value={{ month: 3, year: 2026 }} max={{ year: 2026, month: 10 }} onChange={onChange} />);
        openPicker();

        fireEvent.click(monthButton("Nov"));
        expect(onChange).not.toHaveBeenCalled();

        fireEvent.click(monthButton("Okt"));
        expect(onChange).toHaveBeenCalledWith({ month: 10, year: 2026 });
    });

    test("disables the next-year button at the max year and enables it before", () => {
        render(<MonthPicker value={{ month: 3, year: 2026 }} max={{ year: 2026, month: 10 }} onChange={vi.fn()} />);
        openPicker();

        const next = screen.getByRole("button", { name: "Tahun berikutnya" }) as HTMLButtonElement;
        expect(next.disabled).toBe(true);

        fireEvent.click(screen.getByRole("button", { name: "Tahun sebelumnya" }));
        expect(screen.getByText("2025")).toBeTruthy();
        expect(next.disabled).toBe(false);
        MONTHS.forEach((name) => expect(monthButton(name).disabled).toBe(false));
    });

    test("keeps every month and the next-year button enabled without max", () => {
        render(<MonthPicker value={{ month: 12, year: 2026 }} onChange={vi.fn()} />);
        openPicker();

        MONTHS.forEach((name) => expect(monthButton(name).disabled).toBe(false));
        expect((screen.getByRole("button", { name: "Tahun berikutnya" }) as HTMLButtonElement).disabled).toBe(false);
    });
});
