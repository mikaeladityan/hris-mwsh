/** @vitest-environment jsdom */
// AC8, AC12, AC13, AC30, BR9, BR13 (permohonan ui.md → Create): the real form, schema, and submit flow; fakes only for the data
// and write hooks, the router, and the page title. Radix selects need a layout engine, so the form starts from a resubmit
// (type and dates filled) and the test changes the text fields only.
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import type { ResponsePermohonanFormOptionsDTO, ResponsePermohonanPreviewDTO, ResponsePermohonanRequestDTO } from "@/lib/contract-types";

const mocks = vi.hoisted(() => ({
    create: {
        submit: vi.fn(),
        resend: vi.fn(),
        settle: vi.fn(() => true),
        periksaData: vi.fn(),
        uncertain: false,
        lockedByOther: false,
        isSaving: false,
    },
    navigate: vi.fn(),
    options: { data: undefined as unknown, isLoading: false, isError: false, refetch: vi.fn() },
    preview: { data: undefined as unknown, error: null as unknown, isError: false, isFetching: false },
    optionsCalls: [] as unknown[],
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, children }: { to: string; children: ReactNode }) => createElement("a", { href: to }, children),
    useNavigate: () => mocks.navigate,
    useBlocker: () => ({ status: "idle" }),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/permohonan/use.permohonan", () => ({
    usePermohonanCreateSlot: () => ({}),
    useFormPermohonanCreate: () => mocks.create,
    useMyPermohonanFormOptions: (params: unknown) => {
        mocks.optionsCalls.push(params);
        return mocks.options;
    },
    useMyPermohonanPreview: () => mocks.preview,
}));

import { PermohonanCreateForm } from "@/features/permohonan/components/permohonan-create-form";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};

const TYPE_ID = "11111111-1111-4111-8111-111111111111";
const PREVIOUS_ID = "22222222-2222-4222-8222-222222222222";
const OPTIONS: ResponsePermohonanFormOptionsDTO = {
    types: [
        {
            id: TYPE_ID,
            code: "cuti_tahunan",
            name: "Cuti Tahunan",
            deducts: "ANNUAL",
            paid: true,
            document_rule: "NEVER",
            allows_half_day: true,
            backdate_limit_work_days: 3,
            max_days_per_request: 14,
            attachment_from_day: null,
        },
    ],
    attendance_kinds: [],
    day_change_allowed: true,
    time_zone: "Asia/Jakarta",
};
const PREVIEW = (over: Partial<ResponsePermohonanPreviewDTO> = {}): ResponsePermohonanPreviewDTO => ({
    units: 6,
    available_units: 36,
    hold_ok: true,
    attachment_required: false,
    attachment_allowed: false,
    ...over,
});
const REJECTED = {
    id: PREVIOUS_ID,
    kind: "TIME_OFF",
    reason: "Keperluan keluarga",
    time_off: { leave_type_id: TYPE_ID, type_name: "Cuti Tahunan", deducts: "ANNUAL", start_date: "2027-01-11", end_date: "2027-01-13", day_part: "FULL", units: 6 },
    day_change: null,
    attendance: null,
    cancellation: null,
} as unknown as ResponsePermohonanRequestDTO;

const REJECTED_ATTENDANCE = {
    id: PREVIOUS_ID,
    kind: "ATTENDANCE",
    reason: "Lupa absen",
    time_off: null,
    day_change: null,
    attendance: { work_date: "2027-01-05", occurrence_no: 1, attendance_kind: "FORGOT_CLOCK_IN", proposed_in: "2027-01-05T01:30:00.000Z", proposed_out: null },
    cancellation: null,
} as unknown as ResponsePermohonanRequestDTO;

const renderForm = (previous?: ResponsePermohonanRequestDTO) =>
    render(
        <JotaiProvider store={createStore()}>
            <PermohonanCreateForm previousRequest={previous ?? null} />
        </JotaiProvider>,
    );
const pdf = () => new File([new Uint8Array(10)], "surat.pdf", { type: "application/pdf" });
const pickFile = (file: File) => fireEvent.change(screen.getByLabelText("Pilih lampiran"), { target: { files: [file] } });

beforeEach(() => {
    mocks.create.submit.mockResolvedValue({ sent: true, response: REJECTED });
    Object.assign(mocks.create, { uncertain: false, lockedByOther: false, isSaving: false });
    mocks.optionsCalls.length = 0;
    Object.assign(mocks.options, { data: OPTIONS, isLoading: false, isError: false, isPlaceholderData: false });
    Object.assign(mocks.preview, { data: PREVIEW(), error: null, isError: false, isFetching: false });
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("PermohonanCreateForm", () => {
    it("shows the balance hint from the server count and never counts days itself (BR16)", () => {
        // The range spans 11 to 13 January (three days) and the resubmitted request holds six units. Only the preview says four units.
        mocks.preview.data = PREVIEW({ units: 4 });
        renderForm(REJECTED);
        expect(screen.getByText("Sisa saldo 18 hari. Pengajuan ini memakai 2 hari.")).toBeTruthy();
    });

    it("hides the file field when the preview asks for no file and allows none (AC30)", () => {
        renderForm(REJECTED);
        expect(screen.queryByLabelText("Pilih lampiran")).toBeNull();
    });

    it("shows an optional, labeled file field when the type has a document rule (AC30)", async () => {
        mocks.preview.data = PREVIEW({ attachment_allowed: true });
        renderForm(REJECTED);
        expect(screen.getByText(/Lampiran \(opsional\)/)).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));
        await waitFor(() => expect(mocks.create.submit).toHaveBeenCalledTimes(1));
        expect(mocks.create.submit.mock.calls[0][0]).not.toHaveProperty("files");
    });

    it("needs a file when the preview says `attachment_required` and sends nothing without one (AC13)", async () => {
        mocks.preview.data = PREVIEW({ attachment_required: true });
        renderForm(REJECTED);
        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));
        expect(await screen.findByText("Lampiran wajib untuk permohonan ini.")).toBeTruthy();
        expect(mocks.create.submit).not.toHaveBeenCalled();
    });

    it("waits for the preview of the values on screen before a new request, so a chosen file is not dropped (tofe-r1-s23-F1)", () => {
        Object.assign(mocks.preview, { data: undefined, isFetching: true });
        renderForm(REJECTED);
        expect((screen.getByRole("button", { name: "Ajukan" }) as HTMLButtonElement).disabled).toBe(true);
    });

    it("keeps `Kirim Ulang` open after a lost answer even when the next preview finds a clash, and the click resends (tofe-r1-s23-F2, tofe-r2-r2-s18-F2)", async () => {
        mocks.create.uncertain = true;
        mocks.create.resend.mockResolvedValue({ sent: true, response: {} });
        Object.assign(mocks.preview, { data: undefined, isError: true, error: new ApiClientError(422, "bentrok", { code: "OVERLAP" }) });
        renderForm(REJECTED);
        const resend = screen.getByRole("button", { name: "Kirim Ulang" }) as HTMLButtonElement;
        expect(resend.disabled).toBe(false);
        fireEvent.click(resend);
        await waitFor(() => expect(mocks.create.resend).toHaveBeenCalledTimes(1));
        expect(mocks.create.submit).not.toHaveBeenCalled();
    });

    it("sends the chosen file with the command once the required file is there (AC13)", async () => {
        mocks.preview.data = PREVIEW({ attachment_required: true });
        renderForm(REJECTED);
        const file = pdf();
        pickFile(file);
        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));
        await waitFor(() => expect(mocks.create.submit).toHaveBeenCalledTimes(1));
        expect(mocks.create.submit.mock.calls[0][0]).toMatchObject({ kind: "TIME_OFF", leave_type_id: TYPE_ID, files: [file] });
    });

    it("refuses a file of another type at the file field", async () => {
        mocks.preview.data = PREVIEW({ attachment_allowed: true });
        renderForm(REJECTED);
        pickFile(new File([new Uint8Array(4)], "a.gif", { type: "image/gif" }));
        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));
        expect(await screen.findByText("Lampiran harus berupa JPG, PNG, atau PDF")).toBeTruthy();
        expect(mocks.create.submit).not.toHaveBeenCalled();
    });

    it("shows the backdate message at the start date and blocks `Ajukan` (AC12)", () => {
        Object.assign(mocks.preview, { data: undefined, isError: true, error: new ApiClientError(422, "melewati batas", { code: "BACKDATE_LIMIT" }) });
        renderForm(REJECTED);
        expect(screen.getByText("Tanggal mulai melewati batas. Hubungi HR untuk membuat permohonan ini.")).toBeTruthy();
        expect((screen.getByRole("button", { name: "Ajukan" }) as HTMLButtonElement).disabled).toBe(true);
    });

    it("shows no action of HR on behalf on the employee page (BR11)", () => {
        renderForm(REJECTED);
        expect(screen.queryByText(/Buat untuk Karyawan/)).toBeNull();
    });

    it("sends `previous_request_id` for a resubmit and leaves the page after the save (AC8, BR9)", async () => {
        renderForm(REJECTED);
        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));
        await waitFor(() => expect(mocks.create.submit).toHaveBeenCalledTimes(1));
        expect(mocks.create.submit.mock.calls[0][0]).toMatchObject({ previous_request_id: PREVIOUS_ID });
        await waitFor(() => expect(mocks.navigate).toHaveBeenCalled());
    });

    it("fills an attendance resubmit with local times and sends instants of the work zone (BR9, BR10)", async () => {
        Object.assign(mocks.options, { data: { ...OPTIONS, attendance_kinds: ["FORGOT_CLOCK_IN", "FORGOT_CLOCK_OUT"] } });
        renderForm(REJECTED_ATTENDANCE);
        expect((screen.getByLabelText(/Jam Masuk/) as HTMLInputElement).value).toBe("08:30");
        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));
        await waitFor(() => expect(mocks.create.submit).toHaveBeenCalledTimes(1));
        expect(mocks.create.submit.mock.calls[0][0]).toMatchObject({
            kind: "ATTENDANCE",
            work_date: "2027-01-05",
            attendance_kind: "FORGOT_CLOCK_IN",
            proposed_in: "2027-01-05T01:30:00.000Z",
            previous_request_id: PREVIOUS_ID,
        });
        expect(mocks.create.submit.mock.calls[0][0]).not.toHaveProperty("proposed_out");
    });

    it("asks the form options for the zone of the work date of an attendance fix, and for no date for another kind (A2)", () => {
        renderForm(REJECTED);
        expect(mocks.optionsCalls.at(-1)).toEqual({});
        cleanup();
        mocks.optionsCalls.length = 0;
        Object.assign(mocks.options, { data: { ...OPTIONS, attendance_kinds: ["FORGOT_CLOCK_IN"] } });
        renderForm(REJECTED_ATTENDANCE);
        expect(mocks.optionsCalls.at(-1)).toEqual({ work_date: "2027-01-05" });
    });

    it("uses the zone of the form options, not the zone of the attendance page (A2)", async () => {
        Object.assign(mocks.options, { data: { ...OPTIONS, attendance_kinds: ["FORGOT_CLOCK_IN"], time_zone: "Asia/Makassar" } });
        renderForm(REJECTED_ATTENDANCE);
        expect(screen.getByText("Jam mengikuti zona waktu lokasi kerja (Asia/Makassar).")).toBeTruthy();
        expect((screen.getByLabelText(/Jam Masuk/) as HTMLInputElement).value).toBe("09:30");
        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));
        await waitFor(() => expect(mocks.create.submit).toHaveBeenCalledTimes(1));
        expect(mocks.create.submit.mock.calls[0][0]).toMatchObject({ proposed_in: "2027-01-05T01:30:00.000Z" });
    });

    it("blocks an attendance time while the zone of the chosen date still loads and says why", async () => {
        Object.assign(mocks.options, { data: { ...OPTIONS, attendance_kinds: ["FORGOT_CLOCK_IN"] }, isPlaceholderData: true });
        const view = renderForm(REJECTED_ATTENDANCE);
        expect(screen.getByText(/Zona waktu lokasi kerja pada tanggal ini sedang dimuat/)).toBeTruthy();
        fireEvent.change(screen.getByLabelText(/Jam Masuk/), { target: { value: "08:30" } });
        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));
        // The validation answers at the time field: a send cannot pass later (tofe-r1-s52-F1).
        expect(await screen.findByText("Zona waktu lokasi kerja belum diketahui")).toBeTruthy();
        expect(mocks.create.submit).not.toHaveBeenCalled();
        // The zone of the date arrives: the same click sends the time as an instant of that zone.
        Object.assign(mocks.options, { isPlaceholderData: false });
        view.rerender(
            <JotaiProvider store={createStore()}>
                <PermohonanCreateForm previousRequest={REJECTED_ATTENDANCE} />
            </JotaiProvider>,
        );
        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));
        await waitFor(() => expect(mocks.create.submit).toHaveBeenCalledTimes(1));
        expect(mocks.create.submit.mock.calls[0][0]).toMatchObject({ proposed_in: "2027-01-05T01:30:00.000Z" });
    });

    it("locks the form after a lost answer, and `Kirim Ulang` resends the stored attempt without a new request (DS-M07, tofe-r1-s52-F2)", async () => {
        mocks.create.uncertain = true;
        mocks.create.resend.mockResolvedValue({ sent: true, response: REJECTED });
        renderForm(REJECTED);
        expect(screen.getByLabelText(/Alasan/).matches(":disabled")).toBe(true);
        fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));
        await waitFor(() => expect(mocks.create.resend).toHaveBeenCalledTimes(1));
        expect(mocks.create.submit).not.toHaveBeenCalled();
    });
});
