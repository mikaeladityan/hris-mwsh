/** @vitest-environment jsdom */
// T31, AC32, AC33, AC74, AC79: "Tambah Versi" and "Ubah Versi" (schedule/ui.md). The real form, field wrappers, and shared schema;
// fakes only for the data and write hooks, the router, the page title, and the calendar popover.
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { useFormContext } from "react-hook-form";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import { patternOf, PATTERN_ID, shiftOf, versionOf } from "./pattern.fixtures";

const mocks = vi.hoisted(() => ({
    navigate: vi.fn(),
    query: { data: undefined as unknown, isLoading: false, isError: false, refetch: vi.fn() },
    write: {
        submit: vi.fn(),
        resend: vi.fn(),
        settle: vi.fn(() => true),
        periksaData: vi.fn(),
        uncertain: false,
        lockedByOther: false,
        isSaving: false,
    },
    update: { mutateAsync: vi.fn(), isPending: false },
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useNavigate: () => mocks.navigate,
    useBlocker: () => ({ status: "idle" }),
    Link: ({ to, params, children }: { to: string; params?: Record<string, string>; children: ReactNode }) =>
        createElement("a", { href: Object.entries(params ?? {}).reduce((path, [key, value]) => path.replace(`$${key}`, value), to) }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/schedule/use.schedule", () => ({ useSchedulePattern: () => mocks.query }));
vi.mock("@/features/schedule/use.schedule-form", () => ({
    useScheduleVersionCreateSlot: () => ({}),
    useFormScheduleVersionCreate: () => mocks.write,
    useFormScheduleVersionUpdate: () => ({ update: mocks.update }),
}));
// The calendar popover needs a layout engine. The double keeps the form wiring: it writes the field value and shows the field error.
vi.mock("@/components/ui/form/date-picker", () => ({
    DatePickerForm: ({ name, label, error }: { name: string; label: string; error?: { message?: string } }) => {
        const { setValue } = useFormContext();
        return (
            <div>
                <input aria-label={label} onChange={(event) => setValue(name, event.target.value, { shouldDirty: true })} />
                {error?.message && <p>{error.message}</p>}
            </div>
        );
    },
}));

import { VersionForm } from "@/features/schedule/components/version-form";

// The Radix checkbox measures its size in jsdom.
globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};

const UPCOMING = versionOf({ id: "55555555-5555-4555-8555-555555555555", version_no: 2, valid_from: "2027-03-01", status: "UPCOMING", row_version: 7 });
const shiftVersion = (over: Parameters<typeof versionOf>[0] = {}) =>
    versionOf({ days: [], shifts: [shiftOf({ used: true }), shiftOf({ id: "88888888-8888-4888-8888-888888888888", code: "N", name: "Shift Malam", start_time: "22:00", end_time: "06:00", ends_next_day: true })], ...over });

const renderForm = (props: { versionId?: string } = {}) =>
    render(
        <JotaiProvider store={createStore()}>
            <VersionForm patternId={PATTERN_ID} {...props} />
        </JotaiProvider>,
    );
const type = (label: string | RegExp, value: string) => fireEvent.change(screen.getByLabelText(label), { target: { value } });
const value = (label: string) => (screen.getByLabelText(label) as HTMLInputElement).value;

beforeEach(() => {
    Object.assign(mocks.query, { data: patternOf(), isLoading: false, isError: false });
    mocks.write.submit.mockResolvedValue({ sent: true, response: { id: PATTERN_ID } });
    Object.assign(mocks.write, { uncertain: false, lockedByOther: false, isSaving: false });
    mocks.update.mutateAsync.mockResolvedValue({});
    Object.assign(mocks.update, { isPending: false });
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("AC32: Tambah Versi starts as a copy of the current version", () => {
    it("shows the times of the current version and sends the new start with the copied days", async () => {
        renderForm();
        expect(value("Senin Mulai")).toBe("09:00");
        expect(value("Senin Selesai")).toBe("17:30");
        expect(value("Senin Istirahat (menit)")).toBe("45");
        type("Berlaku Mulai", "2027-06-07");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        await waitFor(() => expect(mocks.write.submit).toHaveBeenCalledTimes(1));
        const payload = mocks.write.submit.mock.calls[0]![0];
        expect(payload.id).toBe(PATTERN_ID);
        expect(payload.body).toMatchObject({ valid_from: "2027-06-07" });
        expect(payload.body).not.toHaveProperty("idempotency_key");
        expect(payload.body.days[0]).toMatchObject({ weekday: 1, start_time: "09:00", end_time: "17:30", break_minutes: 45, break_paid: true });
        await waitFor(() => expect(mocks.navigate).toHaveBeenCalledWith({ to: "/schedule/patterns/$id", params: { id: PATTERN_ID } }));
    });

    it("shows a 422 at the start date and keeps the form open", async () => {
        mocks.write.submit.mockRejectedValue(
            new ApiClientError(422, "Data tidak valid", { details: [{ path: "valid_from", message: "Tanggal mulai harus setelah hari ini" }] }),
        );
        renderForm();
        type("Berlaku Mulai", "2027-06-07");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        expect(await screen.findByText("Tanggal mulai harus setelah hari ini")).toBeTruthy();
        expect(value("Senin Selesai")).toBe("17:30");
        expect(mocks.navigate).not.toHaveBeenCalled();
    });

    it("needs a start date", async () => {
        renderForm();
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        expect((await screen.findAllByText(/tanggal/i)).length).toBeGreaterThan(0);
        expect(mocks.write.submit).not.toHaveBeenCalled();
    });

    it("copies the shifts of a shift pattern", () => {
        mocks.query.data = patternOf({ pattern_type: "SHIFT", versions: [shiftVersion()] });
        renderForm();
        expect(value("Shift 1 Kode")).toBe("III");
        expect(value("Shift 2 Kode")).toBe("N");
    });
});

describe("AC74: Ubah Versi edits an unbegun version", () => {
    it("starts from the saved values and sends them with the row_version", async () => {
        mocks.query.data = patternOf({ versions: [UPCOMING, versionOf()] });
        renderForm({ versionId: UPCOMING.id });
        expect(value("Senin Mulai")).toBe("09:00");
        type("Senin Selesai", "18:00");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        await waitFor(() => expect(mocks.update.mutateAsync).toHaveBeenCalledTimes(1));
        const request = mocks.update.mutateAsync.mock.calls[0]![0];
        expect(request).toMatchObject({ row_version: 7, valid_from: "2027-03-01" });
        expect(request.days[0]).toMatchObject({ weekday: 1, end_time: "18:00" });
        await waitFor(() => expect(mocks.navigate).toHaveBeenCalledWith({ to: "/schedule/patterns/$id", params: { id: PATTERN_ID } }));
    });

    it("AC33: refuses to edit a version that has begun", () => {
        mocks.query.data = patternOf({ versions: [UPCOMING, versionOf()] });
        renderForm({ versionId: versionOf().id });
        expect(screen.getByText("Versi yang sudah berjalan tidak bisa diubah. Tambah versi baru.")).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Simpan" })).toBeNull();
    });

    it("says so for an unknown version", () => {
        renderForm({ versionId: "99999999-9999-4999-8999-999999999999" });
        expect(screen.getByText("Versi tidak ditemukan.")).toBeTruthy();
    });
});

describe("AC79: a used shift is read-only in the edit form", () => {
    beforeEach(() => {
        mocks.query.data = patternOf({ pattern_type: "SHIFT", versions: [shiftVersion({ id: UPCOMING.id, status: "UPCOMING", valid_from: "2027-03-01", row_version: 7 })] });
    });

    it("shows the hint, locks the row, and offers no remove button for it", () => {
        renderForm({ versionId: UPCOMING.id });
        const used = within(screen.getByTestId("pattern-shift-1"));
        expect(used.getByText("Shift ini sudah dipakai. Buat shift baru.")).toBeTruthy();
        // The row sits in a disabled fieldset, so the input matches :disabled. Its own `disabled` property stays false.
        expect(screen.getByLabelText("Shift 1 Kode").matches(":disabled")).toBe(true);
        expect(screen.queryByRole("button", { name: "Hapus Shift 1" })).toBeNull();
        expect(screen.getByRole("button", { name: "Hapus Shift 2" })).toBeTruthy();
        expect(screen.getByLabelText("Shift 2 Kode").matches(":disabled")).toBe(false);
    });

    it("shows the SHIFT_IN_USE answer at its row and keeps the form open", async () => {
        mocks.update.mutateAsync.mockRejectedValue(
            new ApiClientError(422, "Data tidak valid", { details: [{ path: "shifts.0.start_time", message: "Shift sudah dipakai, buat shift baru." }] }),
        );
        renderForm({ versionId: UPCOMING.id });
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        expect(await screen.findByText("Shift sudah dipakai, buat shift baru.")).toBeTruthy();
        expect(mocks.navigate).not.toHaveBeenCalled();
    });
});

describe("states of the version form", () => {
    it("shows a skeleton while loading and a retry on error", () => {
        Object.assign(mocks.query, { data: undefined, isLoading: true });
        renderForm();
        expect(screen.getByTestId("version-form-skeleton")).toBeTruthy();
        cleanup();
        Object.assign(mocks.query, { isLoading: false, isError: true });
        renderForm();
        fireEvent.click(screen.getByRole("button", { name: "Coba lagi" }));
        expect(mocks.query.refetch).toHaveBeenCalledTimes(1);
    });

    it("shows Kirim Ulang while the outcome is uncertain", () => {
        mocks.write.uncertain = true;
        renderForm();
        expect(screen.getByRole("button", { name: "Kirim Ulang" })).toBeTruthy();
    });
});
