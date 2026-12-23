/** @vitest-environment jsdom */
// T69, AC112, AC113, AC129, AC130, AC132 (screen): the Siklus list and form. The real form, grid, palette, recap, and shared schema;
// fakes for the reads, the write hooks, the router, the permission wrapper, and the Radix pickers.
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ResponseScheduleBoardDTO, ResponseScheduleCycleDTO, ResponseScheduleCycleListItemDTO } from "@/lib/contract-types";
import { shiftOf } from "./pattern.fixtures";

const ANA = "11111111-1111-4111-8111-111111111111";
const BUDI = "22222222-2222-4222-8222-222222222222";
const LOCATION = "33333333-3333-4333-8333-333333333333";
const COMPANY = "44444444-4444-4444-8444-444444444444";
const CYCLE = "55555555-5555-4555-8555-555555555555";

const mocks = vi.hoisted(() => ({
    navigate: vi.fn(),
    create: vi.fn(),
    replace: vi.fn(),
    setActive: vi.fn(),
    cycle: undefined as unknown,
    cycleState: { isLoading: false, isError: false },
    list: { items: [] as unknown[], isError: false },
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useNavigate: () => mocks.navigate,
    useBlocker: () => ({ status: "idle" }),
    Link: ({ to, params, children }: { to: string; params?: { id: string }; children: ReactNode }) => createElement("a", { href: params ? to.replace("$id", params.id) : to }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/components/auth/can", () => ({ Can: ({ children }: { children: ReactNode }) => children }));
vi.mock("@/features/settings/lookup/use.lookup", () => ({ useLookupLocations: () => ({ data: { pages: [{ items: [{ id: LOCATION, name: "Office 1" }] }] } }) }));
vi.mock("@/features/schedule/use.schedule-cycle", () => ({
    useActionScheduleCycle: () => ({
        create: { mutateAsync: mocks.create, isPending: false },
        replace: { mutateAsync: mocks.replace, isPending: false },
        setActive: { mutate: mocks.setActive, isPending: false },
    }),
}));
vi.mock("@/features/schedule/use.schedule", () => ({
    useScheduleBoard: () => ({ data: boardOf(), isLoading: false }),
    useScheduleCycle: (id: string | undefined) => ({ data: id ? mocks.cycle : undefined, ...mocks.cycleState }),
    useScheduleCycles: () => ({ data: { items: mocks.list.items, total: mocks.list.items.length }, isLoading: false, isFetching: false, isError: mocks.list.isError, refetch: vi.fn() }),
}));

import { CycleForm } from "@/features/schedule/components/cycle-form";
import { CycleList } from "@/features/schedule/components/cycle-list";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
window.HTMLElement.prototype.scrollIntoView ??= () => undefined;

const boardOf = (): ResponseScheduleBoardDTO => ({
    id: null,
    company: { id: COMPANY, name: "PT Maju" },
    location: { id: LOCATION, code: "O1", name: "Office 1", time_zone: "Asia/Jakarta", company_id: COMPANY },
    period_start: "2027-03-01",
    period_end: "2027-03-07",
    status: null,
    row_version: null,
    pattern_version_id: null,
    shifts: [shiftOf({ code: "P", name: "Pagi" })],
    employees: [
        { id: ANA, employee_number: "E001", name: "Ana", division: null, pattern_type: "FIXED", arrangement_rule: null },
        { id: BUDI, employee_number: "E002", name: "Budi", division: null, pattern_type: "FIXED", arrangement_rule: null },
    ],
    employee_versions: {},
    wfa_areas: [],
    entries: [],
    calendar_days: [],
    findings: [],
    warn_reasons: [],
    revisions: [],
});

const cycleOf = (over: Partial<ResponseScheduleCycleDTO> = {}): ResponseScheduleCycleDTO => ({
    id: CYCLE,
    location: { id: LOCATION, code: "O1", name: "Office 1", time_zone: "Asia/Jakarta", company_id: COMPANY },
    name: "Tim IT",
    weeks: 2,
    anchor_date: "2027-03-01",
    active: true,
    row_version: 4,
    members: [
        { id: ANA, employee_number: "E001", name: "Ana" },
        { id: BUDI, employee_number: "E002", name: "Budi" },
    ],
    cells: [
        { employee_id: ANA, day_no: 1, shift_code: null, is_day_off: false, work_mode: "WFO", wfa_area_id: null, wfa_area_name: null },
        { employee_id: ANA, day_no: 8, shift_code: null, is_day_off: true, work_mode: null, wfa_area_id: null, wfa_area_name: null },
    ],
    updated_at: "2027-02-20T03:00:00Z",
    ...over,
});

const chip = (name: string) => screen.getByRole("radio", { name });

beforeEach(() => {
    mocks.cycle = cycleOf();
    mocks.cycleState = { isLoading: false, isError: false };
    mocks.list = { items: [], isError: false };
    mocks.replace.mockResolvedValue({ id: CYCLE });
    mocks.create.mockResolvedValue({ id: CYCLE });
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("AC112, AC130, AC132: the Siklus form", () => {
    it("loads the header, the week tabs, and the recap of the whole Siklus", () => {
        render(<CycleForm id={CYCLE} canWrite />);

        expect((screen.getByLabelText("Nama") as HTMLInputElement).value).toBe("Tim IT");
        expect(screen.getByRole("tab", { name: "Minggu 1" })).toBeTruthy();
        expect(screen.getByRole("tab", { name: "Minggu 2" })).toBeTruthy();
        const recap = within(screen.getByTestId("cycle-recap"));
        expect(within(recap.getByText("Ana").closest("tr") as HTMLElement).getAllByRole("cell").map((cell) => cell.textContent)).toEqual(["Ana", "1", "0", "1"]);
        expect(within(recap.getByText("Budi").closest("tr") as HTMLElement).getAllByRole("cell").map((cell) => cell.textContent)).toEqual(["Budi", "0", "0", "0"]);
    });

    it("paint in the form changes the recap and the save sends the day numbers with the row version (AC130)", async () => {
        render(<CycleForm id={CYCLE} canWrite />);

        fireEvent.click(chip("WFA"));
        fireEvent.click(screen.getByTestId(`cell-${BUDI}-2027-03-03`));

        const budi = within(screen.getByTestId("cycle-recap").querySelectorAll("tr")[2] as HTMLElement);
        expect(budi.getAllByRole("cell").map((cell) => cell.textContent)).toEqual(["Budi", "0", "1", "0"]);

        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        await waitFor(() => expect(mocks.replace).toHaveBeenCalledTimes(1));
        const call = mocks.replace.mock.calls[0]?.[0];
        expect(call.id).toBe(CYCLE);
        expect(call.body.row_version).toBe(4);
        expect(call.body.cells).toEqual(
            expect.arrayContaining([
                expect.objectContaining({ employee_id: ANA, day_no: 1, work_mode: "WFO" }),
                expect.objectContaining({ employee_id: ANA, day_no: 8, is_day_off: true }),
                expect.objectContaining({ employee_id: BUDI, day_no: 3, work_mode: "WFA" }),
            ]),
        );
        await waitFor(() => expect(mocks.navigate).toHaveBeenCalled());
    });

    it("a new Siklus with an empty header shows the problems and sends nothing", async () => {
        render(<CycleForm canWrite />);

        fireEvent.click(screen.getByRole("button", { name: "Tambah Siklus" }));

        expect(await screen.findByText(/Nama: Nama siklus wajib diisi/)).toBeTruthy();
        expect(screen.getByText(/Anggota: Pilih minimal satu anggota/)).toBeTruthy();
        expect(mocks.create).not.toHaveBeenCalled();
    });
});

describe("AC113: Nonaktifkan and Aktifkan", () => {
    it("an active Siklus offers Nonaktifkan, an inactive one offers Aktifkan", () => {
        render(<CycleForm id={CYCLE} canWrite />);
        fireEvent.click(screen.getByRole("button", { name: "Nonaktifkan" }));
        expect(mocks.setActive).toHaveBeenCalledWith({ id: CYCLE, active: false });
        cleanup();

        mocks.cycle = cycleOf({ active: false });
        render(<CycleForm id={CYCLE} canWrite />);
        expect(screen.getByText("Nonaktif")).toBeTruthy();
        expect(screen.getByRole("button", { name: "Aktifkan" })).toBeTruthy();
    });
});

describe("AC113: a missing Siklus and the read-only state", () => {
    it("answers the 404 message", () => {
        mocks.cycle = undefined;
        mocks.cycleState = { isLoading: false, isError: true };
        render(<CycleForm id={CYCLE} canWrite />);

        expect(screen.getByText("Siklus tidak ditemukan.")).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Simpan" })).toBeNull();
    });

    it("a reader sees the grid without the palette", () => {
        render(<CycleForm id={CYCLE} canWrite={false} />);

        expect(screen.queryByRole("group", { name: "Palet jadwal" })).toBeNull();
        expect((screen.getByLabelText("Nama") as HTMLInputElement).closest("fieldset")?.disabled).toBe(true);
    });
});

describe("AC113: the list", () => {
    const item = (over: Partial<ResponseScheduleCycleListItemDTO> = {}): ResponseScheduleCycleListItemDTO => ({
        id: CYCLE,
        location: { id: LOCATION, code: "O1", name: "Office 1", time_zone: "Asia/Jakarta", company_id: COMPANY },
        name: "Tim IT",
        weeks: 4,
        anchor_date: "2027-03-01",
        active: true,
        member_count: 4,
        row_version: 1,
        ...over,
    });

    it("shows the name first with the weeks, the members, and the status, and the primary action Tambah Siklus", () => {
        mocks.list.items = [item()];
        render(<CycleList search={{ page: 1 }} onSearch={vi.fn()} />);

        const table = within(screen.getByRole("table"));
        expect(table.getAllByRole("columnheader")[0]?.textContent).toMatch(/Nama/);
        expect(table.getByRole("link", { name: "Tim IT" }).getAttribute("href")).toBe(`/schedule/cycles/${CYCLE}`);
        expect(table.getByText("Aktif")).toBeTruthy();
        expect(screen.getByRole("link", { name: /Tambah Siklus/ }).getAttribute("href")).toBe("/schedule/cycles/new");
    });

    it("a status choice writes the URL and starts at page 1", () => {
        const onSearch = vi.fn();
        render(<CycleList search={{ page: 2 }} onSearch={onSearch} />);

        fireEvent.click(screen.getByRole("radio", { name: "Nonaktif" }));

        expect(onSearch).toHaveBeenCalledWith({ page: 1, status: "nonaktif" });
    });
});
