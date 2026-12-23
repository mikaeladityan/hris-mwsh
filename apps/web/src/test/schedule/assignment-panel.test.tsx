/** @vitest-environment jsdom */
// T32, AC4, AC5, AC34: the side panel "Tambah Penetapan" (schedule/ui.md → Penetapan Pola). The real panel, target field,
// shared schema, and submit flow; fakes only for the write hook, the lookups, the router blocker, and the two Radix pickers.
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { useFormContext } from "react-hook-form";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";

const mocks = vi.hoisted(() => ({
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
    useBlocker: () => ({ status: "idle" }),
}));
vi.mock("@/features/schedule/use.schedule-form", () => ({
    useScheduleAssignmentCreateSlot: () => ({}),
    useFormScheduleAssignmentCreate: () => mocks.write,
}));
vi.mock("@/features/schedule/use.schedule", () => ({
    useSchedulePatterns: () => ({ data: { items: [{ id: "22222222-2222-4222-8222-222222222222", name: "Pola Toko", company: { id: "co-1", name: "PT Maju" } }] }, isLoading: false }),
    useScheduleEmployeeLookup: () => ({ data: { items: [{ id: "77777777-7777-4777-8777-777777777777", name: "Budi", employee_number: "E-01", company_id: "co-1" }] }, isLoading: false }),
}));
vi.mock("@/features/organization/use.organization", () => ({
    useDivisionLookup: () => ({ data: { items: [{ id: "44444444-4444-4444-8444-444444444444", name: "Operasional", active: true }] }, isLoading: false }),
    usePositionLookup: () => ({ data: { items: [{ id: "55555555-5555-4555-8555-555555555555", name: "Kasir", active: true }] }, isLoading: false }),
}));
vi.mock("@/features/settings/lookup/use.lookup", () => ({
    useLookupLocations: () => ({ data: { pages: [{ items: [{ id: "33333333-3333-4333-8333-333333333333", name: "Toko Pusat" }] }] }, isLoading: false }),
    useLookupReferenceItems: () => ({ data: { pages: [{ items: [{ id: "66666666-6666-4666-8666-666666666666", name: "Tetap" }] }] }, isLoading: false }),
}));
// The Radix select and the calendar popover need a layout engine. The doubles keep the form wiring and show the field error.
vi.mock("@/components/ui/form/select", () => ({
    SelectForm: ({
        name,
        label,
        options = [],
        error,
        onValueChange,
    }: {
        name: string;
        label: string;
        options?: { value: string; label: string }[];
        error?: { message?: string };
        onValueChange?: (value: string) => void;
    }) => {
        const { setValue, watch } = useFormContext();
        return (
            <div>
                <select
                    aria-label={label}
                    value={watch(name) ?? ""}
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
                {error?.message && <p>{error.message}</p>}
            </div>
        );
    },
}));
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

import { AssignmentPanel } from "@/features/schedule/components/assignment-panel";

const PATTERN = "22222222-2222-4222-8222-222222222222";
const LOCATION = "33333333-3333-4333-8333-333333333333";

const onClose = vi.fn();
const renderPanel = () =>
    render(
        <JotaiProvider store={createStore()}>
            <AssignmentPanel open onClose={onClose} />
        </JotaiProvider>,
    );
const type = (label: string, value: string) => fireEvent.change(screen.getByLabelText(label), { target: { value } });
const fillLocation = () => {
    type("Pola", PATTERN);
    type("Lokasi", LOCATION);
    type("Berlaku Mulai", "2027-02-01");
};

beforeEach(() => {
    mocks.write.submit.mockResolvedValue({ sent: true, response: { id: "asg-1" } });
    Object.assign(mocks.write, { uncertain: false, lockedByOther: false, isSaving: false });
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("AC4: Tambah Penetapan sends the assignment as entered", () => {
    it("shows the title and the five fields, starting at level Lokasi", () => {
        renderPanel();
        const panel = within(screen.getByRole("dialog"));
        expect(panel.getByText("Tambah Penetapan")).toBeTruthy();
        for (const label of ["Pola", "Level", "Lokasi", "Berlaku Mulai", "Berlaku Sampai"]) expect(panel.getByLabelText(label)).toBeTruthy();
        expect((panel.getByLabelText("Level") as HTMLSelectElement).value).toBe("LOCATION");
    });

    it("sends the pattern, the location, and the start date with a null end, then closes the panel", async () => {
        renderPanel();
        fillLocation();
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        await waitFor(() => expect(mocks.write.submit).toHaveBeenCalledTimes(1));
        const command = mocks.write.submit.mock.calls[0]![0];
        expect(command).toEqual({ pattern_id: PATTERN, target_level: "LOCATION", target_id: LOCATION, valid_from: "2027-02-01", valid_until: null });
        expect(command).not.toHaveProperty("idempotency_key");
        await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
    });

    it("sends the end date when one is chosen", async () => {
        renderPanel();
        fillLocation();
        type("Berlaku Sampai", "2027-06-01");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        await waitFor(() => expect(mocks.write.submit).toHaveBeenCalledTimes(1));
        expect(mocks.write.submit.mock.calls[0]![0]).toMatchObject({ valid_until: "2027-06-01" });
    });

    it("level Perusahaan needs no target and sends a null target", async () => {
        renderPanel();
        type("Pola", PATTERN);
        type("Level", "COMPANY");
        expect(screen.queryByLabelText("Lokasi")).toBeNull();
        expect(screen.getByText(/Tidak perlu memilih target/)).toBeTruthy();
        type("Berlaku Mulai", "2027-02-01");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        await waitFor(() => expect(mocks.write.submit).toHaveBeenCalledTimes(1));
        expect(mocks.write.submit.mock.calls[0]![0]).toMatchObject({ target_level: "COMPANY", target_id: null });
    });

    it("shows the lookup of the chosen level, and a level change clears the chosen target", async () => {
        renderPanel();
        type("Pola", PATTERN);
        type("Lokasi", LOCATION);
        type("Level", "DIVISION");
        expect((screen.getByLabelText("Divisi") as HTMLSelectElement).value).toBe("");
        expect(screen.queryByLabelText("Lokasi")).toBeNull();
        type("Level", "EMPLOYEE");
        expect(within(screen.getByLabelText("Karyawan")).getByText("Budi (E-01)")).toBeTruthy();
        type("Level", "POSITION");
        expect(within(screen.getByLabelText("Posisi", { selector: "select" })).getByText("Kasir")).toBeTruthy();
        type("Level", "EMPLOYEE_TYPE");
        expect(within(screen.getByLabelText("Tipe Karyawan", { selector: "select" })).getByText("Tetap")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        expect(await screen.findByText("Target wajib dipilih")).toBeTruthy();
        expect(mocks.write.submit).not.toHaveBeenCalled();
    });

    it("sends nothing and shows the field errors while the form is empty", async () => {
        renderPanel();
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        expect(await screen.findByText("Target wajib dipilih")).toBeTruthy();
        expect(mocks.write.submit).not.toHaveBeenCalled();
    });

    it("refuses an end date that is not after the start date", async () => {
        renderPanel();
        fillLocation();
        type("Berlaku Sampai", "2027-02-01");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        expect(await screen.findByText("Tanggal akhir harus setelah tanggal mulai")).toBeTruthy();
        expect(mocks.write.submit).not.toHaveBeenCalled();
    });
});

describe("AC5, AC34: the API answers at the start date, and the panel stays open", () => {
    it("shows 409 ASSIGNMENT_OVERLAP at the start date (AC5)", async () => {
        mocks.write.submit.mockRejectedValue(new ApiClientError(409, "Target ini sudah punya penetapan pada tanggal tersebut.", { code: "ASSIGNMENT_OVERLAP" }));
        renderPanel();
        fillLocation();
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        expect(await screen.findByText("Target ini sudah punya penetapan pada tanggal tersebut.")).toBeTruthy();
        expect((screen.getByLabelText("Lokasi") as HTMLSelectElement).value).toBe(LOCATION);
        expect(onClose).not.toHaveBeenCalled();
    });

    it("shows 422 START_BEGUN at the start date (AC34)", async () => {
        mocks.write.submit.mockRejectedValue(new ApiClientError(422, "Tanggal mulai sudah berjalan. Pilih tanggal setelah hari ini.", { code: "START_BEGUN" }));
        renderPanel();
        fillLocation();
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        expect(await screen.findByText("Tanggal mulai sudah berjalan. Pilih tanggal setelah hari ini.")).toBeTruthy();
        expect(onClose).not.toHaveBeenCalled();
    });
});

describe("the outcome of a lost answer (DS-M07)", () => {
    it("shows Kirim Ulang and locks the fields while the outcome is uncertain", () => {
        mocks.write.uncertain = true;
        renderPanel();
        expect(screen.getByRole("button", { name: "Kirim Ulang" })).toBeTruthy();
        expect(screen.getByText("Status penyimpanan belum pasti")).toBeTruthy();
        expect(screen.getByLabelText("Pola").matches(":disabled")).toBe(true);
    });
});

describe("closing the panel (DS-O05)", () => {
    it("closes at once with Batal when nothing changed", () => {
        renderPanel();
        fireEvent.click(screen.getByRole("button", { name: "Batal" }));
        expect(onClose).toHaveBeenCalledTimes(1);
    });

    it("asks before it drops changed data, and closes only after Buang", async () => {
        renderPanel();
        type("Pola", PATTERN);
        fireEvent.click(screen.getByRole("button", { name: "Batal" }));
        expect(onClose).not.toHaveBeenCalled();
        const title = await screen.findByText("Buang perubahan?");
        fireEvent.click(within(title.closest('[role="dialog"]') as HTMLElement).getByRole("button", { name: "Buang" }));
        await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
    });
});
