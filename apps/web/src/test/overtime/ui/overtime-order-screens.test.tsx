/** @vitest-environment jsdom */
// AC5, AC18, AC19 (overtime ui.md → Order list, Order detail): the real list, columns, `DataTable`, detail, and cancel action; fakes
// only for the data and write hooks, the create panel, the router link, the row menu, and the page title. The clock is pinned,
// because `Batalkan Perintah` follows the window start.
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import { ApiClientError } from "@/lib/api-error";
import { PERMISSIONS } from "@/shared/permissions";
import { errorAtom } from "@/shared/store";

const mocks = vi.hoisted(() => ({
    list: { data: undefined as unknown, isLoading: false, isFetching: false, isError: false, refetch: vi.fn() },
    listCalls: [] as unknown[],
    detail: { data: undefined as unknown, error: null as unknown, isLoading: false, refetch: vi.fn() },
    cancel: { submit: vi.fn(), resend: vi.fn(), settle: vi.fn(() => true), periksaData: vi.fn(), uncertain: false, lockedByOther: false, isSaving: false },
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, params, children }: { to: string; params?: Record<string, string>; children: ReactNode }) =>
        createElement("a", { href: Object.entries(params ?? {}).reduce((path, [key, value]) => path.replace(`$${key}`, value), to) }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
// The Radix menu needs a layout engine. The double renders every item at once.
vi.mock("@/components/ui/dropdown-menu", () => ({
    DropdownMenu: ({ children }: { children: ReactNode }) => createElement("div", null, children),
    DropdownMenuTrigger: ({ children }: { children: ReactNode }) => createElement("div", null, children),
    DropdownMenuContent: ({ children }: { children: ReactNode }) => createElement("div", null, children),
    DropdownMenuItem: ({ children }: { children: ReactNode }) => createElement("div", null, children),
}));
vi.mock("@/features/overtime/components/overtime-create-panel", () => ({
    OvertimeCreatePanel: ({ open }: { open: boolean }) => (open ? createElement("div", null, "PANEL BUAT") : null),
}));
vi.mock("@/features/overtime/use.overtime", () => ({
    useOvertimeOrderList: (query: unknown) => {
        mocks.listCalls.push(query);
        return mocks.list;
    },
    useOvertimeOrderCreateSlot: () => ({}),
    useOvertimeOrder: () => mocks.detail,
    useOvertimeCancelSlot: () => ({}),
    useActionOvertimeCancel: () => mocks.cancel,
}));

import { OvertimeOrderDetail } from "@/features/overtime/components/overtime-order-detail";
import { OvertimeOrderList } from "@/features/overtime/components/overtime-order-list";
import type { OrderListSearch } from "@/features/overtime/overtime-orders.search";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};

const ID = "11111111-1111-4111-8111-111111111111";
// 18.00 to 20.00 WIB on 8 March 2027.
const row = (over: Record<string, unknown> = {}) => ({
    id: ID,
    reference: "LMB-0001",
    employee_id: "22222222-2222-4222-8222-222222222222",
    employee_number: "EMP-0001",
    employee_name: "Budi Santoso",
    work_date: "2027-03-08",
    time_zone: "Asia/Jakarta",
    window_start: "2027-03-08T11:00:00.000Z",
    window_end: "2027-03-08T13:00:00.000Z",
    window_minutes: 120,
    day_type: "WORKDAY",
    compensation: "PAY",
    status: "PENDING",
    ...over,
});
const detail = (over: Record<string, unknown> = {}) => ({
    ...row(),
    created_by_name: "Siti Aminah",
    reason: "Menyelesaikan laporan akhir bulan",
    current_step_order: 1,
    my_step_order: null,
    steps: [{ step_order: 1, approver_kind: "ATASAN", approver_name: "Siti Aminah", status: "PENDING", decided_at: null, note: null, due_at: null }],
    realization: null,
    accepted_at: null,
    decided_at: null,
    cancelled_at: null,
    created_at: "2027-03-05T02:00:00.000Z",
    row_version: 4,
    can_cancel: true,
    ...over,
});

let store = createStore();
function renderWith(node: ReactNode, permissions: string[]) {
    store = createStore();
    store.set(currentUserAtom, {
        id: "me",
        email: "me@example.test",
        status: "ACTIVE",
        role: "atasan",
        permissions,
        is_system: false,
        profile: { first_name: "Me", last_name: null, photo: null },
    });
    return render(<JotaiProvider store={store}>{node}</JotaiProvider>);
}
function renderList(search: OrderListSearch = { page: 1 }, permissions: string[] = [PERMISSIONS.overtime.orderCreate]) {
    const onSearch = vi.fn();
    renderWith(<OvertimeOrderList search={search} onSearch={onSearch} />, permissions);
    return { onSearch };
}

beforeEach(() => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date("2027-03-07T03:00:00.000Z"));
    Object.assign(mocks.list, { data: { items: [row()], total: 60, page: 1, take: 25 }, isLoading: false, isFetching: false, isError: false });
    Object.assign(mocks.detail, { data: detail(), error: null, isLoading: false });
    Object.assign(mocks.cancel, { uncertain: false, lockedByOther: false, isSaving: false });
    mocks.cancel.submit.mockResolvedValue({ sent: true, response: detail({ status: "CANCELLED" }) });
    mocks.listCalls.length = 0;
});
afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.clearAllMocks();
});

describe("OvertimeOrderList", () => {
    it("shows the order number first, then the employee, date, window in the work location zone, day type, and status (AC19)", () => {
        renderList();
        const headers = screen.getAllByRole("columnheader").map((header) => header.textContent);
        expect(headers.slice(0, 6)).toEqual(["Nomor Perintah", "Karyawan", "Tanggal", "Jam", "Jenis Hari", "Status"]);
        const cells = within(screen.getAllByRole("row")[1]!).getAllByRole("cell");
        expect(within(cells[0]!).getByRole("link", { name: "LMB-0001" }).getAttribute("href")).toBe(`/lembur/perintah/${ID}`);
        expect(cells[1]!.textContent).toBe("Budi Santoso");
        expect(cells[3]!.textContent).toBe("18.00-20.00 WIB");
        expect(cells[4]!.textContent).toBe("Hari Kerja");
        expect(cells[5]!.textContent).toBe("Menunggu");
    });

    it("shows the same instant in the zone of each row: 18.00 WIB and 19.00 WITA (tofe-r1-s49-F1)", () => {
        Object.assign(mocks.list, {
            data: { items: [row(), row({ id: "x2", reference: "LMB-0002", time_zone: "Asia/Makassar" })], total: 2, page: 1, take: 25 },
        });
        renderList();
        const times = screen.getAllByRole("row").slice(1).map((line) => within(line).getAllByRole("cell")[3]!.textContent);
        expect(times).toEqual(["18.00-20.00 WIB", "19.00-21.00 WITA"]);
    });

    it("asks the server for page and take 25 with the filters of the URL", () => {
        renderList({ page: 2, status: "ACTIVE" });
        expect(mocks.listCalls).toContainEqual({ page: 2, take: 25, status: "ACTIVE" });
    });

    it("sends the typed search text to the server and never puts it in the URL (tofe-r1-s16-F1)", () => {
        vi.useFakeTimers();
        const { onSearch } = renderList({ page: 1 });
        fireEvent.change(screen.getByLabelText("Cari karyawan"), { target: { value: "budi" } });
        act(() => void vi.advanceTimersByTime(600));
        expect(mocks.listCalls).toContainEqual({ page: 1, take: 25, search: "budi" });
        for (const call of onSearch.mock.calls) expect(JSON.stringify(call)).not.toContain("budi");
    });

    it("moves to the last page when the open page is behind it, and keeps the pager (tofe-r1-s16-F2)", () => {
        Object.assign(mocks.list, { data: { items: [], total: 25, page: 2, take: 25 } });
        const { onSearch } = renderList({ page: 2, status: "ACTIVE" });
        expect(screen.queryByText("Belum ada perintah lembur")).toBeNull();
        expect(onSearch).toHaveBeenCalledWith({ page: 1, status: "ACTIVE" });
    });

    it("shows the primary action `Buat Perintah` for overtime:order:create only, and opens the panel (AC1)", () => {
        const { unmount } = (() => {
            renderList({ page: 1 }, [PERMISSIONS.overtime.read]);
            return { unmount: cleanup };
        })();
        expect(screen.queryByRole("button", { name: "Buat Perintah" })).toBeNull();
        unmount();
        renderList();
        fireEvent.click(screen.getByRole("button", { name: "Buat Perintah" }));
        expect(screen.getByText("PANEL BUAT")).toBeTruthy();
    });

    it("shows `Belum ada perintah lembur` for an empty list with no filter and no search, without `Reset Filter`", () => {
        Object.assign(mocks.list, { data: { items: [], total: 0, page: 1, take: 25 } });
        renderList();
        expect(screen.getByText("Belum ada perintah lembur")).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Reset Filter" })).toBeNull();
    });

    it("shows `Tidak ada perintah untuk filter ini` with `Reset Filter` when a filter or a search is active", () => {
        Object.assign(mocks.list, { data: { items: [], total: 0, page: 1, take: 25 } });
        const { onSearch } = renderList({ page: 1, status: "ACTIVE" });
        expect(screen.getByText("Tidak ada perintah untuk filter ini")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Reset Filter" }));
        expect(onSearch).toHaveBeenCalledWith({ page: 1 });
    });

    it("shows `Reset Filter` when the search is the only filter, and the reset clears the field and the next request (DS-G06, tofe-r2-r2-s17-F1)", () => {
        vi.useFakeTimers();
        Object.assign(mocks.list, { data: { items: [], total: 0, page: 1, take: 25 } });
        renderList({ page: 1 });
        expect(screen.queryByRole("button", { name: "Reset Filter" })).toBeNull();
        fireEvent.change(screen.getByLabelText("Cari karyawan"), { target: { value: "zzz" } });
        act(() => void vi.advanceTimersByTime(600));
        expect(mocks.listCalls).toContainEqual({ page: 1, take: 25, search: "zzz" });
        expect(screen.getByText("Tidak ada perintah untuk filter ini")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Reset Filter" }));
        act(() => void vi.advanceTimersByTime(600));
        expect((screen.getByLabelText("Cari karyawan") as HTMLInputElement).value).toBe("");
        expect(mocks.listCalls.at(-1)).toEqual({ page: 1, take: 25 });
    });

    it("shows the table error with a retry, and keeps the toolbar", () => {
        Object.assign(mocks.list, { data: undefined, isError: true });
        renderList();
        expect(screen.getByLabelText("Cari karyawan")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: /Coba Lagi|Muat Ulang/ }));
        expect(mocks.list.refetch).toHaveBeenCalledTimes(1);
    });

    it("counts the dialog filters on the button", () => {
        renderList({ page: 1, status: "ACTIVE", day_type: "WORKDAY" });
        expect(screen.getByRole("button", { name: /Filter \(2\)/ })).toBeTruthy();
    });
});

describe("OvertimeOrderDetailLink_AC5", () => {
    const APPROVER = [PERMISSIONS.overtime.orderApprove];

    it("shows `Buka di Antrean Persetujuan` when a step waits for the caller and the caller holds an approve key", () => {
        Object.assign(mocks.detail, { data: detail({ my_step_order: 1 }) });
        renderWith(<OvertimeOrderDetail id={ID} />, APPROVER);
        expect(screen.getByRole("link", { name: "Buka di Antrean Persetujuan" }).getAttribute("href")).toBe(`/permohonan/persetujuan/lembur/${ID}`);
    });

    it("also opens for the HR step key", () => {
        const steps = [
            { step_order: 1, approver_kind: "ATASAN", approver_name: "Siti Aminah", status: "APPROVED", decided_at: "2027-03-06T02:00:00.000Z", note: null, due_at: null },
            { step_order: 2, approver_kind: "HR", approver_name: null, status: "PENDING", decided_at: null, note: null, due_at: null },
        ];
        Object.assign(mocks.detail, { data: detail({ steps, current_step_order: 2, my_step_order: 2 }) });
        renderWith(<OvertimeOrderDetail id={ID} />, [PERMISSIONS.overtime.read, PERMISSIONS.overtime.hrStepApprove]);
        expect(screen.getByRole("link", { name: "Buka di Antrean Persetujuan" })).toBeTruthy();
    });

    it("hides the link when no step waits for the caller, or the caller holds no approve key", () => {
        renderWith(<OvertimeOrderDetail id={ID} />, APPROVER);
        expect(screen.queryByRole("link", { name: "Buka di Antrean Persetujuan" })).toBeNull();
        cleanup();
        Object.assign(mocks.detail, { data: detail({ my_step_order: 1 }) });
        renderWith(<OvertimeOrderDetail id={ID} />, [PERMISSIONS.overtime.read]);
        expect(screen.queryByRole("link", { name: "Buka di Antrean Persetujuan" })).toBeNull();
    });

    it("offers no approve or reject button on the page: the decision is in the queue", () => {
        Object.assign(mocks.detail, { data: detail({ my_step_order: 1 }) });
        renderWith(<OvertimeOrderDetail id={ID} />, APPROVER);
        expect(screen.queryByRole("button", { name: /Setujui|Tolak/ })).toBeNull();
    });
});

describe("OvertimeOrderDetail", () => {
    it("shows the facts in the zone of the work location, the reason, the steps, and the realization (AC5)", () => {
        Object.assign(mocks.detail, { data: detail({ realization: { id: "r1", status: "PROPOSED", proposed_minutes: 90, verified_minutes: null, revision_no: 0 } }) });
        renderWith(<OvertimeOrderDetail id={ID} />, [PERMISSIONS.overtime.read]);
        expect(screen.getByText("LMB-0001")).toBeTruthy();
        expect(screen.getByText("8 Mar 2027, 18.00 sampai 20.00 WIB")).toBeTruthy();
        expect(screen.getByText("EMP-0001 · Budi Santoso")).toBeTruthy();
        expect(screen.getByText("Menyelesaikan laporan akhir bulan")).toBeTruthy();
        expect(screen.getByText("1 jam 30 menit")).toBeTruthy();
        expect(screen.getByText("Belum diverifikasi")).toBeTruthy();
    });

    it("shows the window of a Makassar order in WITA (tofe-r1-s49-F1)", () => {
        Object.assign(mocks.detail, { data: detail({ time_zone: "Asia/Makassar" }) });
        renderWith(<OvertimeOrderDetail id={ID} />, [PERMISSIONS.overtime.read]);
        expect(screen.getByText("8 Mar 2027, 19.00 sampai 21.00 WITA")).toBeTruthy();
    });

    it("shows the approver name and the status of each step inside the `Persetujuan` section (tofe-r1-s49-F3)", () => {
        const steps = [
            { step_order: 1, approver_kind: "ATASAN", approver_name: "Siti Aminah", status: "APPROVED", decided_at: "2027-03-06T02:00:00.000Z", note: null, due_at: null },
            { step_order: 2, approver_kind: "HR", approver_name: "Rina HR", status: "PENDING", decided_at: null, note: null, due_at: null },
        ];
        Object.assign(mocks.detail, { data: detail({ steps, current_step_order: 2 }) });
        renderWith(<OvertimeOrderDetail id={ID} />, [PERMISSIONS.overtime.read]);
        const section = screen.getByRole("heading", { name: "Persetujuan" }).closest("section")!;
        const items = within(section).getAllByRole("listitem");
        expect(items).toHaveLength(2);
        expect(items[0]!.textContent).toContain("Siti Aminah");
        expect(items[0]!.textContent).toContain("Disetujui");
        expect(items[1]!.textContent).toContain("Rina HR");
        expect(items[1]!.textContent).toContain("Menunggu Keputusan");
    });

    it("shows `Batalkan Perintah` only when the server sets `can_cancel` (AC18, S10)", () => {
        const { unmount } = renderWith(<OvertimeOrderDetail id={ID} />, [PERMISSIONS.overtime.read]);
        expect(screen.getByRole("button", { name: "Batalkan Perintah" })).toBeTruthy();
        unmount();
        Object.assign(mocks.detail, { data: detail({ can_cancel: false }) });
        renderWith(<OvertimeOrderDetail id={ID} />, [PERMISSIONS.overtime.orderCreate]);
        expect(screen.queryByRole("button", { name: "Batalkan Perintah" })).toBeNull();
    });

    it("does not recompute `can_cancel` on the client: a started window with `can_cancel` true still shows the button", () => {
        vi.setSystemTime(new Date("2027-03-08T12:00:00.000Z"));
        renderWith(<OvertimeOrderDetail id={ID} />, [PERMISSIONS.overtime.orderCreate]);
        expect(screen.getByRole("button", { name: "Batalkan Perintah" })).toBeTruthy();
    });

    it("cancels after the confirmation and sends the loaded row_version as expected_version (AC18)", async () => {
        renderWith(<OvertimeOrderDetail id={ID} />, [PERMISSIONS.overtime.orderCreate]);
        fireEvent.click(screen.getByRole("button", { name: "Batalkan Perintah" }));
        const dialog = await screen.findByRole("dialog");
        fireEvent.click(within(dialog).getByRole("button", { name: "Batalkan Perintah" }));
        await waitFor(() => expect(mocks.cancel.submit).toHaveBeenCalledTimes(1));
        expect(mocks.cancel.submit).toHaveBeenCalledWith({ id: ID, body: { expected_version: 4 } });
    });

    it("shows the started message and loads the order again on ORDER_STARTED (409)", async () => {
        mocks.cancel.submit.mockRejectedValue(new ApiClientError(409, "x", { code: "ORDER_STARTED" }));
        renderWith(<OvertimeOrderDetail id={ID} />, [PERMISSIONS.overtime.orderCreate]);
        fireEvent.click(screen.getByRole("button", { name: "Batalkan Perintah" }));
        fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Batalkan Perintah" }));
        await waitFor(() => expect(mocks.detail.refetch).toHaveBeenCalledTimes(1));
        expect(store.get(errorAtom)).toMatchObject({ message: "Perintah sudah dimulai dan tidak dapat dibatalkan." });
    });

    it("shows `Kirim Ulang` after a lost answer, and resends the stored attempt (DS-M07)", async () => {
        mocks.cancel.uncertain = true;
        mocks.cancel.resend.mockResolvedValue({ sent: true, response: detail({ status: "CANCELLED" }) });
        renderWith(<OvertimeOrderDetail id={ID} />, [PERMISSIONS.overtime.orderCreate]);
        fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));
        await waitFor(() => expect(mocks.cancel.resend).toHaveBeenCalledTimes(1));
        expect(mocks.cancel.submit).not.toHaveBeenCalled();
    });

    it("shows `Perintah tidak ditemukan` for an order out of scope (404)", () => {
        Object.assign(mocks.detail, { data: undefined, error: new ApiClientError(404, "x") });
        renderWith(<OvertimeOrderDetail id={ID} />, [PERMISSIONS.overtime.read]);
        expect(screen.getByText("Perintah tidak ditemukan.")).toBeTruthy();
    });
});
