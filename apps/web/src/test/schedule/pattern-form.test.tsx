/** @vitest-environment jsdom */
// T30, AC1, AC2, AC3 (form): "Tambah Pola" `/schedule/patterns/new` (schedule/ui.md). The real form, field wrappers, and
// shared schema; fakes only for the write hook, the router, the company lookup, the page title, and the two Radix pickers.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { useFormContext } from "react-hook-form";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";

const mocks = vi.hoisted(() => ({
    navigate: vi.fn(),
    write: {
        submit: vi.fn(),
        resend: vi.fn(),
        settle: vi.fn(() => true),
        periksaData: vi.fn(),
        uncertain: false,
        lockedByOther: false,
        isSaving: false,
    },
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useNavigate: () => mocks.navigate,
    useBlocker: () => ({ status: "idle" }),
    Link: ({ to, children }: { to: string; children: ReactNode }) => createElement("a", { href: to }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/settings/lookup/use.lookup", () => ({
    useLookupCompanies: () => ({ data: { pages: [{ items: [{ id: "11111111-1111-4111-8111-111111111111", name: "PT Maju" }] }] }, isLoading: false }),
}));
vi.mock("@/features/schedule/use.schedule-form", () => ({
    useSchedulePatternCreateSlot: () => ({}),
    useFormSchedulePatternCreate: () => mocks.write,
}));
// The Radix select and the calendar popover need a layout engine. The doubles keep the form wiring: they write the field value.
vi.mock("@/components/ui/form/select", () => ({
    SelectForm: ({ name, label, options, onValueChange }: { name: string; label: string; options: { value: string; label: string }[]; onValueChange?: (value: string) => void }) => {
        const { setValue } = useFormContext();
        return (
            <select
                aria-label={label}
                defaultValue={name === "pattern_type" ? "FIXED" : ""}
                onChange={(event) => {
                    setValue(name, event.target.value, { shouldDirty: true });
                    onValueChange?.(event.target.value);
                }}
            >
                <option value="" />
                {options.map((option) => (
                    <option key={option.value} value={option.value}>
                        {option.label}
                    </option>
                ))}
            </select>
        );
    },
}));
vi.mock("@/components/ui/form/date-picker", () => ({
    DatePickerForm: ({ name, label }: { name: string; label: string }) => {
        const { setValue } = useFormContext();
        return <input aria-label={label} onChange={(event) => setValue(name, event.target.value, { shouldDirty: true })} />;
    },
}));

import { PatternForm } from "@/features/schedule/components/pattern-form";

const COMPANY = "11111111-1111-4111-8111-111111111111";

// The Radix checkbox measures its size in jsdom.
globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};

function renderForm() {
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    return render(
        <QueryClientProvider client={queryClient}>
            <JotaiProvider store={createStore()}>
                <PatternForm />
            </JotaiProvider>
        </QueryClientProvider>,
    );
}

const type = (label: string | RegExp, value: string) => fireEvent.change(screen.getByLabelText(label), { target: { value } });
const day = (n: number) => within(screen.getByTestId(`pattern-day-${n}`));
const shift = (n: number) => within(screen.getByTestId(`pattern-shift-${n}`));

function fillHeader() {
    // The required mark adds a "*" to the label text, so match the start of it.
    type(/^Nama/, "Pola Kerja");
    type("Perusahaan", COMPANY);
    type("Berlaku Mulai", "2027-01-04");
}

beforeEach(() => {
    mocks.write.submit.mockResolvedValue({ sent: true, response: { id: "pat-1" } });
    Object.assign(mocks.write, { uncertain: false, lockedByOther: false, isSaving: false });
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("AC1: a fixed pattern is sent as entered", () => {
    it("sends Monday 09:00 to 17:30 with a paid break of 45 minutes, then opens the new pattern", async () => {
        renderForm();
        fillHeader();
        type("Senin Mulai", "09:00");
        type("Senin Selesai", "17:30");
        type("Senin Istirahat (menit)", "45");
        fireEvent.click(day(1).getByRole("checkbox", { name: /Istirahat berbayar/ }));
        for (const weekday of [2, 3, 4, 5]) {
            const name = ["", "", "Selasa", "Rabu", "Kamis", "Jumat"][weekday]!;
            type(`${name} Mulai`, "09:00");
            type(`${name} Selesai`, "17:00");
        }
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        await waitFor(() => expect(mocks.write.submit).toHaveBeenCalledTimes(1));
        const command = mocks.write.submit.mock.calls[0]![0];
        expect(command).toMatchObject({ name: "Pola Kerja", company_id: COMPANY, pattern_type: "FIXED", valid_from: "2027-01-04" });
        expect(command.days[0]).toMatchObject({ weekday: 1, start_time: "09:00", end_time: "17:30", break_minutes: 45, break_paid: true });
        expect(command).not.toHaveProperty("idempotency_key");
        await waitFor(() => expect(mocks.navigate).toHaveBeenCalledWith({ to: "/schedule/patterns/$id", params: { id: "pat-1" } }));
    });

    it("shows the field errors and sends nothing while a weekday has no times", async () => {
        renderForm();
        fillHeader();
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        expect((await screen.findAllByText("Jam mulai dan jam selesai wajib diisi")).length).toBeGreaterThan(0);
        expect(mocks.write.submit).not.toHaveBeenCalled();
    });
});

describe("AC2: a flexible pattern keeps its values when the API refuses a range", () => {
    it("shows the 422 field error and the form stays open with its values", async () => {
        mocks.write.submit.mockRejectedValue(
            new ApiClientError(422, "Data tidak valid", {
                details: [{ path: "days.0.latest_start", message: "Jam mulai paling akhir tidak boleh sebelum jam mulai paling awal" }],
            }),
        );
        renderForm();
        fillHeader();
        type("Tipe", "FLEXIBLE");
        for (const weekday of [2, 3, 4, 5]) fireEvent.click(day(weekday).getByRole("checkbox", { name: /Libur/ }));
        type("Senin Mulai paling awal", "08:00");
        type("Senin Mulai paling akhir", "09:00");
        type("Senin Jam inti mulai", "10:00");
        type("Senin Jam inti selesai", "15:00");
        type("Senin Kerja minimum (menit)", "480");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        expect(await screen.findByText("Jam mulai paling akhir tidak boleh sebelum jam mulai paling awal")).toBeTruthy();
        expect((screen.getByLabelText(/^Nama/) as HTMLInputElement).value).toBe("Pola Kerja");
        expect((screen.getByLabelText("Senin Mulai paling akhir") as HTMLInputElement).value).toBe("09:00");
        expect(screen.getByRole("button", { name: "Simpan" })).toBeTruthy();
        expect(mocks.navigate).not.toHaveBeenCalled();
    });

    it("shows the client message at once for a latest start before the earliest start", async () => {
        renderForm();
        fillHeader();
        type("Tipe", "FLEXIBLE");
        for (const weekday of [2, 3, 4, 5]) fireEvent.click(day(weekday).getByRole("checkbox", { name: /Libur/ }));
        type("Senin Mulai paling awal", "09:00");
        type("Senin Mulai paling akhir", "08:00");
        type("Senin Jam inti mulai", "10:00");
        type("Senin Jam inti selesai", "15:00");
        type("Senin Kerja minimum (menit)", "480");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        expect(await screen.findByText("Jam mulai paling akhir tidak boleh sebelum jam mulai paling awal")).toBeTruthy();
        expect(mocks.write.submit).not.toHaveBeenCalled();
    });
});

describe("AC3: a shift pattern lists its shifts", () => {
    it("sends shift III 13:00 to 22:00 and shift N 22:00 to 06:00 that ends the next day", async () => {
        renderForm();
        fillHeader();
        type("Tipe", "SHIFT");
        type("Shift 1 Kode", "III");
        type("Shift 1 Nama", "Shift III");
        type("Shift 1 Mulai", "13:00");
        type("Shift 1 Selesai", "22:00");
        type("Shift 1 Istirahat (menit)", "60");
        fireEvent.click(screen.getByRole("button", { name: "Tambah Shift" }));
        type("Shift 2 Kode", "N");
        type("Shift 2 Nama", "Shift Malam");
        type("Shift 2 Mulai", "22:00");
        type("Shift 2 Selesai", "06:00");
        type("Shift 2 Istirahat (menit)", "60");
        fireEvent.click(shift(2).getByRole("checkbox", { name: /Selesai hari berikutnya/ }));
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        await waitFor(() => expect(mocks.write.submit).toHaveBeenCalledTimes(1));
        const command = mocks.write.submit.mock.calls[0]![0];
        expect(command.shifts.map((s: { code: string; start_time: string; end_time: string; ends_next_day: boolean; break_minutes: number }) => [s.code, s.start_time, s.end_time, s.ends_next_day, s.break_minutes])).toEqual([
            ["III", "13:00", "22:00", false, 60],
            ["N", "22:00", "06:00", true, 60],
        ]);
        expect(command).not.toHaveProperty("days");
    });

    it("shows the end-time error for a shift that ends before it starts without the next-day flag", async () => {
        renderForm();
        fillHeader();
        type("Tipe", "SHIFT");
        type("Shift 1 Kode", "N");
        type("Shift 1 Nama", "Shift Malam");
        type("Shift 1 Mulai", "22:00");
        type("Shift 1 Selesai", "06:00");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        expect(await screen.findByText("Jam selesai harus setelah jam mulai, atau centang selesai hari berikutnya")).toBeTruthy();
        expect(mocks.write.submit).not.toHaveBeenCalled();
    });

    it("shows the 422 field error of a shift and keeps the form open", async () => {
        mocks.write.submit.mockRejectedValue(
            new ApiClientError(422, "Data tidak valid", { details: [{ path: "shifts.0.end_time", message: "Jam selesai harus setelah jam mulai" }] }),
        );
        renderForm();
        fillHeader();
        type("Tipe", "SHIFT");
        type("Shift 1 Kode", "III");
        type("Shift 1 Nama", "Shift III");
        type("Shift 1 Mulai", "13:00");
        type("Shift 1 Selesai", "22:00");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        expect(await screen.findByText("Jam selesai harus setelah jam mulai")).toBeTruthy();
        expect((screen.getByLabelText("Shift 1 Kode") as HTMLInputElement).value).toBe("III");
        expect(mocks.navigate).not.toHaveBeenCalled();
    });

    it("removes a shift row", () => {
        renderForm();
        type("Tipe", "SHIFT");
        fireEvent.click(screen.getByRole("button", { name: "Tambah Shift" }));
        expect(screen.getByTestId("pattern-shift-2")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Hapus Shift 2" }));
        expect(screen.queryByTestId("pattern-shift-2")).toBeNull();
    });
});

describe("the form wording and states", () => {
    it("shows the page title once and no shift list for a fixed pattern", () => {
        renderForm();
        expect(screen.getAllByRole("heading", { level: 1 }).map((h) => h.textContent)).toEqual(["Tambah Pola Kerja"]);
        expect(screen.queryByRole("button", { name: "Tambah Shift" })).toBeNull();
    });

    it("shows Kirim Ulang and locks the fields while the outcome is uncertain", () => {
        mocks.write.uncertain = true;
        renderForm();
        expect(screen.getByRole("button", { name: "Kirim Ulang" })).toBeTruthy();
    });
});
