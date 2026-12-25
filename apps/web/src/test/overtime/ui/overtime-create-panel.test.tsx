/** @vitest-environment jsdom */
// AC1, AC2, AC4, BR1, BR11 (overtime ui.md → Create as a side panel): the real panel, schema, and submit flow; fakes only for the
// data and write hooks, the calendar, and the router blocker. The form holds clock times of the work location; the preview
// and the create call send the same UTC window and no `work_date`.
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseOvertimePreviewDTO } from "@/lib/contract-types";

const mocks = vi.hoisted(() => ({
    create: { submit: vi.fn(), resend: vi.fn(), settle: vi.fn(() => true), periksaData: vi.fn(), uncertain: false, lockedByOther: false, isSaving: false },
    preview: { data: undefined as unknown, error: null as unknown, isError: false, isFetching: false, refetch: vi.fn() },
    previewCalls: [] as unknown[],
    lookupCalls: [] as unknown[],
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useBlocker: () => ({ status: "idle" }),
}));
vi.mock("@/components/ui/calendar", () => ({
    Calendar: ({ onSelect }: { onSelect?: (value: Date) => void }) => (
        <>
            <button type="button" onClick={() => onSelect?.(new Date(2027, 2, 8))}>
                Pilih 8 Maret 2027
            </button>
            <button type="button" onClick={() => onSelect?.(new Date(2027, 2, 9))}>
                Pilih 9 Maret 2027
            </button>
        </>
    ),
}));
vi.mock("@/features/overtime/use.overtime", () => ({
    useFormOvertimeOrderCreate: () => mocks.create,
    useOvertimeOrderCreateSlot: () => ({}),
    useOvertimeEmployeeLookup: (params: unknown) => {
        mocks.lookupCalls.push(params);
        return params
            ? { data: { items: [{ id: "11111111-1111-4111-8111-111111111111", employee_number: "EMP-0001", name: "Budi Santoso", time_zone: "Asia/Jakarta" }] }, isLoading: false }
            : { data: undefined, isLoading: false };
    },
    useOvertimeOrderPreview: (body: unknown) => {
        mocks.previewCalls.push(body);
        return mocks.preview;
    },
}));

import { OvertimeCreatePanel } from "@/features/overtime/components/overtime-create-panel";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

const EMPLOYEE_ID = "11111111-1111-4111-8111-111111111111";
const PREVIEW = (over: Partial<ResponseOvertimePreviewDTO> = {}): ResponseOvertimePreviewDTO => ({
    work_date: "2027-03-08",
    day_type: "WORKDAY",
    window_minutes: 120,
    time_zone: "Asia/Jakarta",
    day_minutes_used: 60,
    day_minutes_max: 240,
    week_minutes_used: 600,
    week_minutes_max: 1080,
    ...over,
});

const renderPanel = (onClose = vi.fn()) => {
    render(
        <JotaiProvider store={createStore()}>
            <OvertimeCreatePanel slot={{} as never} open onClose={onClose} />
        </JotaiProvider>,
    );
    return onClose;
};

/** Picks 8 March 2027 as the start date. */
function pickStartDate() {
    fireEvent.click(screen.getByLabelText("Tanggal Mulai"));
    fireEvent.click(screen.getByRole("button", { name: "Pilih 8 Maret 2027" }));
}
async function pickEmployee() {
    fireEvent.click(screen.getByRole("combobox", { name: /Karyawan/ }));
    fireEvent.click(await screen.findByText("EMP-0001 · Budi Santoso"));
}
/** Fills the window 18.00 to 20.00 on 8 March 2027 for Budi, and a reason. */
async function fillOrder() {
    pickStartDate();
    await pickEmployee();
    fireEvent.change(screen.getByLabelText(/Jam Mulai/), { target: { value: "18:00" } });
    fireEvent.change(screen.getByLabelText(/Jam Selesai/), { target: { value: "20:00" } });
    fireEvent.change(screen.getByLabelText(/^Alasan/), { target: { value: "Menyelesaikan laporan akhir bulan" } });
}

beforeEach(() => {
    mocks.create.submit.mockResolvedValue({ sent: true, response: { id: "33333333-3333-4333-8333-333333333333" } });
    Object.assign(mocks.create, { uncertain: false, lockedByOther: false, isSaving: false });
    Object.assign(mocks.preview, { data: undefined, error: null, isError: false, isFetching: false });
    mocks.previewCalls.length = 0;
    mocks.lookupCalls.length = 0;
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("OvertimeCreatePanelUtc", () => {
    it("asks for the start date first: the employee select waits and no lookup runs without a date (BR15)", () => {
        renderPanel();
        expect(screen.getByRole("combobox", { name: /Karyawan/ }).hasAttribute("disabled")).toBe(true);
        expect(mocks.lookupCalls.every((call) => call === undefined)).toBe(true);
    });

    it("asks the lookup for the direct reports of the chosen start date", () => {
        renderPanel();
        pickStartDate();
        expect(mocks.lookupCalls).toContainEqual({ work_date: "2027-03-08" });
    });

    it("sends the preview and the create call the same UTC window of the work location zone, with no work_date and no key", async () => {
        mocks.preview.data = PREVIEW();
        renderPanel();
        await fillOrder();
        // 18.00 to 20.00 WIB is 11.00 to 13.00 UTC.
        const window = { window_start: "2027-03-08T11:00:00.000Z", window_end: "2027-03-08T13:00:00.000Z" };
        expect(mocks.previewCalls.at(-1)).toEqual({ employee_id: EMPLOYEE_ID, ...window });
        fireEvent.click(screen.getByRole("button", { name: "Buat Perintah" }));
        await waitFor(() => expect(mocks.create.submit).toHaveBeenCalledTimes(1));
        expect(mocks.create.submit).toHaveBeenCalledWith({
            employee_id: EMPLOYEE_ID,
            ...window,
            reason: "Menyelesaikan laporan akhir bulan",
            compensation: "PAY",
        });
    });

    it("closes the panel after the save", async () => {
        mocks.preview.data = PREVIEW();
        const onClose = renderPanel();
        await fillOrder();
        fireEvent.click(screen.getByRole("button", { name: "Buat Perintah" }));
        await waitFor(() => expect(onClose).toHaveBeenCalled());
    });

    it("refuses to send an end that is not after the start, and sends nothing", async () => {
        renderPanel();
        await fillOrder();
        fireEvent.change(screen.getByLabelText(/Jam Selesai/), { target: { value: "17:00" } });
        fireEvent.click(screen.getByRole("button", { name: "Buat Perintah" }));
        expect(await screen.findByText("Waktu selesai harus setelah waktu mulai")).toBeTruthy();
        expect(mocks.create.submit).not.toHaveBeenCalled();
    });

    it("shows the required-field messages when the form is empty", async () => {
        renderPanel();
        fireEvent.click(screen.getByRole("button", { name: "Buat Perintah" }));
        expect(await screen.findByText("Karyawan wajib dipilih")).toBeTruthy();
        // Both the start date and the end date are empty.
        expect(screen.getAllByText("Tanggal wajib diisi", { selector: "p" })).toHaveLength(2);
        expect(mocks.create.submit).not.toHaveBeenCalled();
    });
});

describe("OvertimeOrderPreviewLine", () => {
    it("shows the day type, the duration, and the caps of the server preview, and fixes the compensation on a workday (BR1)", async () => {
        mocks.preview.data = PREVIEW();
        renderPanel();
        await fillOrder();
        expect(screen.getByTestId("overtime-preview-line").textContent).toBe("Hari Kerja. Durasi 2 jam. Hari ini 3 jam dari 4 jam. Minggu ini 12 jam dari 18 jam.");
        expect(screen.getByText("Hari kerja selalu memakai Uang Lembur.")).toBeTruthy();
        // The radio group sits in a disabled fieldset, so the browser treats the item as disabled.
        expect(screen.getByRole("radio", { name: "Cuti Pengganti" }).matches(":disabled")).toBe(true);
    });

    it("lets the user choose the compensation on a rest day, and sends the choice (BR11)", async () => {
        mocks.preview.data = PREVIEW({ day_type: "WEEKLY_REST", day_minutes_used: null, day_minutes_max: null, week_minutes_used: null, week_minutes_max: null });
        renderPanel();
        await fillOrder();
        expect(screen.getByTestId("overtime-preview-line").textContent).toBe("Hari Istirahat Mingguan. Durasi 2 jam.");
        fireEvent.click(screen.getByRole("radio", { name: "Cuti Pengganti" }));
        fireEvent.click(screen.getByRole("button", { name: "Buat Perintah" }));
        await waitFor(() => expect(mocks.create.submit).toHaveBeenCalledTimes(1));
        expect(mocks.create.submit).toHaveBeenCalledWith(expect.objectContaining({ compensation: "COMP_LEAVE" }));
    });

    it("shows a rule answer of the preview in an Alert and keeps the send off (AC2, AC4)", async () => {
        mocks.preview.isError = true;
        mocks.preview.error = new ApiClientError(422, "Batas lembur harian terlampaui", { code: "OVERTIME_DAILY_LIMIT" });
        renderPanel();
        await fillOrder();
        expect((await screen.findByTestId("overtime-preview-problem")).textContent).toContain("Batas lembur harian terlampaui");
        expect((screen.getByRole("button", { name: "Buat Perintah" }) as HTMLButtonElement).disabled).toBe(true);
    });

    it("keeps the send and the compensation off when the first preview fails, and offers `Coba Lagi` (tofe-r1-s12-F3)", async () => {
        mocks.preview.isError = true;
        mocks.preview.error = new ApiClientError(503, "tidak tersedia", { code: "UNAVAILABLE" });
        renderPanel();
        await fillOrder();
        expect((screen.getByRole("button", { name: "Buat Perintah" }) as HTMLButtonElement).disabled).toBe(true);
        expect(screen.getByRole("radiogroup", { name: "Kompensasi" }).closest("fieldset")?.disabled).toBe(true);
        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
        expect(mocks.preview.refetch).toHaveBeenCalledTimes(1);
    });

    it("lets `Kirim Ulang` send the stored attempt when a later preview answers 422 (tofe-r1-s12-F4)", async () => {
        mocks.create.uncertain = true;
        mocks.preview.isError = true;
        mocks.preview.error = new ApiClientError(422, "Batas lembur harian terlampaui", { code: "OVERTIME_DAILY_LIMIT" });
        renderPanel();
        await fillOrder();
        expect((screen.getByRole("button", { name: "Kirim Ulang" }) as HTMLButtonElement).disabled).toBe(false);
    });
});
