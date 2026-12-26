/** @vitest-environment jsdom */
// AC11, BR11 (permohonan ui.md → HR on behalf): the real form, schema, and submit flow; fakes only for the data and write hooks,
// the router, and the page title. The options and the preview are those of the chosen employee, not of the HR account.
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import { ApiClientError } from "@/lib/api-error";
import { PERMISSIONS } from "@/shared/permissions";
import type { ResponsePermohonanFormOptionsDTO, ResponsePermohonanPreviewDTO } from "@/lib/contract-types";

const mocks = vi.hoisted(() => ({
    create: { submit: vi.fn(), resend: vi.fn(), settle: vi.fn(() => true), periksaData: vi.fn(), uncertain: false, lockedByOther: false, isSaving: false },
    navigate: vi.fn(),
    options: { data: undefined as unknown, error: null as unknown, isLoading: false, isError: false, refetch: vi.fn() },
    /** The answer for a request that carries `work_date`, when a test wants another zone for the date. */
    optionsDated: undefined as unknown,
    optionsCalls: [] as unknown[],
    preview: { data: undefined as unknown, error: null as unknown, isError: false, isFetching: false },
    previewCalls: [] as unknown[],
    lookup: { data: undefined as unknown, isLoading: false, isError: false, refetch: vi.fn() },
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, children }: { to: string; children: ReactNode }) => createElement("a", { href: to }, children),
    useNavigate: () => mocks.navigate,
    useBlocker: () => ({ status: "idle" }),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/permohonan/use.permohonan", () => ({
    usePermohonanCreateOnBehalfSlot: () => ({}),
    useFormPermohonanCreateOnBehalf: () => mocks.create,
    usePermohonanEmployeeLookup: () => mocks.lookup,
    usePermohonanFormOptions: (params: unknown) => {
        mocks.optionsCalls.push(params);
        if (params && (params as { work_date?: string }).work_date && mocks.optionsDated) return { ...mocks.options, data: mocks.optionsDated };
        return params ? mocks.options : { data: undefined, error: null, isLoading: false, isError: false, refetch: vi.fn() };
    },
    usePermohonanPreviewOnBehalf: (body: unknown) => {
        mocks.previewCalls.push(body);
        return mocks.preview;
    },
}));

import { PermohonanHrCreate } from "@/features/permohonan/components/permohonan-hr-create";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

const EMPLOYEE_ID = "11111111-1111-4111-8111-111111111111";
const TYPE_ID = "22222222-2222-4222-8222-222222222222";
const OPTIONS = (over: Partial<ResponsePermohonanFormOptionsDTO> = {}): ResponsePermohonanFormOptionsDTO => ({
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
    attendance_kinds: ["FORGOT_CLOCK_IN", "LATE_REASON", "OUT_OF_ZONE_REVIEW"],
    day_change_allowed: true,
    time_zone: "Asia/Jakarta",
    ...over,
});
const PREVIEW = (over: Partial<ResponsePermohonanPreviewDTO> = {}): ResponsePermohonanPreviewDTO => ({
    units: 6,
    available_units: 36,
    hold_ok: true,
    attachment_required: false,
    attachment_allowed: false,
    ...over,
});

const renderForm = (permissions: string[] = [PERMISSIONS.permohonan.createOnbehalf, PERMISSIONS.permohonan.read]) => {
    const store = createStore();
    store.set(currentUserAtom, {
        id: "me",
        email: "me@example.test",
        status: "ACTIVE",
        role: "hr",
        permissions,
        is_system: false,
        profile: { first_name: "Me", last_name: null, photo: null },
    });
    return render(
        <JotaiProvider store={store}>
            <PermohonanHrCreate />
        </JotaiProvider>,
    );
};

/** Opens the searchable employee select and picks the first employee. */
async function pickEmployee() {
    fireEvent.click(screen.getByRole("combobox", { name: /Karyawan/ }));
    fireEvent.click(await screen.findByText("EMP-0001 · Budi Santoso"));
}
async function chooseEmployee() {
    await pickEmployee();
    await screen.findByText("Jenis Permohonan");
}

beforeEach(() => {
    mocks.create.submit.mockResolvedValue({ sent: true, response: { id: "33333333-3333-4333-8333-333333333333" } });
    Object.assign(mocks.create, { uncertain: false, lockedByOther: false, isSaving: false });
    Object.assign(mocks.options, { data: OPTIONS(), error: null, isLoading: false, isError: false });
    // The submit waits for the preview of the values on screen, so the default answer is a good one.
    Object.assign(mocks.preview, { data: PREVIEW(), error: null, isError: false, isFetching: false });
    Object.assign(mocks.lookup, {
        data: { items: [{ id: "11111111-1111-4111-8111-111111111111", employee_number: "EMP-0001", name: "Budi Santoso" }] },
        isLoading: false,
        isError: false,
    });
    mocks.optionsDated = undefined;
    mocks.optionsCalls.length = 0;
    mocks.previewCalls.length = 0;
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("HrCreateOnBehalf", () => {
    it("asks for the employee first: no kind fields and `Buat Permohonan` is off until the employee is chosen", () => {
        renderForm();
        expect(screen.getByText("Karyawan")).toBeTruthy();
        expect(screen.queryByText("Jenis Permohonan")).toBeNull();
        expect((screen.getByRole("button", { name: "Buat Permohonan" }) as HTMLButtonElement).disabled).toBe(true);
        expect(mocks.optionsCalls.every((call) => call === undefined)).toBe(true);
    });

    it("loads the form options of the chosen employee, not of the HR account", async () => {
        renderForm();
        await chooseEmployee();
        expect(mocks.optionsCalls).toContainEqual({ employee_id: EMPLOYEE_ID });
    });

    it("shows the required `Alasan HR` field with a 1,000 character limit after the employee is chosen (BR11)", async () => {
        renderForm();
        await chooseEmployee();
        const reason = screen.getByLabelText(/Alasan HR/) as HTMLTextAreaElement;
        expect(reason.maxLength).toBe(1000);
    });

    it("offers every attendance kind the server lists, and hides the day change kind when the employee has none (BR19)", async () => {
        mocks.options.data = OPTIONS({ day_change_allowed: false });
        renderForm();
        await chooseEmployee();
        expect(screen.getByRole("radio", { name: "Cuti dan Izin" })).toBeTruthy();
        expect(screen.getByRole("radio", { name: "Perbaikan Absensi" })).toBeTruthy();
        expect(screen.queryByRole("radio", { name: "Ubah Hari Kerja" })).toBeNull();
        fireEvent.click(screen.getByRole("radio", { name: "Perbaikan Absensi" }));
        fireEvent.click(await screen.findByRole("combobox", { name: /Jenis Perbaikan/ }));
        expect(await screen.findByText("Alasan terlambat")).toBeTruthy();
        expect(screen.getByText("Lupa absen masuk")).toBeTruthy();
    });

    it("asks the form options for the zone of the chosen work date, and sends the time as an instant of that zone (A2)", async () => {
        // Without a date the zone is Makassar; the zone of the work date is Jakarta. A form that keeps the first zone fails (tofe-r1-s54-F1).
        mocks.options.data = OPTIONS({ time_zone: "Asia/Makassar" });
        mocks.optionsDated = OPTIONS({ time_zone: "Asia/Jakarta" });
        renderForm();
        await chooseEmployee();
        fireEvent.click(screen.getByRole("radio", { name: "Perbaikan Absensi" }));
        fireEvent.click(await screen.findByRole("combobox", { name: /Jenis Perbaikan/ }));
        fireEvent.click(await screen.findByText("Lupa absen masuk"));
        expect(mocks.optionsCalls.at(-1)).toEqual({ employee_id: EMPLOYEE_ID });
        expect(screen.getByText("Jam mengikuti zona waktu lokasi kerja karyawan (Asia/Makassar).")).toBeTruthy();
        fireEvent.click(await screen.findByRole("button", { name: "Tanggal" }));
        fireEvent.click(screen.getAllByRole("gridcell").map((cell) => cell.querySelector("button")).find((button) => button?.textContent === "15")!);
        await waitFor(() => expect(mocks.optionsCalls.at(-1)).toEqual({ employee_id: EMPLOYEE_ID, work_date: expect.stringMatching(/^\d{4}-\d{2}-15$/) }));
        expect(screen.getByText("Jam mengikuti zona waktu lokasi kerja karyawan (Asia/Jakarta).")).toBeTruthy();
        fireEvent.change(screen.getByLabelText(/Jam Masuk/), { target: { value: "08:30" } });
        fireEvent.change(screen.getByLabelText(/Alasan HR/), { target: { value: "Karyawan sakit dan tidak sempat mengajukan." } });
        fireEvent.click(screen.getByRole("button", { name: "Buat Permohonan" }));
        await waitFor(() => expect(mocks.create.submit).toHaveBeenCalledTimes(1));
        expect(mocks.create.submit.mock.calls[0][0]).toMatchObject({
            employee_id: EMPLOYEE_ID,
            kind: "ATTENDANCE",
            attendance_kind: "FORGOT_CLOCK_IN",
            proposed_in: expect.stringMatching(/^\d{4}-\d{2}-15T01:30:00\.000Z$/),
        });
    });

    it("shows the balance hint from the server count and never counts days itself (BR16)", async () => {
        mocks.preview.data = PREVIEW();
        renderForm();
        await chooseEmployee();
        expect(screen.getByText("Sisa saldo 18 hari. Pengajuan ini memakai 3 hari.")).toBeTruthy();
    });

    it("asks the preview for the chosen employee, the leave type, and the start date before it shows the balance (AC11, BR16, tofe-r1-s54-F2)", async () => {
        renderForm();
        await chooseEmployee();
        fireEvent.click(screen.getByRole("combobox", { name: /Jenis Cuti\/Izin/ }));
        fireEvent.click(await screen.findByText("Cuti Tahunan"));
        fireEvent.click(await screen.findByRole("button", { name: "Mulai" }));
        fireEvent.click(screen.getAllByRole("gridcell").map((cell) => cell.querySelector("button")).find((button) => button?.textContent === "15")!);
        await waitFor(() =>
            expect(mocks.previewCalls.at(-1)).toMatchObject({
                employee_id: EMPLOYEE_ID,
                kind: "TIME_OFF",
                leave_type_id: TYPE_ID,
                start_date: expect.stringMatching(/^\d{4}-\d{2}-15$/),
            }),
        );
        // Every body that reached the hook names the employee.
        for (const body of mocks.previewCalls.filter((call) => call !== null)) expect(body).toMatchObject({ employee_id: EMPLOYEE_ID });
        expect(screen.getByText("Sisa saldo 18 hari. Pengajuan ini memakai 3 hari.")).toBeTruthy();
    });

    it("shows the backdate message of the preview at the start date and blocks the submit", async () => {
        Object.assign(mocks.preview, { isError: true, error: new ApiClientError(422, "melewati batas", { code: "BACKDATE_LIMIT" }) });
        renderForm();
        await chooseEmployee();
        expect(screen.getByText("Tanggal mulai melewati batas. Hubungi HR untuk membuat permohonan ini.")).toBeTruthy();
        expect((screen.getByRole("button", { name: "Buat Permohonan" }) as HTMLButtonElement).disabled).toBe(true);
    });

    it("sends nothing and shows the field messages when the kind fields and the reason of HR are empty", async () => {
        renderForm();
        await chooseEmployee();
        fireEvent.click(screen.getByRole("button", { name: "Buat Permohonan" }));
        expect(await screen.findByText("Alasan minimal 10 karakter")).toBeTruthy();
        expect(screen.getAllByText("Wajib diisi").length).toBeGreaterThan(0);
        expect(mocks.create.submit).not.toHaveBeenCalled();
    });

    it("sends nothing for a reason of HR shorter than 10 characters", async () => {
        renderForm();
        await chooseEmployee();
        fireEvent.change(screen.getByLabelText(/Alasan HR/), { target: { value: "pendek" } });
        fireEvent.click(screen.getByRole("button", { name: "Buat Permohonan" }));
        expect(await screen.findByText("Alasan minimal 10 karakter")).toBeTruthy();
        expect(mocks.create.submit).not.toHaveBeenCalled();
    });

    /** A valid day change request for the chosen employee. */
    async function fillDayChange() {
        await chooseEmployee();
        fireEvent.click(screen.getByRole("radio", { name: "Ubah Hari Kerja" }));
        fireEvent.click(await screen.findByRole("button", { name: "Tanggal" }));
        fireEvent.click(screen.getAllByRole("gridcell").map((cell) => cell.querySelector("button")).find((button) => button?.textContent === "15")!);
        fireEvent.click(screen.getByRole("radio", { name: "Libur" }));
        fireEvent.change(screen.getByLabelText(/Alasan HR/), { target: { value: "Karyawan sakit dan tidak sempat mengajukan." } });
    }

    it("sends the employee, the reason of HR, and the fields of the kind, then opens the new request (AC11)", async () => {
        renderForm();
        await fillDayChange();
        fireEvent.click(screen.getByRole("button", { name: "Buat Permohonan" }));
        await waitFor(() => expect(mocks.create.submit).toHaveBeenCalledTimes(1));
        const command = mocks.create.submit.mock.calls[0][0] as Record<string, unknown>;
        expect(command).toMatchObject({
            employee_id: EMPLOYEE_ID,
            on_behalf_reason: "Karyawan sakit dan tidak sempat mengajukan.",
            kind: "DAY_CHANGE",
            change_kind: "DAY_OFF",
        });
        expect(command.work_date).toMatch(/^\d{4}-\d{2}-15$/);
        expect(command).not.toHaveProperty("files");
        await waitFor(() => expect(mocks.navigate).toHaveBeenCalledWith({ to: "/permohonan/$id", params: { id: "33333333-3333-4333-8333-333333333333" } }));
    });

    it("goes home after the create when the account may not read requests, because the detail page needs permohonan:read (tofe-r1-s25-F3)", async () => {
        renderForm([PERMISSIONS.permohonan.createOnbehalf]);
        await fillDayChange();
        fireEvent.click(screen.getByRole("button", { name: "Buat Permohonan" }));
        await waitFor(() => expect(mocks.navigate).toHaveBeenCalledWith({ to: "/" }));
    });

    it("`Batal` leaves for the home page with one navigation when the account may not read requests (tofe-r1-s25-F3, tofe-r2-r2-s19-F2)", () => {
        renderForm([PERMISSIONS.permohonan.createOnbehalf]);
        expect(mocks.navigate).not.toHaveBeenCalled();
        fireEvent.click(screen.getByRole("button", { name: "Batal" }));
        expect(mocks.navigate).toHaveBeenCalledTimes(1);
        expect(mocks.navigate).toHaveBeenCalledWith({ to: "/" });
    });

    it("shows the attachment field when the preview allows it, and sends the files in the command (BR13, tofe-r1-s25-F1)", async () => {
        mocks.preview.data = PREVIEW({ attachment_allowed: true });
        renderForm();
        await fillDayChange();
        const file = new File([new Uint8Array(8)], "surat.pdf", { type: "application/pdf" });
        fireEvent.change(screen.getByLabelText("Pilih lampiran"), { target: { files: [file] } });
        expect(await screen.findByText(/surat\.pdf/)).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Buat Permohonan" }));
        await waitFor(() => expect(mocks.create.submit).toHaveBeenCalledTimes(1));
        expect((mocks.create.submit.mock.calls[0][0] as { files: File[] }).files).toEqual([file]);
    });

    it("blocks the create without a file when the preview says the attachment is required (BR13, tofe-r1-s25-F1)", async () => {
        mocks.preview.data = PREVIEW({ attachment_required: true });
        renderForm();
        await fillDayChange();
        fireEvent.click(screen.getByRole("button", { name: "Buat Permohonan" }));
        expect(await screen.findByText("Lampiran wajib untuk permohonan ini.")).toBeTruthy();
        expect(mocks.create.submit).not.toHaveBeenCalled();
    });

    it("waits for the preview of the values on screen before a new request (tofe-r1-s23-F1 pattern)", async () => {
        Object.assign(mocks.preview, { data: undefined, isFetching: true });
        renderForm();
        await fillDayChange();
        expect((screen.getByRole("button", { name: "Buat Permohonan" }) as HTMLButtonElement).disabled).toBe(true);
    });

    it("keeps `Kirim Ulang` open after a lost answer even when the next preview finds a clash, and the click resends (tofe-r1-s25-F2, tofe-r2-r2-s19-F1)", async () => {
        mocks.create.resend.mockResolvedValue({ sent: true, response: { id: "33333333-3333-4333-8333-333333333333" } });
        renderForm();
        await fillDayChange();
        // The preview got the whole request of the screen.
        expect(mocks.previewCalls.at(-1)).toMatchObject({ employee_id: EMPLOYEE_ID, kind: "DAY_CHANGE", change_kind: "DAY_OFF", work_date: expect.stringMatching(/^\d{4}-\d{2}-15$/) });
        // The answer is lost, and the next preview says `OVERLAP`. A change of the reason renders the form again.
        mocks.create.uncertain = true;
        Object.assign(mocks.preview, { isError: true, error: new ApiClientError(422, "bentrok", { code: "OVERLAP" }) });
        fireEvent.change(screen.getByLabelText(/Alasan HR/), { target: { value: "Karyawan sakit dan tidak sempat mengajukan permohonan." } });
        const resend = (await screen.findByRole("button", { name: "Kirim Ulang" })) as HTMLButtonElement;
        expect(resend.disabled).toBe(false);
        fireEvent.click(resend);
        await waitFor(() => expect(mocks.create.resend).toHaveBeenCalledTimes(1));
        expect(mocks.create.submit).not.toHaveBeenCalled();
    });

    it("shows a failure with `Coba Lagi` when the employee lookup fails, not an empty list (tofe-r1-s25-F4)", () => {
        Object.assign(mocks.lookup, { data: undefined, isError: true });
        renderForm();
        expect(screen.getByText("Daftar karyawan tidak dapat dimuat.")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
        expect(mocks.lookup.refetch).toHaveBeenCalledTimes(1);
    });

    it("shows the 403 of the own account in the form and does not leave the page (BR11)", async () => {
        mocks.create.submit.mockRejectedValue(new ApiClientError(403, "", { code: "FORBIDDEN" }));
        renderForm();
        await fillDayChange();
        fireEvent.click(screen.getByRole("button", { name: "Buat Permohonan" }));
        expect(await screen.findByText("Anda tidak dapat membuat permohonan untuk akun sendiri.")).toBeTruthy();
        expect(mocks.navigate).not.toHaveBeenCalled();
    });

    it("shows the uncertain state with `Kirim Ulang` after a lost answer (DS-M07)", async () => {
        mocks.create.uncertain = true;
        renderForm();
        await chooseEmployee();
        expect(screen.getByRole("button", { name: "Kirim Ulang" })).toBeTruthy();
        expect(screen.getByText("Status penyimpanan belum pasti")).toBeTruthy();
    });

    it("shows the message for an employee out of the company access list (404 of the form options)", async () => {
        Object.assign(mocks.options, { data: undefined, isError: true, error: new ApiClientError(404, "not found") });
        renderForm();
        await pickEmployee();
        await waitFor(() => expect(screen.getByText("Karyawan tidak ditemukan atau di luar akses Anda. Pilih karyawan lain.")).toBeTruthy());
    });
});
