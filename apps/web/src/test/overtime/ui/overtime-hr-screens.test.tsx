/** @vitest-environment jsdom */
// AC10, AC11, AC14 to AC17, AC26, AC30 (overtime ui.md → Verification, Holiday work): the real lists, columns, `DataTable`, detail, verify form,
// holiday dialog, `useSubmitFlow`, and `guardWrite`; fakes only for the data and write hooks, the router link, and the page title.
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import { ApiClientError } from "@/lib/api-error";
import { PERMISSIONS } from "@/shared/permissions";
import { errorAtom } from "@/shared/store";

const writeMock = () => ({
    submit: vi.fn(),
    resend: vi.fn(),
    settle: vi.fn(() => true),
    periksaData: vi.fn(),
    uncertain: false,
    lockedByOther: false,
    isSaving: false,
});

const mocks = vi.hoisted(() => ({
    realizations: { data: undefined as unknown, isLoading: false, isFetching: false, isError: false, refetch: vi.fn() },
    realizationCalls: [] as unknown[],
    realization: { data: undefined as unknown, error: null as unknown, isLoading: false, refetch: vi.fn() },
    holiday: { data: undefined as unknown, isLoading: false, isFetching: false, isError: false, refetch: vi.fn() },
    holidayCalls: [] as unknown[],
    verify: {} as Record<string, unknown>,
    decide: {} as Record<string, unknown>,
    slot: {} as Record<string, unknown>,
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, params, children }: { to: string; params?: Record<string, string>; children: ReactNode }) =>
        createElement("a", { href: Object.entries(params ?? {}).reduce((path, [key, value]) => path.replace(`$${key}`, value), to) }, children),
    useNavigate: () => vi.fn(),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/overtime/overtime.functions", () => ({}));
vi.mock("@/features/overtime/use.overtime", () => ({
    useOvertimeRealizationList: (query: unknown) => {
        mocks.realizationCalls.push(query);
        return mocks.realizations;
    },
    useOvertimeRealization: () => mocks.realization,
    useOvertimeVerificationSlot: () => ({}),
    useFormOvertimeVerification: () => mocks.verify,
    useOvertimeHolidayWork: (query: unknown) => {
        mocks.holidayCalls.push(query);
        return mocks.holiday;
    },
    useOvertimeHolidayDecisionSlot: () => mocks.slot,
    useFormOvertimeHolidayDecision: () => mocks.decide,
}));

import { OvertimeHolidayList } from "@/features/overtime/components/overtime-holiday-list";
import { OvertimeRealizationDetail } from "@/features/overtime/components/overtime-realization-detail";
import { OvertimeRealizationList } from "@/features/overtime/components/overtime-realization-list";
import { HOLIDAY_STALE_MESSAGE, VERIFY_CONFLICT_MESSAGE } from "@/features/overtime/overtime-conflict";
import type { TabListSearch } from "@/features/overtime/overtime-tab.search";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};

const ID = "11111111-1111-4111-8111-111111111111";
const REASON = "Istirahat tidak tercatat di mesin";
// 18.00 to 20.00 WITA on 8 March 2027 (UTC+8).
const realizationRow = (over: Record<string, unknown> = {}) => ({
    id: ID,
    order_id: "33333333-3333-4333-8333-333333333333",
    order_reference: "LMB-0001",
    employee_id: "22222222-2222-4222-8222-222222222222",
    employee_name: "Budi Santoso",
    work_date: "2027-03-08",
    time_zone: "Asia/Makassar",
    window_start: "2027-03-08T10:00:00.000Z",
    window_end: "2027-03-08T12:00:00.000Z",
    proposed_minutes: 90,
    verified_minutes: null,
    status: "PROPOSED",
    ...over,
});
const realizationDetail = (over: Record<string, unknown> = {}) => ({
    ...realizationRow(),
    day_type: "WORKDAY",
    compensation: "PAY",
    // Two pairs: the break between them is visible. 09.00 to 12.00 and 13.00 to 19.30 WITA.
    worked_intervals: [
        { in: "2027-03-08T01:00:00.000Z", out: "2027-03-08T04:00:00.000Z" },
        { in: "2027-03-08T05:00:00.000Z", out: "2027-03-08T11:30:00.000Z" },
    ],
    revision_no: 0,
    verifications: [],
    ...over,
});
const holidayRow = (over: Record<string, unknown> = {}) => ({
    id: ID,
    employee_id: "22222222-2222-4222-8222-222222222222",
    employee_number: "EMP-0001",
    employee_name: "Budi Santoso",
    work_date: "2027-03-14",
    source: "ROSTER",
    reference_minutes: 480,
    worked_minutes: 480,
    proposed_units: 2,
    status: "PROPOSED",
    proposal_revision: 3,
    ready: true,
    decision_note: null,
    decided_at: null,
    ...over,
});

let store = createStore();
function renderWith(node: ReactNode, permissions: string[]) {
    store = createStore();
    store.set(currentUserAtom, {
        id: "me",
        email: "me@example.test",
        status: "ACTIVE",
        role: "hr",
        permissions,
        is_system: false,
        profile: { first_name: "Me", last_name: null, photo: null },
    });
    return render(<JotaiProvider store={store}>{node}</JotaiProvider>);
}
const conflict = (code: string) => new ApiClientError(409, "konflik server", { success: false, code, message: "konflik server" });

beforeEach(() => {
    Object.assign(mocks.verify, writeMock());
    Object.assign(mocks.decide, writeMock());
    Object.assign(mocks.realizations, { data: { items: [realizationRow()], total: 1, page: 1, take: 25 }, isLoading: false, isFetching: false, isError: false });
    Object.assign(mocks.realization, { data: realizationDetail(), error: null, isLoading: false });
    Object.assign(mocks.holiday, { data: { items: [holidayRow()], total: 1, page: 1, take: 25 }, isLoading: false, isFetching: false, isError: false });
    mocks.realizationCalls.length = 0;
    mocks.holidayCalls.length = 0;
    mocks.slot = {};
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("OvertimeRealizationList", () => {
    const renderList = (search: TabListSearch = { page: 1 }) => {
        const onSearch = vi.fn();
        renderWith(<OvertimeRealizationList search={search} onSearch={onSearch} />, [PERMISSIONS.overtime.verify]);
        return { onSearch };
    };

    it("shows the order number first, then the employee, date, window in the zone of the employee, the proposed minutes, and the status (AC10)", () => {
        renderList();
        const headers = screen.getAllByRole("columnheader").map((header) => header.textContent);
        expect(headers.slice(0, 6)).toEqual(["Nomor Perintah", "Karyawan", "Tanggal", "Jam Perintah", "Usulan (menit)", "Status"]);
        const cells = within(screen.getAllByRole("row")[1]!).getAllByRole("cell");
        expect(within(cells[0]!).getByRole("link", { name: "LMB-0001" }).getAttribute("href")).toBe(`/lembur/verifikasi/${ID}`);
        expect(cells[3]!.textContent).toBe("18.00-20.00 WITA");
        expect(cells[4]!.textContent).toBe("90");
        expect(cells[5]!.textContent).toBe("Perlu Verifikasi");
    });

    it("asks the server for page, take 25, and the tab; no tab in the URL is pending", () => {
        renderList({ page: 2 });
        expect(mocks.realizationCalls).toContainEqual({ page: 2, take: 25, tab: "pending" });
        cleanup();
        renderList({ page: 1, tab: "done" });
        expect(mocks.realizationCalls).toContainEqual({ page: 1, take: 25, tab: "done" });
    });

    it("changes the tab through the URL and resets the page", () => {
        const { onSearch } = renderList({ page: 3 });
        fireEvent.mouseDown(screen.getByRole("tab", { name: "Selesai" }));
        fireEvent.click(screen.getByRole("tab", { name: "Selesai" }));
        expect(onSearch).toHaveBeenCalledWith({ page: 1, tab: "done" });
    });

    it("shows `Tidak ada lembur yang perlu diverifikasi` for an empty pending list, and no primary action", () => {
        Object.assign(mocks.realizations, { data: { items: [], total: 0, page: 1, take: 25 } });
        renderList();
        expect(screen.getByText("Tidak ada lembur yang perlu diverifikasi")).toBeTruthy();
        expect(screen.queryByRole("button", { name: /Buat|Simpan/ })).toBeNull();
    });

    it("keeps the pager and asks for the last page when the page lies behind the rows (tofe-r1-s17-F1)", () => {
        // 50 rows with 25 per page: the last page is 2, so the pager has two pages and stays (tofe-r2-r2-s17-F2).
        Object.assign(mocks.realizations, { data: { items: [], total: 50, page: 3, take: 25 } });
        const onSearch = vi.fn();
        renderWith(<OvertimeRealizationList search={{ page: 3, tab: "done" }} onSearch={onSearch} />, [PERMISSIONS.overtime.verify]);
        expect(screen.queryByText("Belum ada lembur yang selesai diverifikasi")).toBeNull();
        expect(screen.getByRole("button", { name: "Halaman sebelumnya" })).toBeTruthy();
        expect(onSearch).toHaveBeenCalledWith({ page: 2, tab: "done" });
    });

    it("shows the table error with a retry", () => {
        Object.assign(mocks.realizations, { data: undefined, isError: true });
        renderList();
        fireEvent.click(screen.getByRole("button", { name: /Coba Lagi|Muat Ulang/ }));
        expect(mocks.realizations.refetch).toHaveBeenCalledTimes(1);
    });
});

describe("OvertimeRealizationDetail", () => {
    const renderDetail = (permissions: string[] = [PERMISSIONS.overtime.verify]) => renderWith(<OvertimeRealizationDetail id={ID} />, permissions);

    it("VerifyIntervalsShown: shows every attendance pair in the zone of the employee, so HR sees the break (AC10)", () => {
        renderDetail();
        const pairs = screen.getAllByRole("listitem").filter((item) => item.textContent?.startsWith("Pasangan"));
        expect(pairs).toHaveLength(2);
        expect(pairs[0]!.textContent).toMatch(/Pasangan 1.*Absen Masuk.*09\.00 WITA.*Absen Pulang.*12\.00 WITA/);
        expect(pairs[1]!.textContent).toMatch(/Pasangan 2.*Absen Masuk.*13\.00 WITA.*Absen Pulang.*19\.30 WITA/);
        expect(screen.getByText("1 jam 30 menit")).toBeTruthy();
    });

    it("shows the history of earlier verifications", () => {
        Object.assign(mocks.realization, {
            data: realizationDetail({
                revision_no: 1,
                verified_minutes: 60,
                verifications: [{ revision_no: 1, verified_minutes: 60, reason: REASON, verified_by_name: "Rina HR", created_at: "2027-03-09T03:00:00.000Z" }],
            }),
        });
        renderDetail();
        expect(screen.getByText("Revisi 1: 1 jam")).toBeTruthy();
        expect(screen.getByText(REASON)).toBeTruthy();
    });

    it("hides the form for a holder of overtime:read without overtime:verify", () => {
        renderDetail([PERMISSIONS.overtime.read]);
        expect(screen.queryByRole("button", { name: "Simpan Verifikasi" })).toBeNull();
        expect(screen.getByText("Pasangan 1")).toBeTruthy();
    });

    it("shows `Realisasi lembur tidak ditemukan` for a 404", () => {
        Object.assign(mocks.realization, { data: undefined, error: new ApiClientError(404, "tidak ada", { code: "NOT_FOUND" }) });
        renderDetail();
        expect(screen.getByText("Realisasi lembur tidak ditemukan.")).toBeTruthy();
    });

    it("announces a failed load in an Alert and keeps the retry button (tofe-r1-s17-F3)", () => {
        Object.assign(mocks.realization, { data: undefined, error: new Error("boom") });
        renderDetail();
        expect(within(screen.getByRole("alert")).getByText("Realisasi lembur tidak dapat dimuat. Coba lagi.")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
        expect(mocks.realization.refetch).toHaveBeenCalledTimes(1);
    });

    it("drops the typed values when another realization with the same revision opens (tofe-r1-s17-F2)", () => {
        Object.assign(mocks.realization, { data: realizationDetail({ id: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa" }) });
        const view = renderDetail();
        fireEvent.change(screen.getByLabelText(/Menit Terverifikasi/), { target: { value: "10" } });
        Object.assign(mocks.realization, { data: realizationDetail({ id: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb" }) });
        view.rerender(<JotaiProvider store={store}><OvertimeRealizationDetail id={ID} /></JotaiProvider>);
        expect((screen.getByLabelText(/Menit Terverifikasi/) as HTMLInputElement).value).toBe("90");
    });

    it("VerifyFormRevision_AC26: the first verification at the proposal sends revision 0 and no reason", async () => {
        (mocks.verify.submit as ReturnType<typeof vi.fn>).mockResolvedValue({ sent: true, response: realizationDetail() });
        renderDetail();
        expect((screen.getByLabelText(/Menit Terverifikasi/) as HTMLInputElement).value).toBe("90");
        fireEvent.click(screen.getByRole("button", { name: "Simpan Verifikasi" }));
        await waitFor(() => expect(mocks.verify.submit).toHaveBeenCalledTimes(1));
        expect(mocks.verify.submit).toHaveBeenCalledWith({ id: ID, body: { verified_minutes: 90, expected_revision: 0 } });
    });

    it("VerifyFormRevision_AC26: a lower value needs a reason, and the body carries the loaded revision", async () => {
        (mocks.verify.submit as ReturnType<typeof vi.fn>).mockResolvedValue({ sent: true, response: realizationDetail() });
        Object.assign(mocks.realization, { data: realizationDetail({ revision_no: 2, verified_minutes: 80 }) });
        renderDetail();
        fireEvent.change(screen.getByLabelText(/Menit Terverifikasi/), { target: { value: "60" } });
        fireEvent.click(screen.getByRole("button", { name: "Simpan Verifikasi" }));
        expect(await screen.findByText("Alasan wajib diisi")).toBeTruthy();
        expect(mocks.verify.submit).not.toHaveBeenCalled();
        fireEvent.change(screen.getByLabelText("Alasan"), { target: { value: REASON } });
        fireEvent.click(screen.getByRole("button", { name: "Simpan Verifikasi" }));
        await waitFor(() => expect(mocks.verify.submit).toHaveBeenCalledTimes(1));
        expect(mocks.verify.submit).toHaveBeenCalledWith({ id: ID, body: { verified_minutes: 60, reason: REASON, expected_revision: 2 } });
    });

    it("VerifyFormRevision_AC26: a correction back up to the proposal still needs a reason", async () => {
        Object.assign(mocks.realization, { data: realizationDetail({ revision_no: 1, verified_minutes: 60 }) });
        renderDetail();
        fireEvent.change(screen.getByLabelText(/Menit Terverifikasi/), { target: { value: "90" } });
        fireEvent.click(screen.getByRole("button", { name: "Simpan Verifikasi" }));
        expect(await screen.findByText("Alasan wajib diisi")).toBeTruthy();
        expect(mocks.verify.submit).not.toHaveBeenCalled();
    });

    it("refuses a value above the proposal at the field", async () => {
        renderDetail();
        fireEvent.change(screen.getByLabelText(/Menit Terverifikasi/), { target: { value: "120" } });
        fireEvent.click(screen.getByRole("button", { name: "Simpan Verifikasi" }));
        expect(await screen.findByText(/tidak boleh melebihi usulan/)).toBeTruthy();
        expect(mocks.verify.submit).not.toHaveBeenCalled();
    });

    it("a 409 STALE_VERSION shows the standard text and loads the realization again", async () => {
        (mocks.verify.submit as ReturnType<typeof vi.fn>).mockRejectedValue(conflict("STALE_VERSION"));
        renderDetail();
        fireEvent.click(screen.getByRole("button", { name: "Simpan Verifikasi" }));
        await waitFor(() => expect(mocks.realization.refetch).toHaveBeenCalledTimes(1));
        expect(store.get(errorAtom)).toMatchObject({ message: VERIFY_CONFLICT_MESSAGE });
        expect(mocks.verify.settle).toHaveBeenCalled();
    });

    it("a lost answer shows `Kirim Ulang`, which resends the stored attempt", async () => {
        Object.assign(mocks.verify, { uncertain: true });
        (mocks.verify.resend as ReturnType<typeof vi.fn>).mockResolvedValue({ sent: true, response: realizationDetail() });
        renderDetail();
        fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));
        await waitFor(() => expect(mocks.verify.resend).toHaveBeenCalledTimes(1));
        expect(mocks.verify.submit).not.toHaveBeenCalled();
    });
});

describe("OvertimeHolidayList", () => {
    const renderList = (search: TabListSearch = { page: 1 }, permissions: string[] = [PERMISSIONS.overtime.holidayWorkValidate]) =>
        renderWith(<OvertimeHolidayList search={search} onSearch={vi.fn()} />, permissions);

    it("shows the employee first, the credit as days, and the source (AC14)", () => {
        renderList();
        const headers = screen.getAllByRole("columnheader").map((header) => header.textContent);
        expect(headers.slice(0, 8)).toEqual(["Karyawan", "Tanggal", "Sumber", "Menit Acuan", "Menit Kerja", "Kredit", "Status", "Aksi"]);
        const cells = within(screen.getAllByRole("row")[1]!).getAllByRole("cell");
        expect(cells[0]!.textContent).toContain("Budi Santoso");
        expect(cells[2]!.textContent).toBe("Jadwal");
        expect(cells[5]!.textContent).toBe("1 hari");
        expect(mocks.holidayCalls).toContainEqual({ page: 1, take: 25, tab: "pending" });
    });

    it("shows half and zero days", () => {
        Object.assign(mocks.holiday, { data: { items: [holidayRow({ proposed_units: 1 }), holidayRow({ id: "x2", proposed_units: 0 })], total: 2, page: 1, take: 25 } });
        renderList();
        const credits = screen.getAllByRole("row").slice(1).map((row) => within(row).getAllByRole("cell")[5]!.textContent);
        expect(credits).toEqual(["0,5 hari", "0 hari"]);
    });

    it("shows `Kirim Ulang` on the page while a lost answer waits, even when the row left the tab (tofe-r1-s13-F1)", () => {
        mocks.slot = { attempt: { phase: "uncertain", target: { kind: "overtime-holiday-decision", id: "gone-row" } } };
        Object.assign(mocks.decide, { uncertain: true });
        Object.assign(mocks.holiday, { data: { items: [holidayRow({ status: "APPROVED" })], total: 1, page: 1, take: 25 } });
        renderList({ page: 1, tab: "done" });
        fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));
        expect(mocks.decide.resend).toHaveBeenCalledTimes(1);
    });

    it("keeps the pager and asks for the last page when the page lies behind the rows (tofe-r1-s13-F3)", () => {
        Object.assign(mocks.holiday, { data: { items: [], total: 50, page: 3, take: 25 } });
        const onSearch = vi.fn();
        renderWith(<OvertimeHolidayList search={{ page: 3 }} onSearch={onSearch} />, [PERMISSIONS.overtime.holidayWorkValidate]);
        expect(screen.queryByText("Tidak ada kerja hari libur yang perlu divalidasi")).toBeNull();
        expect(screen.getByRole("button", { name: "Halaman sebelumnya" })).toBeTruthy();
        expect(onSearch).toHaveBeenCalledWith({ page: 2 });
    });

    it("shows the empty text of the pending tab", () => {
        Object.assign(mocks.holiday, { data: { items: [], total: 0, page: 1, take: 25 } });
        renderList();
        expect(screen.getByText("Tidak ada kerja hari libur yang perlu divalidasi")).toBeTruthy();
    });

    it("shows no action for a holder of overtime:read without the validate key, and none for a decided record", () => {
        renderList({ page: 1 }, [PERMISSIONS.overtime.read]);
        expect(screen.queryByRole("button", { name: /Setujui|Tolak/ })).toBeNull();
        cleanup();
        Object.assign(mocks.holiday, { data: { items: [holidayRow({ status: "APPROVED" })], total: 1, page: 1, take: 25 } });
        renderList({ page: 1, tab: "done" });
        expect(screen.queryByRole("button", { name: /Setujui|Tolak/ })).toBeNull();
    });

    it("HolidayDecisionNotReady_AC30: a record that is not ready shows the wait text, and both buttons stay off", () => {
        Object.assign(mocks.holiday, { data: { items: [holidayRow({ ready: false })], total: 1, page: 1, take: 25 } });
        renderList();
        expect(screen.getByText("Menunggu realisasi perintah lain")).toBeTruthy();
        expect((screen.getByRole("button", { name: /^Setujui kerja hari libur/ }) as HTMLButtonElement).disabled).toBe(true);
        expect((screen.getByRole("button", { name: /^Tolak kerja hari libur/ }) as HTMLButtonElement).disabled).toBe(true);
    });

    it("approves with the proposal revision of the row, and an empty note is left out (AC14)", async () => {
        (mocks.decide.submit as ReturnType<typeof vi.fn>).mockResolvedValue({ sent: true, response: holidayRow({ status: "APPROVED" }) });
        renderList();
        fireEvent.click(screen.getByRole("button", { name: /^Setujui kerja hari libur/ }));
        const dialog = await screen.findByRole("dialog", { name: "Setujui Kerja Hari Libur" });
        expect(dialog.textContent).toContain("1 hari");
        fireEvent.click(within(dialog).getByRole("button", { name: "Setujui" }));
        await waitFor(() => expect(mocks.decide.submit).toHaveBeenCalledTimes(1));
        expect(mocks.decide.submit).toHaveBeenCalledWith({ id: ID, body: { decision: "APPROVE", expected_proposal_revision: 3 } });
    });

    it("refuses only with a note of 10 characters", async () => {
        (mocks.decide.submit as ReturnType<typeof vi.fn>).mockResolvedValue({ sent: true, response: holidayRow({ status: "REFUSED" }) });
        renderList();
        fireEvent.click(screen.getByRole("button", { name: /^Tolak kerja hari libur/ }));
        const dialog = await screen.findByRole("dialog", { name: "Tolak Kerja Hari Libur" });
        fireEvent.click(within(dialog).getByRole("button", { name: "Tolak" }));
        expect(await within(dialog).findByText("Catatan wajib diisi saat menolak")).toBeTruthy();
        expect(mocks.decide.submit).not.toHaveBeenCalled();
        // Nine characters stay below the minimum of BR11 (tofe-r1-s48-F1).
        fireEvent.change(within(dialog).getByLabelText(/Catatan/), { target: { value: "123456789" } });
        fireEvent.click(within(dialog).getByRole("button", { name: "Tolak" }));
        expect(await within(dialog).findByText("Catatan minimal 10 karakter")).toBeTruthy();
        expect(mocks.decide.submit).not.toHaveBeenCalled();
        fireEvent.change(within(dialog).getByLabelText(/Catatan/), { target: { value: "1234567890" } });
        fireEvent.click(within(dialog).getByRole("button", { name: "Tolak" }));
        await waitFor(() => expect(mocks.decide.submit).toHaveBeenCalledTimes(1));
        expect(mocks.decide.submit).toHaveBeenCalledWith({ id: ID, body: { decision: "REFUSE", expected_proposal_revision: 3, note: "1234567890" } });
    });

    it("HolidayStaleProposalReload: a 409 STALE_PROPOSAL reloads the list row, and the dialog shows the new units", async () => {
        (mocks.decide.submit as ReturnType<typeof vi.fn>).mockRejectedValue(conflict("STALE_PROPOSAL"));
        const view = renderList();
        fireEvent.click(screen.getByRole("button", { name: /^Setujui kerja hari libur/ }));
        const dialog = await screen.findByRole("dialog", { name: "Setujui Kerja Hari Libur" });
        fireEvent.click(within(dialog).getByRole("button", { name: "Setujui" }));
        await waitFor(() => expect(mocks.holiday.refetch).toHaveBeenCalledTimes(1));
        expect(store.get(errorAtom)).toMatchObject({ message: HOLIDAY_STALE_MESSAGE });
        // The reload brings the new row: 0,5 days and revision 4. The dialog follows it and keeps open.
        Object.assign(mocks.holiday, { data: { items: [holidayRow({ proposed_units: 1, proposal_revision: 4 })], total: 1, page: 1, take: 25 } });
        view.rerender(
            <JotaiProvider store={store}>
                <OvertimeHolidayList search={{ page: 1 }} onSearch={vi.fn()} />
            </JotaiProvider>,
        );
        expect(screen.getByRole("dialog", { name: "Setujui Kerja Hari Libur" }).textContent).toContain("0,5 hari");
    });

    it("HolidayStaleProposalReload: REALIZATION_PENDING reloads the row too, and a not ready row turns the dialog button off", async () => {
        (mocks.decide.submit as ReturnType<typeof vi.fn>).mockRejectedValue(conflict("REALIZATION_PENDING"));
        const view = renderList();
        fireEvent.click(screen.getByRole("button", { name: /^Tolak kerja hari libur/ }));
        const dialog = await screen.findByRole("dialog", { name: "Tolak Kerja Hari Libur" });
        fireEvent.change(within(dialog).getByLabelText(/Catatan/), { target: { value: "Tidak ada bukti kerja" } });
        fireEvent.click(within(dialog).getByRole("button", { name: "Tolak" }));
        await waitFor(() => expect(mocks.holiday.refetch).toHaveBeenCalledTimes(1));
        Object.assign(mocks.holiday, { data: { items: [holidayRow({ ready: false })], total: 1, page: 1, take: 25 } });
        view.rerender(
            <JotaiProvider store={store}>
                <OvertimeHolidayList search={{ page: 1 }} onSearch={vi.fn()} />
            </JotaiProvider>,
        );
        const open = screen.getByRole("dialog", { name: "Tolak Kerja Hari Libur" });
        expect(within(open).getByText("Menunggu realisasi perintah lain")).toBeTruthy();
        expect((within(open).getByRole("button", { name: "Tolak" }) as HTMLButtonElement).disabled).toBe(true);
    });

    it("a 409 CREDIT_FAILED shows `Kredit cuti gagal. Coba lagi.` and does not reload", async () => {
        (mocks.decide.submit as ReturnType<typeof vi.fn>).mockRejectedValue(conflict("CREDIT_FAILED"));
        renderList();
        fireEvent.click(screen.getByRole("button", { name: /^Setujui kerja hari libur/ }));
        const dialog = await screen.findByRole("dialog", { name: "Setujui Kerja Hari Libur" });
        fireEvent.click(within(dialog).getByRole("button", { name: "Setujui" }));
        await waitFor(() => expect(store.get(errorAtom)).toMatchObject({ message: "Kredit cuti gagal. Coba lagi." }));
        expect(mocks.holiday.refetch).not.toHaveBeenCalled();
    });

    it("closes the dialog when the row leaves the list", async () => {
        const view = renderList();
        fireEvent.click(screen.getByRole("button", { name: /^Setujui kerja hari libur/ }));
        await screen.findByRole("dialog", { name: "Setujui Kerja Hari Libur" });
        Object.assign(mocks.holiday, { data: { items: [], total: 0, page: 1, take: 25 } });
        view.rerender(
            <JotaiProvider store={store}>
                <OvertimeHolidayList search={{ page: 1 }} onSearch={vi.fn()} />
            </JotaiProvider>,
        );
        await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    });
});
