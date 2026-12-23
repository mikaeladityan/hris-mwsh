/** @vitest-environment jsdom */
// T68, AC75 to AC77, AC115 to AC117, AC119 (screen): the panels `Isi Sekaligus`, `Isi dari Siklus`, and the dialog `Salin dari Minggu Lain`.
// The real panels and helpers; fakes for the three write hooks, the Siklus reads, and the Radix select and date picker.
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { createContext, useContext, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ResponseScheduleBoardDTO, ResponseScheduleBulkFillDTO } from "@/lib/contract-types";
import { cellKey } from "@/features/schedule/roster-board.cells";
import { shiftOf } from "./pattern.fixtures";

const ANA = "11111111-1111-4111-8111-111111111111";
const BUDI = "22222222-2222-4222-8222-222222222222";
const LOCATION = "33333333-3333-4333-8333-333333333333";
const COMPANY = "44444444-4444-4444-8444-444444444444";
const CYCLE = "55555555-5555-4555-8555-555555555555";

const mocks = vi.hoisted(() => ({ preview: vi.fn(), fill: vi.fn(), copy: vi.fn(), copyFirst: vi.fn() }));

vi.mock("@/features/schedule/use.schedule-roster-fill", () => ({
    useActionScheduleRosterFill: () => ({
        preview: { mutateAsync: mocks.preview, isPending: false },
        fill: { mutateAsync: mocks.fill, isPending: false },
        copy: { mutateAsync: mocks.copy, isPending: false },
        copyFirst: { mutateAsync: mocks.copyFirst, isPending: false },
    }),
}));
vi.mock("@/features/schedule/use.schedule", () => ({
    useScheduleCycles: () => ({ data: { items: [{ id: CYCLE, name: "Tim IT" }] } }),
    useScheduleCycle: (id: string | undefined) => ({
        data: id
            ? {
                  anchor_date: "2027-03-08",
                  weeks: 1,
                  members: [{ id: ANA, employee_number: "E1", name: "Ana" }],
                  cells: [{ employee_id: ANA, day_no: 1, shift_code: null, is_day_off: false, work_mode: "WFO", wfa_area_id: null, wfa_area_name: null }],
              }
            : undefined,
    }),
}));
// The Radix select needs a layout engine: the double keeps the contract (value, onValueChange, items).
const SelectContext = createContext<(value: string) => void>(() => undefined);
vi.mock("@/components/ui/select", () => ({
    Select: ({ onValueChange, children }: { onValueChange: (value: string) => void; children: ReactNode }) => <SelectContext.Provider value={onValueChange}>{children}</SelectContext.Provider>,
    SelectTrigger: ({ children }: { children: ReactNode }) => <div>{children}</div>,
    SelectValue: () => null,
    SelectContent: ({ children }: { children: ReactNode }) => <div>{children}</div>,
    SelectItem: ({ value, children }: { value: string; children: ReactNode }) => {
        const choose = useContext(SelectContext);
        return (
            <button type="button" role="option" onClick={() => choose(value)}>
                {children}
            </button>
        );
    },
}));
vi.mock("@/components/ui/form/date-picker", () => ({
    DatePickerField: ({ "aria-label": label, value, onChange }: { "aria-label": string; value?: string; onChange: (date: string) => void }) => (
        <input aria-label={label} value={value ?? ""} onChange={(event) => onChange(event.target.value)} />
    ),
}));

import { RosterCopyDialog } from "@/features/schedule/components/roster-copy-dialog";
import { RosterFillPanel } from "@/features/schedule/components/roster-fill-panel";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};

const board = (over: Partial<ResponseScheduleBoardDTO> = {}): ResponseScheduleBoardDTO => ({
    id: "roster-1",
    company: { id: COMPANY, name: "PT Maju" },
    location: { id: LOCATION, code: "O1", name: "Office 1", time_zone: "Asia/Jakarta", company_id: COMPANY },
    period_start: "2027-03-08",
    period_end: "2027-03-14",
    status: "DRAFT",
    row_version: 3,
    pattern_version_id: null,
    shifts: [shiftOf({ code: "P", name: "Pagi" })],
    employees: [
        { id: ANA, employee_number: "E1", name: "Ana", division: null, pattern_type: "FIXED", arrangement_rule: null },
        { id: BUDI, employee_number: "E2", name: "Budi", division: null, pattern_type: "SHIFT", arrangement_rule: null },
    ],
    employee_versions: { [ANA]: "va", [BUDI]: "vb" },
    wfa_areas: [],
    entries: [],
    calendar_days: [],
    findings: [],
    warn_reasons: [],
    revisions: [],
    ...over,
});
const employeesOf = (b: ResponseScheduleBoardDTO) => b.employees.map(({ id, name, pattern_type }) => ({ id, name, pattern_type }));
const DATES = ["2027-03-08", "2027-03-09", "2027-03-10", "2027-03-11", "2027-03-12", "2027-03-13", "2027-03-14"];

const previewResult = (over: Partial<ResponseScheduleBulkFillDTO> = {}): ResponseScheduleBulkFillDTO => ({
    dry_run: true,
    cells_to_change: 10,
    rosters_to_create: 1,
    skipped_attendance: 1,
    skipped_missing_shift: 0,
    skipped_periods: [],
    roster_ids: [],
    skipped_cells: [],
    scope_versions: [{ period_start: "2027-03-08", employee_id: ANA, version: "va" }],
    ...over,
});

function renderPanel(mode: "BULK" | "CYCLE", over: { dirty?: boolean; board?: ResponseScheduleBoardDTO } = {}) {
    const b = over.board ?? board();
    const props = { onClose: vi.fn(), onLocalFill: vi.fn(), onDone: vi.fn() };
    render(<RosterFillPanel mode={mode} board={b} locationId={LOCATION} employees={employeesOf(b)} dates={DATES} dirty={over.dirty ?? false} {...props} />);
    return props;
}

beforeEach(() => {
    mocks.preview.mockResolvedValue(previewResult());
    mocks.fill.mockResolvedValue(previewResult({ dry_run: false, roster_ids: ["roster-1"] }));
    mocks.copy.mockResolvedValue({});
    mocks.copyFirst.mockResolvedValue({});
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("AC75, AC76: Isi Sekaligus", () => {
    it("needs employees, days, and a value; shows the preview; then fills with the version pairs of the preview", async () => {
        const props = renderPanel("BULK");
        const fillButton = screen.getByRole("button", { name: "Isi Jadwal" }) as HTMLButtonElement;
        const previewButton = screen.getByRole("button", { name: "Lihat Pratinjau" }) as HTMLButtonElement;
        expect(previewButton.disabled).toBe(true);

        fireEvent.click(screen.getByRole("checkbox", { name: "Ana" }));
        fireEvent.click(screen.getByRole("option", { name: "WFO" }));
        expect(previewButton.disabled).toBe(false);
        expect(fillButton.disabled).toBe(true);
        fireEvent.click(previewButton);

        expect(await screen.findByText("Akan diubah: 10 sel, 1 jadwal baru. Dilewati: 1 sudah ada absensi.")).toBeTruthy();
        expect(mocks.preview.mock.calls[0]?.[0]).toMatchObject({ dry_run: true, employee_ids: [ANA], weekdays: [1, 2, 3, 4, 5], value: { kind: "WORK_MODE", work_mode: "WFO" }, from_period_start: "2027-03-08", until_date: "2027-03-14", location_id: LOCATION });
        fireEvent.click(fillButton);

        await waitFor(() => expect(mocks.fill).toHaveBeenCalledTimes(1));
        const real = mocks.fill.mock.calls[0]?.[0];
        expect(real).toMatchObject({ dry_run: false, scope_versions: [{ period_start: "2027-03-08", employee_id: ANA, version: "va" }] });
        expect(real.idempotency_key).not.toBe(mocks.preview.mock.calls[0]?.[0].idempotency_key);
        await waitFor(() => expect(props.onDone).toHaveBeenCalled());
    });

    it("AC84: the preview of four periods names the two that are skipped, with their state", async () => {
        mocks.preview.mockResolvedValueOnce(
            previewResult({
                cells_to_change: 20,
                rosters_to_create: 2,
                skipped_attendance: 0,
                skipped_periods: [
                    { period_start: "2027-03-15", status: "APPROVED" },
                    { period_start: "2027-03-22", status: "LOCKED", open_revision: false },
                ],
            }),
        );
        renderPanel("BULK");
        fireEvent.click(screen.getByRole("checkbox", { name: "Ana" }));
        fireEvent.click(screen.getByRole("option", { name: "WFO" }));
        fireEvent.click(screen.getByRole("radio", { name: "Sampai tanggal" }));
        fireEvent.change(screen.getByLabelText("Sampai tanggal"), { target: { value: "2027-04-04" } });

        fireEvent.click(screen.getByRole("button", { name: "Lihat Pratinjau" }));

        expect((await screen.findByRole("status")).textContent).toBe("Akan diubah: 20 sel, 2 jadwal baru. Periode dilewati: 15/03/2027 (Disetujui), 22/03/2027 (Terkunci).");
    });

    it("a change after the preview asks for a new preview", async () => {
        renderPanel("BULK");
        fireEvent.click(screen.getByRole("checkbox", { name: "Ana" }));
        fireEvent.click(screen.getByRole("option", { name: "Libur" }));
        fireEvent.click(screen.getByRole("button", { name: "Lihat Pratinjau" }));
        await screen.findByRole("status");

        fireEvent.click(screen.getByRole("button", { name: "Semua" }));

        expect(screen.queryByRole("status")).toBeNull();
        expect((screen.getByRole("button", { name: "Isi Jadwal" }) as HTMLButtonElement).disabled).toBe(true);
    });

    it("Sampai tanggal sends the chosen end date", async () => {
        renderPanel("BULK");
        fireEvent.click(screen.getByRole("checkbox", { name: "Ana" }));
        fireEvent.click(screen.getByRole("option", { name: "P" }));
        fireEvent.click(screen.getByRole("radio", { name: "Sampai tanggal" }));
        fireEvent.change(screen.getByLabelText("Sampai tanggal"), { target: { value: "2027-04-04" } });

        fireEvent.click(screen.getByRole("button", { name: "Lihat Pratinjau" }));

        await waitFor(() => expect(mocks.preview.mock.calls[0]?.[0]).toMatchObject({ until_date: "2027-04-04", value: { kind: "SHIFT", shift_code: "P" } }));
    });

    it("waits while edits are unsaved (AC77)", () => {
        renderPanel("BULK", { dirty: true });
        fireEvent.click(screen.getByRole("checkbox", { name: "Ana" }));
        fireEvent.click(screen.getByRole("option", { name: "WFO" }));

        expect(screen.getByText("Simpan perubahan dulu.")).toBeTruthy();
        expect((screen.getByRole("button", { name: "Lihat Pratinjau" }) as HTMLButtonElement).disabled).toBe(true);
    });

    it("keeps the panel open and the preview when the real fill is refused", async () => {
        mocks.fill.mockRejectedValueOnce(new Error("409"));
        const props = renderPanel("BULK");
        fireEvent.click(screen.getByRole("checkbox", { name: "Ana" }));
        fireEvent.click(screen.getByRole("option", { name: "WFO" }));
        fireEvent.click(screen.getByRole("button", { name: "Lihat Pratinjau" }));
        await screen.findByRole("status");

        fireEvent.click(screen.getByRole("button", { name: "Isi Jadwal" }));

        await waitFor(() => expect(mocks.fill).toHaveBeenCalled());
        expect(props.onClose).not.toHaveBeenCalled();
        expect(screen.getByRole("status")).toBeTruthy();
    });
});

describe("AC115, AC116, AC117: Isi dari Siklus", () => {
    it("Minggu ini saja fills the screen cells locally and sends nothing to the server", async () => {
        const props = renderPanel("CYCLE");
        fireEvent.click(screen.getByRole("option", { name: "Tim IT" }));

        fireEvent.click(screen.getByRole("button", { name: "Isi Jadwal" }));

        await waitFor(() => expect(props.onLocalFill).toHaveBeenCalledTimes(1));
        const cells = props.onLocalFill.mock.calls[0]?.[0] as Map<string, unknown>;
        expect(cells.get(cellKey(ANA, "2027-03-08"))).toEqual([{ kind: "MODE", mode: "WFO", areaId: null }]);
        expect(cells.get(cellKey(ANA, "2027-03-09"))).toEqual([]);
        expect(props.onClose).toHaveBeenCalled();
        expect(mocks.preview).not.toHaveBeenCalled();
        expect(mocks.fill).not.toHaveBeenCalled();
    });

    it("Minggu ini saja still works while edits are unsaved, because it is a local edit", () => {
        renderPanel("CYCLE", { dirty: true });
        fireEvent.click(screen.getByRole("option", { name: "Tim IT" }));

        expect((screen.getByRole("button", { name: "Isi Jadwal" }) as HTMLButtonElement).disabled).toBe(false);
    });

    it("Sampai tanggal is disabled while edits are unsaved and uses the server preview otherwise", async () => {
        const first = renderPanel("CYCLE", { dirty: true });
        fireEvent.click(screen.getByRole("option", { name: "Tim IT" }));
        fireEvent.click(screen.getByRole("radio", { name: "Sampai tanggal" }));
        fireEvent.change(screen.getByLabelText("Sampai tanggal"), { target: { value: "2027-04-04" } });
        expect((screen.getByRole("button", { name: "Lihat Pratinjau" }) as HTMLButtonElement).disabled).toBe(true);
        expect(first.onLocalFill).not.toHaveBeenCalled();
        cleanup();

        renderPanel("CYCLE");
        fireEvent.click(screen.getByRole("option", { name: "Tim IT" }));
        fireEvent.click(screen.getByRole("radio", { name: "Sampai tanggal" }));
        fireEvent.change(screen.getByLabelText("Sampai tanggal"), { target: { value: "2027-04-04" } });
        fireEvent.click(screen.getByRole("button", { name: "Lihat Pratinjau" }));

        await waitFor(() => expect(mocks.preview.mock.calls[0]?.[0]).toMatchObject({ cycle_id: CYCLE, until_date: "2027-04-04", dry_run: true }));
        expect("employee_ids" in mocks.preview.mock.calls[0]![0]).toBe(false);
    });

    it("BR60: Minggu ini saja changes only the rows in view", async () => {
        const b = board();
        const onLocalFill = vi.fn();
        const inView = employeesOf(b).filter((employee) => employee.id === BUDI);
        render(<RosterFillPanel mode="CYCLE" board={b} locationId={LOCATION} employees={inView} dates={DATES} dirty={false} onClose={vi.fn()} onLocalFill={onLocalFill} onDone={vi.fn()} />);
        fireEvent.click(screen.getByRole("option", { name: "Tim IT" }));
        fireEvent.click(screen.getByRole("button", { name: "Isi Jadwal" }));

        await waitFor(() => expect(onLocalFill).toHaveBeenCalledTimes(1));
        const cells = onLocalFill.mock.calls[0]?.[0] as Map<string, unknown>;
        // Ana is a member of the Siklus but her row is not in view, so her cells stay as they are.
        expect([...cells.keys()].some((key) => key.startsWith(ANA))).toBe(false);
    });

    it("a mode cell skips the SHIFT row of Budi when the Siklus holds him", async () => {
        const props = renderPanel("CYCLE");
        fireEvent.click(screen.getByRole("option", { name: "Tim IT" }));
        fireEvent.click(screen.getByRole("button", { name: "Isi Jadwal" }));

        await waitFor(() => expect(props.onLocalFill).toHaveBeenCalled());
        expect((props.onLocalFill.mock.calls[0]?.[0] as Map<string, unknown>).has(cellKey(BUDI, "2027-03-08"))).toBe(false);
    });
});

describe("AC119: Salin dari Minggu Lain", () => {
    const open = (b: ResponseScheduleBoardDTO, dirty = false, scope?: string[]) => {
        const onDone = vi.fn();
        const onOpenChange = vi.fn();
        render(<RosterCopyDialog open onOpenChange={onOpenChange} board={b} locationId={LOCATION} dirty={dirty} scopeEmployeeIds={scope} onDone={onDone} />);
        return { onDone, onOpenChange };
    };

    it("defaults to the previous week and copies into the saved Konsep with its row version", async () => {
        const { onDone } = open(board());
        expect((screen.getByLabelText("Minggu sumber") as HTMLInputElement).value).toBe("2027-03-01");

        fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Salin" }));

        await waitFor(() => expect(mocks.copy).toHaveBeenCalledWith({ id: "roster-1", body: { row_version: 3, source_period_start: "2027-03-01" } }));
        await waitFor(() => expect(onDone).toHaveBeenCalled());
    });

    it("a board with no roster creates the Konsep with the copy (BR54)", async () => {
        open(board({ id: null, row_version: null, status: null }));
        fireEvent.change(screen.getByLabelText("Minggu sumber"), { target: { value: "2027-02-22" } });

        fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Salin" }));

        await waitFor(() => expect(mocks.copyFirst).toHaveBeenCalledTimes(1));
        expect(mocks.copyFirst.mock.calls[0]?.[0]).toMatchObject({ location_id: LOCATION, period_start: "2027-03-08", copy_previous: true, source_period_start: "2027-02-22" });
        expect(mocks.copy).not.toHaveBeenCalled();
    });

    it("with a filter, the copy replaces only the rows in view and sends their versions (BR60)", async () => {
        open(board(), false, [ANA]);

        fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Salin" }));

        await waitFor(() => expect(mocks.copy.mock.calls[0]?.[0].body).toMatchObject({ scope_employee_ids: [ANA], scope_versions: [{ employee_id: ANA, version: "va" }] }));
    });

    it("asks to save or discard first when edits are unsaved", () => {
        open(board(), true);

        expect(screen.getByText(/Simpan atau buang perubahan dulu/)).toBeTruthy();
        expect((within(screen.getByRole("dialog")).getByRole("button", { name: "Salin" }) as HTMLButtonElement).disabled).toBe(true);
    });
});
