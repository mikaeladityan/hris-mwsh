/** @vitest-environment jsdom */
// T67, AC130, AC131, AC132, AC136 (screen): "Jadwal Mingguan" `/schedule/rosters/week`. The real board, grid, palette, day view, and
// reducer; fakes only for the board read, the save mutation, the router, the viewport hook, and the permission wrapper.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ResponseScheduleBoardDTO } from "@/lib/contract-types";
import { shiftOf } from "./pattern.fixtures";

const ANA = "11111111-1111-4111-8111-111111111111";
const BUDI = "22222222-2222-4222-8222-222222222222";
const LOCATION = "33333333-3333-4333-8333-333333333333";
const COMPANY = "44444444-4444-4444-8444-444444444444";
const AREA = "55555555-5555-4555-8555-555555555555";

const mocks = vi.hoisted(() => ({
    navigate: vi.fn(),
    mutateAsync: vi.fn(),
    refetch: vi.fn(),
    mobile: false,
    board: undefined as ResponseScheduleBoardDTO | undefined,
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useNavigate: () => mocks.navigate,
    useBlocker: () => ({ status: "idle" }),
    Link: ({ to, children }: { to: string; children: ReactNode }) => createElement("a", { href: to }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/components/auth/can", () => ({ Can: ({ children }: { children: ReactNode }) => children }));
vi.mock("@/hooks/use-mobile", () => ({ useIsMobile: () => mocks.mobile }));
vi.mock("@/features/schedule/use.schedule", () => ({
    useScheduleBoard: () => ({ data: mocks.board, isLoading: false, isError: false, refetch: mocks.refetch, dataUpdatedAt: 1 }),
}));
vi.mock("@/features/schedule/use.schedule-board", () => ({
    useActionScheduleBoardSave: () => ({ save: { mutateAsync: mocks.mutateAsync, isPending: false } }),
}));

import { RosterBoard } from "@/features/schedule/components/roster-board";

// The Radix toggle group and menus measure their size in jsdom.
globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
window.HTMLElement.prototype.scrollIntoView ??= () => undefined;

const boardOf = (over: Partial<ResponseScheduleBoardDTO> = {}): ResponseScheduleBoardDTO => ({
    id: null,
    company: { id: COMPANY, name: "PT Maju" },
    location: { id: LOCATION, code: "O1", name: "Office 1", time_zone: "Asia/Jakarta", company_id: COMPANY },
    period_start: "2026-12-21",
    period_end: "2026-12-27",
    status: null,
    row_version: null,
    pattern_version_id: null,
    shifts: [shiftOf({ code: "P", name: "Pagi" })],
    employees: [
        { id: ANA, employee_number: "E001", name: "Ana", division: { id: "d1", name: "IT" }, pattern_type: "FIXED", arrangement_rule: null },
        { id: BUDI, employee_number: "E002", name: "Budi", division: { id: "d2", name: "Toko" }, pattern_type: "SHIFT", arrangement_rule: null },
    ],
    employee_versions: { [ANA]: "v1", [BUDI]: "v1" },
    wfa_areas: [{ id: AREA, name: "Dekat Office 1" }],
    entries: [],
    calendar_days: [{ work_date: "2026-12-25", calendar_entry_id: "66666666-6666-4666-8666-666666666666", day_type_name: "Natal", effect: "OFF", work_from: null, work_until: null }],
    findings: [],
    warn_reasons: [],
    revisions: [],
    ...over,
});

const cell = (employee: string, date: string) => screen.getByTestId(`cell-${employee}-${date}`);
const chip = (name: string) => screen.getByRole("radio", { name });

beforeEach(() => {
    mocks.mobile = false;
    mocks.board = boardOf();
    mocks.mutateAsync.mockResolvedValue({ id: "roster-1", row_version: 2, findings: [] });
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

function renderBoard() {
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    return render(
        <QueryClientProvider client={queryClient}>
            <JotaiProvider store={createStore()}>
                <RosterBoard locationId={LOCATION} periodStart="2026-12-21" />
            </JotaiProvider>
        </QueryClientProvider>,
    );
}

describe("AC130: paint, undo, escape, drag", () => {
    it("a chip and a click set the cell, and Urungkan reverts it", () => {
        renderBoard();

        fireEvent.click(chip("WFO"));
        fireEvent.click(cell(ANA, "2026-12-21"));
        expect(cell(ANA, "2026-12-21").textContent).toBe("WFO");

        fireEvent.click(screen.getByRole("button", { name: /Urungkan/ }));
        expect(cell(ANA, "2026-12-21").textContent).toBe("");
    });

    it("Esc clears the chip, so a click paints nothing", () => {
        renderBoard();
        fireEvent.click(chip("WFO"));

        fireEvent.keyDown(cell(ANA, "2026-12-21"), { key: "Escape" });
        fireEvent.click(cell(ANA, "2026-12-21"));

        expect(chip("WFO").getAttribute("aria-checked")).toBe("false");
        expect(cell(ANA, "2026-12-21").textContent).toBe("");
    });

    it("a drag over a run paints each cell of it as one edit", () => {
        renderBoard();
        fireEvent.click(chip("Libur"));

        fireEvent.pointerDown(cell(ANA, "2026-12-21"), { button: 0 });
        fireEvent.pointerEnter(cell(ANA, "2026-12-22"));
        fireEvent.pointerEnter(cell(ANA, "2026-12-23"));
        fireEvent.pointerUp(window);

        expect(["21", "22", "23"].map((day) => cell(ANA, `2026-12-${day}`).textContent)).toEqual(["Libur", "Libur", "Libur"]);
        fireEvent.click(screen.getByRole("button", { name: /Urungkan/ }));
        expect(["21", "22", "23"].map((day) => cell(ANA, `2026-12-${day}`).textContent)).toEqual(["", "", ""]);
    });

    it("the cell menu is the keyboard path: arrow keys move, Enter opens, a value sets the cell", async () => {
        renderBoard();
        cell(ANA, "2026-12-21").focus();

        fireEvent.keyDown(cell(ANA, "2026-12-21"), { key: "ArrowRight" });
        expect(document.activeElement).toBe(cell(ANA, "2026-12-22"));
        fireEvent.keyDown(cell(ANA, "2026-12-22"), { key: "Enter" });
        fireEvent.click(await screen.findByRole("menuitem", { name: "Libur" }));

        await waitFor(() => expect(cell(ANA, "2026-12-22").textContent).toBe("Libur"));
    });

    it("the menu adds a second period to a shift cell (BR62)", async () => {
        mocks.board = boardOf({ entries: [{ employee_id: BUDI, work_date: "2026-12-21", shift_id: null, shift_code: "P", is_day_off: false }] });
        renderBoard();

        fireEvent.keyDown(cell(BUDI, "2026-12-21"), { key: "Enter" });
        fireEvent.click(await screen.findByRole("menuitem", { name: "Tambah P" }));

        await waitFor(() => expect(cell(BUDI, "2026-12-21").textContent).toBe("P · P"));
    });
});

describe("AC136: a mode chip skips SHIFT rows", () => {
  it("paints the fixed row and says that one row was skipped", () => {
        renderBoard();
        fireEvent.click(chip("WFO"));

        fireEvent.pointerDown(cell(ANA, "2026-12-21"), { button: 0 });
        fireEvent.pointerEnter(cell(BUDI, "2026-12-21"));
        fireEvent.pointerUp(window);

        expect(cell(ANA, "2026-12-21").textContent).toBe("WFO");
        expect(cell(BUDI, "2026-12-21").textContent).toBe("");
        expect(screen.getByText("1 baris dilewati: pola kerja shift tidak memakai WFO atau WFA.")).toBeTruthy();
    });
});

describe("AC132: counts", () => {
    it("shows the counts of the day and of the employee, and the holiday mark in the header", () => {
        renderBoard();
        fireEvent.click(chip("WFO"));
        fireEvent.click(cell(ANA, "2026-12-21"));
        fireEvent.click(cell(ANA, "2026-12-22"));

        // Monday and Tuesday each hold one WFO; the other five days hold none.
        expect(within(screen.getByTestId("roster-footer")).getAllByText("WFO 1 · WFA 0")).toHaveLength(2);
        expect(within(screen.getByTestId("roster-footer")).getAllByText("WFO 0 · WFA 0")).toHaveLength(5);
        expect(within(screen.getByTestId(`roster-row-${ANA}`)).getByText("2 WFO · 0 WFA · Libur 0")).toBeTruthy();
        expect(screen.getByText("Natal")).toBeTruthy();
        expect(cell(ANA, "2026-12-25").textContent).toBe("Libur");
    });
});

describe("the save and the findings", () => {
    it("creates the Konsep at the first save: board id null, the entries, and the keys (BR54)", async () => {
        renderBoard();
        expect((screen.getByRole("button", { name: "Simpan Konsep" }) as HTMLButtonElement).disabled).toBe(true);
        fireEvent.click(chip("WFA"));
        fireEvent.click(cell(ANA, "2026-12-21"));

        fireEvent.click(screen.getByRole("button", { name: "Simpan Konsep" }));

        await waitFor(() => expect(mocks.mutateAsync).toHaveBeenCalledTimes(1));
        const request = mocks.mutateAsync.mock.calls[0]?.[0];
        expect(request.board).toMatchObject({ id: null, row_version: null, location_id: LOCATION, period_start: "2026-12-21" });
        expect(request.entries).toEqual([{ employee_id: ANA, work_date: "2026-12-21", shift_code: null, work_mode: "WFA", wfa_area_id: null }]);
        expect(request.scope).toBeUndefined();
        expect(request.keys.create).not.toBe(request.keys.save);
        await waitFor(() => expect(mocks.refetch).toHaveBeenCalled());
    });

    it("a filter sends only the rows in view with their versions (BR60, AC133)", async () => {
        renderBoard();
        fireEvent.change(screen.getByLabelText("Cari karyawan"), { target: { value: "Ana" } });
        expect(screen.queryByTestId(`roster-row-${BUDI}`)).toBeNull();
        fireEvent.click(chip("Libur"));
        fireEvent.click(cell(ANA, "2026-12-21"));

        fireEvent.click(screen.getByRole("button", { name: "Simpan Konsep" }));

        await waitFor(() => expect(mocks.mutateAsync).toHaveBeenCalledTimes(1));
        expect(mocks.mutateAsync.mock.calls[0]?.[0].scope).toEqual({ employee_ids: [ANA], versions: [{ employee_id: ANA, version: "v1" }] });
        fireEvent.click(screen.getByRole("button", { name: "Tampilkan Semua" }));
        expect(screen.getByTestId(`roster-row-${BUDI}`)).toBeTruthy();
    });

    it("a 409 STALE_SCOPE shows the alert with Muat Ulang Baris and keeps the local cells (AC135)", async () => {
        mocks.mutateAsync.mockRejectedValueOnce({ status: 409, body: { code: "STALE_SCOPE" } });
        renderBoard();
        fireEvent.click(chip("Libur"));
        fireEvent.click(cell(ANA, "2026-12-21"));

        fireEvent.click(screen.getByRole("button", { name: "Simpan Konsep" }));

        expect(await screen.findByRole("button", { name: "Muat Ulang Baris" })).toBeTruthy();
        expect(cell(ANA, "2026-12-21").textContent).toBe("Libur");
    });

    it("lists the findings in two groups and marks the cell (AC109)", () => {
        mocks.board = boardOf({
            findings: [
                { rule_code: "MIN_REST", severity: "BLOCK", employee_id: ANA, work_date: "2026-12-22", week_start: null, message: "Istirahat antar shift kurang dari 11 jam." },
                { rule_code: "WEEKLY_OFF_COUNT", severity: "WARN", employee_id: BUDI, work_date: null, week_start: "2026-12-21", message: "Libur mingguan kurang." },
            ],
        });
        renderBoard();

        expect(within(screen.getByTestId("findings-BLOCK")).getByText(/Istirahat antar shift kurang dari 11 jam/)).toBeTruthy();
        expect(within(screen.getByTestId("findings-WARN")).getByText(/Libur mingguan kurang/)).toBeTruthy();
        expect(screen.getByText("1 Harus Diperbaiki")).toBeTruthy();
        expect(cell(ANA, "2026-12-22").getAttribute("aria-label")).toContain("Ada masalah: Istirahat antar shift kurang dari 11 jam.");
    });
});

describe("AC131: the phone shows one day", () => {
    it("a wide viewport shows the grid and the palette", () => {
        renderBoard();

        expect(screen.getByTestId("roster-grid")).toBeTruthy();
        expect(screen.queryByTestId("roster-day-view")).toBeNull();
    });

    it("a phone shows one day with buttons and a swipe, and the sheet sets a value", async () => {
        mocks.mobile = true;
        renderBoard();
        const view = screen.getByTestId("roster-day-view");
        expect(screen.queryByTestId("roster-grid")).toBeNull();
        expect(within(view).getByRole("tab", { name: "Sen 21/12" }).getAttribute("aria-selected")).toBe("true");

        fireEvent.click(within(view).getByRole("button", { name: "Hari berikutnya" }));
        expect(within(view).getByRole("tab", { name: "Sel 22/12" }).getAttribute("aria-selected")).toBe("true");

        fireEvent.touchStart(view, { touches: [{ clientX: 200 }] });
        fireEvent.touchEnd(view, { changedTouches: [{ clientX: 80 }] });
        expect(within(view).getByRole("tab", { name: "Rab 23/12" }).getAttribute("aria-selected")).toBe("true");

        fireEvent.click(screen.getByTestId(`day-row-${ANA}`));
        fireEvent.click(await screen.findByRole("button", { name: "WFO" }));
        await waitFor(() => expect(screen.getByTestId(`day-row-${ANA}`).textContent).toContain("WFO"));
        expect(screen.getByTestId("day-footer").textContent).toBe("WFO 1 · WFA 0");
    });
});
