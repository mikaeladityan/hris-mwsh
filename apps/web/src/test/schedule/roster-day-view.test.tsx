/** @vitest-environment jsdom */
// T70, AC131, AC147 (screen): the phone day view of "Jadwal Mingguan". The real day view, sheet, and reducer helpers; no fake except the
// handler of a cell edit.
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { RosterDayView } from "@/features/schedule/components/roster-day-view";
import { cellKey, datesOf, type Cells } from "@/features/schedule/roster-board.cells";
import { shiftOf } from "./pattern.fixtures";

const ANA = "11111111-1111-4111-8111-111111111111";
const BUDI = "22222222-2222-4222-8222-222222222222";
const DATES = datesOf("2026-12-21", "2026-12-27");
const EMPLOYEES = [
    { id: ANA, name: "Ana", employee_number: "E1", pattern_type: "SHIFT" as const },
    { id: BUDI, name: "Budi", employee_number: "E2", pattern_type: "FIXED" as const },
];
const SHIFTS = [shiftOf({ code: "P", name: "Pagi" }), shiftOf({ code: "S", name: "Sore" })];

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};

function renderView(cells: Cells = new Map(), over: { readOnly?: boolean; timeOff?: ReadonlyMap<string, readonly string[]> } = {}) {
    const onSetCell = vi.fn();
    render(<RosterDayView employees={EMPLOYEES} dates={DATES} cells={cells} shifts={SHIFTS} areas={[{ id: "area-1", name: "Dekat Office 1" }]} readOnly={over.readOnly ?? false} timeOff={over.timeOff} onSetCell={onSetCell} />);
    return onSetCell;
}

afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("AC131: one day, strip, buttons, swipe", () => {
    it("shows the first day with its seven-day strip and the employees of the day", () => {
        renderView();

        const view = screen.getByTestId("roster-day-view");
        expect(within(view).getAllByRole("tab")).toHaveLength(7);
        expect(within(view).getByRole("tab", { name: "Sen 21/12" }).getAttribute("aria-selected")).toBe("true");
        expect(screen.getByTestId(`day-row-${ANA}`).textContent).toContain("Ana");
        expect(screen.getByTestId(`day-row-${ANA}`).textContent).toContain("Ikut Pola Kerja");
    });

    it("the buttons stop at the first and the last day", () => {
        renderView();
        const previous = screen.getByRole("button", { name: "Hari sebelumnya" }) as HTMLButtonElement;
        const next = screen.getByRole("button", { name: "Hari berikutnya" }) as HTMLButtonElement;
        expect(previous.disabled).toBe(true);

        for (let step = 0; step < 6; step += 1) fireEvent.click(next);

        expect(screen.getByRole("tab", { name: "Min 27/12" }).getAttribute("aria-selected")).toBe("true");
        expect(next.disabled).toBe(true);
        expect(previous.disabled).toBe(false);
    });

    it("a swipe to the left shows the next day, a swipe to the right the previous day, and a short move does nothing", () => {
        renderView();
        const view = screen.getByTestId("roster-day-view");

        fireEvent.touchStart(view, { touches: [{ clientX: 220 }] });
        fireEvent.touchEnd(view, { changedTouches: [{ clientX: 100 }] });
        expect(screen.getByRole("tab", { name: "Sel 22/12" }).getAttribute("aria-selected")).toBe("true");

        fireEvent.touchStart(view, { touches: [{ clientX: 100 }] });
        fireEvent.touchEnd(view, { changedTouches: [{ clientX: 120 }] });
        expect(screen.getByRole("tab", { name: "Sel 22/12" }).getAttribute("aria-selected")).toBe("true");

        fireEvent.touchStart(view, { touches: [{ clientX: 100 }] });
        fireEvent.touchEnd(view, { changedTouches: [{ clientX: 220 }] });
        expect(screen.getByRole("tab", { name: "Sen 21/12" }).getAttribute("aria-selected")).toBe("true");
    });

    it("a day tab jumps to its day", () => {
        renderView();

        fireEvent.click(screen.getByRole("tab", { name: "Jum 25/12" }));

        expect(screen.getByRole("tab", { name: "Jum 25/12" }).getAttribute("aria-selected")).toBe("true");
    });
});

describe("T119, DS-L07: approved time off on the phone", () => {
    it("shows both half-day claims of the employee and the day, in the order of the grid", () => {
        const timeOff = new Map([[cellKey(ANA, "2026-12-21"), ["Cuti Tahunan (pagi)", "Izin (sore)"]]]);
        renderView(new Map(), { timeOff });

        expect(screen.getByTestId(`day-row-${ANA}`).textContent).toContain("Cuti: Cuti Tahunan (pagi), Izin (sore)");
        expect(screen.getByTestId(`day-row-${BUDI}`).textContent).not.toContain("Cuti:");
    });

    it("shows the time off of the chosen day only", () => {
        const timeOff = new Map([[cellKey(ANA, "2026-12-22"), ["Cuti Tahunan"]]]);
        renderView(new Map(), { timeOff });
        expect(screen.getByTestId(`day-row-${ANA}`).textContent).not.toContain("Cuti:");

        fireEvent.click(screen.getByRole("tab", { name: "Sel 22/12" }));

        expect(screen.getByTestId(`day-row-${ANA}`).textContent).toContain("Cuti: Cuti Tahunan");
    });
});

describe("AC147: split shifts on the phone", () => {
    const split: Cells = new Map([[cellKey(ANA, "2026-12-21"), [{ kind: "SHIFT", code: "P" }, { kind: "SHIFT", code: "S" }]]]);

    it("shows the periods of a day one after another", () => {
        renderView(split);

        expect(screen.getByTestId(`day-row-${ANA}`).textContent).toContain("P · S");
    });

    it("the sheet adds a period after the shifts, up to three, and removes the last one", async () => {
        const onSetCell = renderView(new Map([[cellKey(ANA, "2026-12-21"), [{ kind: "SHIFT", code: "P" }]]]));

        fireEvent.click(screen.getByTestId(`day-row-${ANA}`));
        fireEvent.click(await screen.findByRole("button", { name: "Tambah S" }));

        expect(onSetCell).toHaveBeenCalledWith(cellKey(ANA, "2026-12-21"), [{ kind: "SHIFT", code: "P" }, { kind: "SHIFT", code: "S" }]);
    });

    it("offers Hapus Periode for a split day and no Tambah once there are three periods", async () => {
        const three: Cells = new Map([[cellKey(ANA, "2026-12-21"), [{ kind: "SHIFT", code: "P" }, { kind: "SHIFT", code: "S" }, { kind: "SHIFT", code: "P" }]]]);
        const onSetCell = renderView(three);

        fireEvent.click(screen.getByTestId(`day-row-${ANA}`));

        expect(screen.queryByRole("button", { name: "Tambah S" })).toBeNull();
        fireEvent.click(await screen.findByRole("button", { name: "Hapus Periode" }));
        expect(onSetCell).toHaveBeenCalledWith(cellKey(ANA, "2026-12-21"), [{ kind: "SHIFT", code: "P" }, { kind: "SHIFT", code: "S" }]);
    });
});

describe("the sheet values and the read-only state", () => {
    it("a SHIFT row gets no WFO or WFA, a fixed row does (A-U11)", async () => {
        renderView();

        fireEvent.click(screen.getByTestId(`day-row-${ANA}`));
        expect(screen.queryByRole("button", { name: "WFO" })).toBeNull();
        expect(screen.getByRole("button", { name: "Libur" })).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Libur" }));
        await waitFor(() => expect(screen.queryByRole("button", { name: "Ikut Pola Kerja" })).toBeNull());
        cleanup();

        renderView();
        fireEvent.click(screen.getByTestId(`day-row-${BUDI}`));
        expect(screen.getByRole("button", { name: "WFO" })).toBeTruthy();
        expect(screen.getByRole("button", { name: "WFA" })).toBeTruthy();
    });

    it("a read-only roster opens no sheet", () => {
        renderView(new Map(), { readOnly: true });

        expect((screen.getByTestId(`day-row-${ANA}`) as HTMLButtonElement).disabled).toBe(true);
    });
});
