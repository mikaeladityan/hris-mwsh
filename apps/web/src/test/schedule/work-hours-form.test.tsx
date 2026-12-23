/** @vitest-environment jsdom */
// T66, AC123, AC124, AC125 (UI): "Atur Jam Kerja" `/schedule/patterns/new` (schedule/ui.md). The real form, field wrappers, group
// card, result view, and shared schema; fakes only for the save hook, the lookups, the router, and the Radix pickers.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { useFormContext } from "react-hook-form";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ResponseSchedulePatternDTO } from "@/lib/contract-types";
import type { WorkHoursResult } from "@/features/schedule/work-hours.result";
import { patternOf, versionOf } from "./pattern.fixtures";
import type { WorkHoursRequest } from "@/features/schedule/work-hours.values";

const COMPANY = "11111111-1111-4111-8111-111111111111";
const LOCATION_A = "22222222-2222-4222-8222-222222222222";

const mocks = vi.hoisted(() => ({
    navigate: vi.fn(),
    mutateAsync: vi.fn(),
    copy: undefined as ResponseSchedulePatternDTO | undefined,
    defaults: { data: { default_break_minutes: 60, default_break_paid: false }, isLoading: false } as { data: unknown; isLoading: boolean },
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useNavigate: () => mocks.navigate,
    useBlocker: () => ({ status: "idle" }),
    Link: ({ to, children }: { to: string; children: ReactNode }) => createElement("a", { href: to }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/settings/lookup/use.lookup", () => ({
    useLookupCompanies: () => ({ data: { pages: [{ items: [{ id: COMPANY, name: "PT Maju" }] }] }, isLoading: false }),
}));
vi.mock("@/features/schedule/use.schedule", () => ({
    useSchedulePatternDefaults: () => mocks.defaults,
    useSchedulePattern: () => ({ data: mocks.copy, isLoading: false, isError: false }),
    useScheduleStartDate: () => ({ data: { earliest_valid_from: "2027-03-12" } }),
}));
vi.mock("@/features/schedule/use.schedule-work-hours", () => ({
    useActionScheduleWorkHours: () => ({ save: { mutateAsync: mocks.mutateAsync, isPending: false } }),
}));
vi.mock("@/features/schedule/components/work-hours-targets", () => ({ WorkHoursTargetField: () => null }));
// The Radix select and the calendar popover need a layout engine. The doubles keep the form wiring: they write the field value.
vi.mock("@/components/ui/form/select", () => ({
    SelectForm: ({ name, label, options, onValueChange }: { name: string; label: string; options: { value: string; label: string }[]; onValueChange?: (value: string) => void }) => {
        const { setValue, watch } = useFormContext();
        return (
            <select
                aria-label={label}
                value={String(watch(name) ?? "")}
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
        const { setValue, watch } = useFormContext();
        return <input aria-label={label} value={String(watch(name) ?? "")} onChange={(event) => setValue(name, event.target.value, { shouldDirty: true })} />;
    },
}));

import { WorkHoursForm } from "@/features/schedule/components/work-hours-form";

// The Radix checkbox and toggle group measure their size in jsdom.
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
                <WorkHoursForm />
            </JotaiProvider>
        </QueryClientProvider>,
    );
}

const type = (label: string | RegExp, value: string, scope: { getByLabelText: typeof screen.getByLabelText } = screen) => fireEvent.change(scope.getByLabelText(label), { target: { value } });
const group = (n: number) => within(screen.getByTestId(`work-hours-group-${n}`));

const created = (index: number): WorkHoursResult["groups"][number] => ({
    group_index: index,
    pattern: { ok: true, pattern_id: `pattern-${index}` },
    targets: [{ target_id: null, ok: true, assignment_id: `assignment-${index}` }],
});

beforeEach(() => {
    mocks.copy = undefined;
    mocks.defaults = { data: { default_break_minutes: 60, default_break_paid: false }, isLoading: false };
    mocks.mutateAsync.mockResolvedValue({ groups: [created(0)] } satisfies WorkHoursResult);
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("AC125: defaults of a new group", () => {
    it("shows the default break from Settings and the start date from the lookup at once", async () => {
        renderForm();

        expect(await screen.findByTestId("work-hours-group-0")).toBeTruthy();
        const row = group(0).getByTestId("work-hours-row-0-0");
        expect((within(row).getByLabelText("Istirahat (menit)") as HTMLInputElement).value).toBe("60");
        await waitFor(() => expect((group(0).getByLabelText(/^Mulai Berlaku/) as HTMLInputElement).value).toBe("2027-03-12"));
        expect(["Sen", "Sel", "Rab", "Kam", "Jum"].every((name) => group(0).getByRole("button", { name }).getAttribute("aria-pressed") === "true")).toBe(true);
    });

    it("holds no business value while Settings gives no default", async () => {
        mocks.defaults = { data: undefined, isLoading: false };
        renderForm();

        const row = (await screen.findByTestId("work-hours-group-0")).querySelector("[data-testid=work-hours-row-0-0]") as HTMLElement;
        expect((within(row).getByLabelText("Istirahat (menit)") as HTMLInputElement).value).toBe("0");
    });
});

describe("AC123: named case, Monday to Friday 09:00-17:30 with the default break", () => {
    it("saves after the name, the start, the end, and the save button", async () => {
        renderForm();
        await screen.findByTestId("work-hours-group-0");
        await waitFor(() => expect((group(0).getByLabelText(/^Mulai Berlaku/) as HTMLInputElement).value).toBe("2027-03-12"));

        type(/^Nama Pola/, "Kantor", group(0));
        type("Jam Mulai", "09:00", group(0));
        type("Jam Selesai", "17:30", group(0));
        fireEvent.click(screen.getByRole("button", { name: "Tambah Pola Kerja" }));

        await waitFor(() => expect(mocks.mutateAsync).toHaveBeenCalledTimes(1));
        const request = mocks.mutateAsync.mock.calls[0]?.[0] as WorkHoursRequest;
        expect(request.groups).toHaveLength(1);
        expect(request.groups[0]?.pattern.name).toBe("Kantor");
        const days = request.groups[0]?.pattern.days ?? [];
        expect(days.filter((entry) => !entry.is_day_off).map((entry) => entry.weekday)).toEqual([1, 2, 3, 4, 5]);
        expect(days[0]).toMatchObject({ start_time: "09:00", end_time: "17:30", break_minutes: 60, break_paid: false });
        expect(request.groups[0]?.assignments).toEqual([expect.objectContaining({ target_id: null })]);
        expect(await screen.findByText("Jam kerja disimpan")).toBeTruthy();
    });

    it("shows an empty hour on the row and sends nothing", async () => {
        renderForm();
        await screen.findByTestId("work-hours-group-0");

        type(/^Nama Pola/, "Kantor", group(0));
        fireEvent.click(screen.getByRole("button", { name: "Tambah Pola Kerja" }));

        expect(await screen.findByText("Jam mulai dan jam selesai wajib diisi")).toBeTruthy();
        expect(mocks.mutateAsync).not.toHaveBeenCalled();
    });

    it("a different day takes a weekday from the first row", async () => {
        renderForm();
        await screen.findByTestId("work-hours-group-0");

        fireEvent.click(screen.getByRole("button", { name: "Tambah Hari Berbeda" }));

        const second = screen.getByTestId("work-hours-row-0-1");
        expect(within(second).getByRole("button", { name: "Sab" }).getAttribute("aria-pressed")).toBe("true");
        expect(within(screen.getByTestId("work-hours-row-0-0")).getByRole("button", { name: "Sab" }).getAttribute("aria-pressed")).toBe("false");
    });
});

describe("Duplikat: the first group starts as a copy", () => {
    it("shows the copied name, the company, and the hours of the pattern", async () => {
        mocks.copy = patternOf({ versions: [versionOf()] });
        renderForm();

        await screen.findByTestId("work-hours-group-0");

        expect((group(0).getByLabelText(/^Nama Pola/) as HTMLInputElement).value).toBe("Pola Kerja (Salinan)");
        expect((within(screen.getByTestId("work-hours-row-0-0")).getByLabelText("Jam Selesai") as HTMLInputElement).value).toBe("17:30");
        expect((within(screen.getByTestId("work-hours-row-0-1")).getByLabelText("Jam Selesai") as HTMLInputElement).value).toBe("17:00");
    });
});

describe("BR61, BR62: week tabs and periods", () => {
    it("the switch opens a tab for each week and names the rule once (AC138)", async () => {
        renderForm();
        await screen.findByTestId("work-hours-group-0");
        await waitFor(() => expect((group(0).getByLabelText(/^Mulai Berlaku/) as HTMLInputElement).value).toBe("2027-03-12"));

        fireEvent.click(group(0).getByRole("switch", { name: "Berbeda per minggu" }));

        expect(await group(0).findByRole("tab", { name: /Minggu 1/ })).toBeTruthy();
        expect(group(0).getByRole("tab", { name: /Minggu 2/ })).toBeTruthy();
        expect((group(0).getByLabelText(/^Senin Minggu ke-1/) as HTMLInputElement).value).toBe("2027-03-15");
        expect(group(0).getByText(/Pola ini berulang setiap 2 minggu, mulai Senin 15\/03\/2027\./)).toBeTruthy();
    });

    it("turning the switch off with an unchanged copy asks nothing and removes the tabs", async () => {
        renderForm();
        await screen.findByTestId("work-hours-group-0");
        fireEvent.click(group(0).getByRole("switch", { name: "Berbeda per minggu" }));
        await group(0).findByRole("tab", { name: /Minggu 2/ });

        fireEvent.click(group(0).getByRole("switch", { name: "Berbeda per minggu" }));

        await waitFor(() => expect(group(0).queryByRole("tab", { name: /Minggu 2/ })).toBeNull());
        expect(screen.queryByText("Isi minggu lain akan dihapus.")).toBeNull();
    });

    it("Tambah Periode adds a second period and Hapus Periode removes it (AC147)", async () => {
        renderForm();
        await screen.findByTestId("work-hours-group-0");

        fireEvent.click(group(0).getByRole("button", { name: "Tambah Periode" }));

        expect(group(0).getByLabelText(/^Jam Mulai periode 2/)).toBeTruthy();
        fireEvent.click(group(0).getByRole("button", { name: "Hapus Periode" }));
        expect(group(0).queryByLabelText(/^Jam Mulai periode 2/)).toBeNull();
    });

    it("sends two periods for each work day (AC147)", async () => {
        renderForm();
        await screen.findByTestId("work-hours-group-0");
        await waitFor(() => expect((group(0).getByLabelText(/^Mulai Berlaku/) as HTMLInputElement).value).toBe("2027-03-12"));
        type(/^Nama Pola/, "Toko", group(0));
        fireEvent.click(group(0).getByRole("button", { name: "Tambah Periode" }));
        type(/^Jam Mulai periode 1/, "07:00", group(0));
        type(/^Jam Selesai periode 1/, "11:00", group(0));
        type(/^Jam Mulai periode 2/, "17:00", group(0));
        type(/^Jam Selesai periode 2/, "21:00", group(0));

        fireEvent.click(screen.getByRole("button", { name: "Tambah Pola Kerja" }));

        await waitFor(() => expect(mocks.mutateAsync).toHaveBeenCalledTimes(1));
        const days = (mocks.mutateAsync.mock.calls[0]?.[0] as WorkHoursRequest).groups[0]?.pattern.days ?? [];
        expect(days.filter((entry) => entry.weekday === 1).map((entry) => [entry.period_no, entry.start_time, entry.end_time])).toEqual([[1, "07:00", "11:00"], [2, "17:00", "21:00"]]);
    });
});

describe("AC124: a failed target stays visible and the retry sends only it", () => {
    it("shows group 1 created and group 2 without an assignment, then retries group 2 only", async () => {
        renderForm();
        await screen.findByTestId("work-hours-group-0");
        await waitFor(() => expect((group(0).getByLabelText(/^Mulai Berlaku/) as HTMLInputElement).value).toBe("2027-03-12"));
        fireEvent.click(screen.getByRole("button", { name: "Tambah Kelompok" }));
        const second = await screen.findByTestId("work-hours-group-1");
        type(/^Nama Pola/, "Kantor", group(0));
        type("Jam Mulai", "09:00", group(0));
        type("Jam Selesai", "17:30", group(0));
        type(/^Nama Pola/, "Toko A", within(second));
        type("Jam Mulai", "10:00", within(second));
        type("Jam Selesai", "19:00", within(second));
        mocks.mutateAsync.mockResolvedValueOnce({
            groups: [
                created(0),
                {
                    group_index: 1,
                    pattern: { ok: true, pattern_id: "pattern-1" },
                    targets: [{ target_id: null, ok: false, status: 409, code: "ASSIGNMENT_OVERLAP", message: "Periode bertabrakan" }],
                },
            ],
        } satisfies WorkHoursResult);

        fireEvent.click(screen.getByRole("button", { name: "Tambah Pola Kerja" }));

        expect(await screen.findByText("Pola kerja dibuat, tetapi belum dipakai karyawan.")).toBeTruthy();
        expect(screen.getByText(/Penetapan untuk "Toko A" tidak dapat dibuat karena periodenya bertabrakan\. Ubah tanggal mulai, lalu coba lagi\./)).toBeTruthy();
        mocks.mutateAsync.mockResolvedValueOnce({ groups: [{ ...created(1), pattern: { ok: true, pattern_id: "pattern-1" } }] } satisfies WorkHoursResult);
        type(/^Mulai Berlaku/, "2027-03-15", within(second));
        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi untuk yang Gagal" }));

        await waitFor(() => expect(mocks.mutateAsync).toHaveBeenCalledTimes(2));
        const retry = mocks.mutateAsync.mock.calls[1]?.[0] as WorkHoursRequest;
        expect(retry.form_key).toBe((mocks.mutateAsync.mock.calls[0]?.[0] as WorkHoursRequest).form_key);
        expect(retry.groups.map((entry) => [entry.group_index, entry.pattern_id])).toEqual([[1, "pattern-1"]]);
        expect(retry.groups[0]?.assignments[0]?.body.valid_from).toBe("2027-03-15");
        expect(await screen.findByText("Jam kerja disimpan")).toBeTruthy();
    });
});

void LOCATION_A;
