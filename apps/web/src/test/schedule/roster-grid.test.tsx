/** @vitest-environment jsdom */
// T67, AC130, AC131, AC132, AC136 (screen): "Jadwal Mingguan" `/schedule/rosters/week`. The real board, grid, palette, day view, and
// reducer; fakes only for the board read, the save mutation, the router, the viewport hook, and the permission wrapper.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ResponseScheduleBoardDTO, ScheduleTimeOffClaimDTO } from "@/lib/contract-types";
import type { RosterBoardFilters } from "@/features/schedule/roster-board.search";
import { shiftOf } from "./pattern.fixtures";

const ANA = "11111111-1111-4111-8111-111111111111";
const BUDI = "22222222-2222-4222-8222-222222222222";
const LOCATION = "33333333-3333-4333-8333-333333333333";
const COMPANY = "44444444-4444-4444-8444-444444444444";
const AREA = "55555555-5555-4555-8555-555555555555";
const CYCLE = "77777777-7777-4777-8777-777777777777";

const mocks = vi.hoisted(() => ({
    navigate: vi.fn(),
    mutateAsync: vi.fn(),
    submit: vi.fn(),
    onFilters: vi.fn(),
    onMove: vi.fn(),
    cycleMembers: [] as string[],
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
    useScheduleCycles: () => ({ data: { items: [{ id: CYCLE, name: "Tim IT" }] } }),
    useScheduleCycle: (id: string | undefined) => ({ data: id ? { members: mocks.cycleMembers.map((member) => ({ id: member })) } : undefined }),
}));
vi.mock("@/features/schedule/use.schedule-roster-actions", () => {
    const mutation = () => ({ mutateAsync: mocks.submit, isPending: false });
    return { useActionScheduleRoster: () => ({ submit: mutation(), giveBack: mutation(), approve: mutation(), lock: mutation(), revise: mutation(), correct: mutation() }) };
});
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
    mocks.cycleMembers = [];
    mocks.submit.mockResolvedValue({});
    mocks.board = boardOf();
    mocks.mutateAsync.mockResolvedValue({ id: "roster-1", row_version: 2, findings: [] });
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

function renderBoard(filters: RosterBoardFilters = {}) {
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    return render(
        <QueryClientProvider client={queryClient}>
            <JotaiProvider store={createStore()}>
                <RosterBoard locationId={LOCATION} periodStart="2026-12-21" filters={filters} onFilters={mocks.onFilters} onMove={mocks.onMove} />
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

describe("AC118: the week navigator", () => {
    it("the arrows move the period start by one period and the header names the period", () => {
        renderBoard();

        expect(within(screen.getByTestId("board-navigator")).getByText(/21.*2026.*27.*2026/)).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: /Minggu berikutnya/ }));
        expect(mocks.onMove).toHaveBeenLastCalledWith("2026-12-28");
        fireEvent.click(screen.getByRole("button", { name: /Minggu sebelumnya/ }));
        expect(mocks.onMove).toHaveBeenLastCalledWith("2026-12-14");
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

    it("the search box writes the URL filter, and Tampilkan Semua clears it (AC133)", () => {
        renderBoard({ q: "Ana" });
        expect(screen.queryByTestId(`roster-row-${BUDI}`)).toBeNull();

        fireEvent.change(screen.getByLabelText("Cari karyawan"), { target: { value: "Bud" } });
        expect(mocks.onFilters).toHaveBeenLastCalledWith({ q: "Bud" });
        fireEvent.click(screen.getByRole("button", { name: "Tampilkan Semua" }));
        expect(mocks.onFilters).toHaveBeenLastCalledWith({});
    });

    it("a filter sends only the rows in view with their versions (BR60, AC133)", async () => {
        renderBoard({ q: "Ana" });
        fireEvent.click(chip("Libur"));
        fireEvent.click(cell(ANA, "2026-12-21"));

        fireEvent.click(screen.getByRole("button", { name: "Simpan Konsep" }));

        await waitFor(() => expect(mocks.mutateAsync).toHaveBeenCalledTimes(1));
        expect(mocks.mutateAsync.mock.calls[0]?.[0].scope).toEqual({ employee_ids: [ANA], versions: [{ employee_id: ANA, version: "v1" }] });
    });

    it("the Siklus filter shows only the members of the Siklus and scopes the save to them (BR60)", async () => {
        mocks.cycleMembers = [BUDI];
        renderBoard({ cycle_id: CYCLE });
        expect(screen.queryByTestId(`roster-row-${ANA}`)).toBeNull();
        expect(screen.getByTestId(`roster-row-${BUDI}`)).toBeTruthy();

        fireEvent.click(chip("Libur"));
        fireEvent.click(cell(BUDI, "2026-12-21"));
        fireEvent.click(screen.getByRole("button", { name: "Simpan Konsep" }));

        await waitFor(() => expect(mocks.mutateAsync).toHaveBeenCalledTimes(1));
        expect(mocks.mutateAsync.mock.calls[0]?.[0].scope.employee_ids).toEqual([BUDI]);
    });

    it("the division select writes the URL filter", () => {
        renderBoard({ division_id: "d1" });

        expect(screen.queryByTestId(`roster-row-${BUDI}`)).toBeNull();
        expect(screen.getByTestId(`roster-row-${ANA}`)).toBeTruthy();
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

    it("a 422 ATTENDANCE_EXISTS shows the Alert, marks the cell that the body names, and keeps the local cells (AC69)", async () => {
        mocks.mutateAsync.mockRejectedValueOnce({ status: 422, body: { code: "ATTENDANCE_EXISTS", details: [{ employee_id: ANA, work_date: "2026-12-22" }] } });
        renderBoard();
        fireEvent.click(chip("Libur"));
        fireEvent.click(cell(ANA, "2026-12-22"));
        fireEvent.click(cell(ANA, "2026-12-23"));

        fireEvent.click(screen.getByRole("button", { name: "Simpan Konsep" }));

        expect((await screen.findByRole("alert")).textContent).toContain("Tanggal ini sudah punya absensi dan tidak dapat diubah.");
        expect(cell(ANA, "2026-12-22").getAttribute("aria-label")).toContain("sudah punya absensi");
        expect(cell(ANA, "2026-12-23").getAttribute("aria-label")).not.toContain("absensi");
        expect(cell(ANA, "2026-12-22").textContent).toBe("Libur");
        expect(mocks.refetch).not.toHaveBeenCalled();
    });

    it("an ATTENDANCE_EXISTS body with no cell list still shows the Alert", async () => {
        mocks.mutateAsync.mockRejectedValueOnce({ status: 422, body: { code: "ATTENDANCE_EXISTS" } });
        renderBoard();
        fireEvent.click(chip("Libur"));
        fireEvent.click(cell(ANA, "2026-12-22"));

        fireEvent.click(screen.getByRole("button", { name: "Simpan Konsep" }));

        expect((await screen.findByRole("alert")).textContent).toContain("sudah punya absensi");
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

describe("the state actions of the footer (AC18, AC19, AC23, AC24, AC25)", () => {
    const saved = (over: Partial<ResponseScheduleBoardDTO> = {}) => boardOf({ id: "roster-1", row_version: 3, status: "DRAFT", ...over });
    const warn = {
        rule_code: "WEEKLY_OFF_COUNT" as const,
        severity: "WARN" as const,
        employee_id: BUDI,
        work_date: null,
        week_start: "2026-12-21",
        message: "Libur mingguan kurang.",
    };

    it("Ajukan waits while edits are unsaved and shows Simpan perubahan dulu", () => {
        mocks.board = saved();
        renderBoard();
        fireEvent.click(chip("Libur"));
        fireEvent.click(cell(ANA, "2026-12-21"));

        expect(screen.getByText("Simpan perubahan dulu")).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Ajukan" })).toBeNull();
    });

    it("the Ajukan dialog names all employees and asks a reason for each fired WARN rule (AC19)", async () => {
        mocks.board = saved({ findings: [warn] });
        renderBoard({ q: "Ana" });

        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));

        expect(await screen.findByText("Ajukan jadwal mingguan Office 1 untuk 2 karyawan?")).toBeTruthy();
        const dialog = within(screen.getByRole("dialog"));
        expect(dialog.getByText("Ana")).toBeTruthy();
        expect(dialog.getByText("Budi")).toBeTruthy();
        const confirm = dialog.getByRole("button", { name: "Ajukan" }) as HTMLButtonElement;
        expect(confirm.disabled).toBe(true);

        fireEvent.change(dialog.getByLabelText("Alasan WEEKLY_OFF_COUNT"), { target: { value: "Toko tutup lebih awal" } });
        expect(confirm.disabled).toBe(false);
        fireEvent.click(confirm);

        await waitFor(() => expect(mocks.submit).toHaveBeenCalledTimes(1));
        expect(mocks.submit.mock.calls[0]?.[0]).toEqual({ id: "roster-1", body: { row_version: 3, warn_reasons: [{ rule_code: "WEEKLY_OFF_COUNT", reason: "Toko tutup lebih awal" }] } });
    });

    it("a BLOCK finding disables Ajukan", () => {
        mocks.board = saved({ findings: [{ ...warn, rule_code: "OVERLAP", severity: "BLOCK" }] });
        renderBoard();

        expect((screen.getByRole("button", { name: "Ajukan" }) as HTMLButtonElement).disabled).toBe(true);
    });

    it("a Diajukan roster shows Kembalikan and Setujui, and no edit control", async () => {
        mocks.board = saved({ status: "SUBMITTED" });
        renderBoard();

        expect(screen.getByRole("button", { name: "Kembalikan" })).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Simpan Konsep" })).toBeNull();
        expect(screen.queryByRole("radiogroup", { name: "Nilai sel" })).toBeNull();
        fireEvent.click(screen.getByRole("button", { name: "Setujui" }));
        fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Setujui" }));

        await waitFor(() => expect(mocks.submit).toHaveBeenCalledWith({ id: "roster-1" }));
    });

    it("Kembalikan needs a reason", async () => {
        mocks.board = saved({ status: "SUBMITTED" });
        renderBoard();
        fireEvent.click(screen.getByRole("button", { name: "Kembalikan" }));
        const dialog = within(await screen.findByRole("dialog"));
        const confirm = dialog.getByRole("button", { name: "Kembalikan" }) as HTMLButtonElement;
        expect(confirm.disabled).toBe(true);

        fireEvent.change(dialog.getByLabelText("Alasan"), { target: { value: "Ada tabrakan shift" } });
        fireEvent.click(confirm);

        await waitFor(() => expect(mocks.submit).toHaveBeenCalledWith({ id: "roster-1", reason: "Ada tabrakan shift" }));
    });

    it("a Disetujui roster shows Kunci Jadwal, and a Terkunci head shows Buat Revisi and Ubah Satu Hari", () => {
        mocks.board = saved({ status: "APPROVED" });
        renderBoard();
        expect(screen.getByRole("button", { name: "Kunci Jadwal" })).toBeTruthy();
        cleanup();

        mocks.board = saved({ status: "LOCKED", is_current: true });
        renderBoard();
        expect(screen.getByRole("button", { name: "Buat Revisi" })).toBeTruthy();
        expect(screen.getByRole("button", { name: "Ubah Satu Hari" })).toBeTruthy();
    });
});

describe("approved time off in a roster cell (T119, schedule delta-time-off §3)", () => {
    const claim = (over: Partial<ScheduleTimeOffClaimDTO> = {}) => ({
        employee_id: ANA,
        work_date: "2026-12-22",
        type_name: "Cuti Tahunan",
        slot: "FULL" as const,
        ...over,
    });

    it("RosterTimeOffTwoClaims: two half-day claims show two lines in slot order, each with its type, never merged", () => {
        // The server sends the claims in slot order; the grid does not trust the order of the list.
        mocks.board = boardOf({ time_off: [claim({ type_name: "Izin", slot: "SECOND_HALF" }), claim({ slot: "FIRST_HALF" })] });
        renderBoard();

        const lines = within(screen.getByTestId(`time-off-${ANA}-2026-12-22`)).getAllByRole("listitem");
        expect(lines.map((line) => line.textContent)).toEqual(["Cuti Tahunan (pagi)", "Izin (siang)"]);
    });

    it("shows one full-day claim as the type name alone, and leaves the entry of the cell as it is (display only)", () => {
        mocks.board = boardOf({ time_off: [claim()] });
        renderBoard();

        expect(within(screen.getByTestId(`time-off-${ANA}-2026-12-22`)).getAllByRole("listitem").map((line) => line.textContent)).toEqual(["Cuti Tahunan"]);
        expect(cell(ANA, "2026-12-22").textContent).toBe("");
        expect(screen.queryByTestId(`time-off-${ANA}-2026-12-21`)).toBeNull();
        expect(screen.queryByTestId(`time-off-${BUDI}-2026-12-22`)).toBeNull();
    });

    it("keeps the claims of other employees and dates in their own cells, and names the leave in the cell label", () => {
        mocks.board = boardOf({ time_off: [claim(), claim({ employee_id: BUDI, work_date: "2026-12-23", type_name: "Izin", slot: "FIRST_HALF" })] });
        renderBoard();

        expect(within(screen.getByTestId(`time-off-${BUDI}-2026-12-23`)).getByText("Izin (pagi)")).toBeTruthy();
        expect(cell(ANA, "2026-12-22").getAttribute("aria-label")).toContain("Cuti: Cuti Tahunan");
    });

    it("RosterTimeOffWarnReason: a WARN on a day with time off shows in the cell, the findings panel, and asks a reason at Ajukan", async () => {
        // The rule code is the choice of the server; the contract lists no time-off code yet, so the test uses an existing WARN code.
        const finding = { rule_code: "EMPTY_SHIFT" as const, severity: "WARN" as const, employee_id: ANA, work_date: "2026-12-22", week_start: null, message: "Karyawan cuti pada tanggal ini." };
        mocks.board = boardOf({ id: "roster-1", row_version: 3, status: "DRAFT", time_off: [claim()], findings: [finding] });
        renderBoard();

        expect(cell(ANA, "2026-12-22").getAttribute("aria-label")).toContain("Karyawan cuti pada tanggal ini.");
        expect(within(screen.getByTestId("findings-WARN")).getByText(/Karyawan cuti pada tanggal ini\./)).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));
        const dialog = within(await screen.findByRole("dialog"));
        expect(dialog.getByText("Alasan: Karyawan cuti pada tanggal ini.")).toBeTruthy();
        expect((dialog.getByRole("button", { name: "Ajukan" }) as HTMLButtonElement).disabled).toBe(true);
        fireEvent.change(dialog.getByLabelText("Alasan EMPTY_SHIFT"), { target: { value: "Cuti dibatalkan, jadwal tetap" } });
        expect((dialog.getByRole("button", { name: "Ajukan" }) as HTMLButtonElement).disabled).toBe(false);
    });
});
