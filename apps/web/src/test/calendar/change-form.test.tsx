/** @vitest-environment jsdom */
// T36: the request form `/calendar/changes/new` (calendar/ui.md → Page `/calendar/changes/new`; C-AC8, C-AC13, C-AC33, C-AC43,
// C-AC62). The real form, rows, form wrappers, schema, and submit flow; fakes only for the calendar hooks (the write hook is
// the session command below the form), the lookups, the router, and the page title.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseCalendarDTO } from "@/lib/contract-types";

const CAL = "11111111-1111-4111-8111-111111111111";
const CO = "22222222-2222-4222-8222-222222222222";
const DAY_TYPE = "33333333-3333-4333-8333-333333333333";
const NEW_CHANGE = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa";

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
    entriesArgs: [] as unknown[][],
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, children, ...rest }: { to: string; children: ReactNode }) => createElement("a", { ...rest, href: to }, children),
    useNavigate: () => mocks.navigate,
    useBlocker: () => ({ status: "idle", proceed: undefined, reset: undefined }),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/calendar/use.calendar", () => ({
    useCalendarChangeSlot: () => ({}),
    useFormCalendarChange: () => mocks.write,
    useCalendarList: () => ({
        items: [{ id: CAL, name: "Kalender Kantor", company: { id: CO, name: "PT Maju" } }],
        total: 1, isLoading: false, isFetching: false, isError: false, refetch: vi.fn(),
    }),
    useCalendarDetail: (id: string) => ({
        data: id
            ? ({
                  id, company: { id: CO, name: "PT Maju" }, name: "Kalender Kantor", is_default: true, follows_source: true, active: true, location_count: 1,
                  last_sync_at: null,
                  approval_flow: {
                      workflow_version_id: "wf-1",
                      steps: [{ step_order: 1, approver_permission: "calendar:approve", escalation_permission: null, time_limit_hours: 72 }],
                      warnings: [],
                  },
              } satisfies ResponseCalendarDTO)
            : undefined,
    }),
    useCalendarEntries: (...args: unknown[]) => {
        mocks.entriesArgs.push(args);
        return { data: { items: [] }, isLoading: false };
    },
}));
vi.mock("@/features/settings/lookup/use.lookup", () => ({
    useLookupReferenceItems: (kind: string) => ({
        data: {
            pages: [{ items: kind === "day_type" ? [{ id: DAY_TYPE, name: "Libur Nasional", code: "HOLIDAY_NATIONAL" }] : [{ id: "et-1", name: "Karyawan Tetap", code: "TETAP" }] }],
        },
        isLoading: false,
    }),
}));

import { ChangeForm } from "@/features/calendar/components/change-form";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

function renderForm(props: { calendarId?: string; entryId?: string } = { calendarId: CAL }) {
    return render(
        <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
            <JotaiProvider store={createStore()}>
                <ChangeForm {...props} />
            </JotaiProvider>
        </QueryClientProvider>,
    );
}

const row = (n: number) => screen.getByRole("group", { name: `Baris ${n}` });
const pick = (scope: HTMLElement, field: RegExp, option: string) => {
    fireEvent.click(within(scope).getByRole("combobox", { name: field }));
    fireEvent.click(screen.getByText(option, { selector: "span.font-medium" }));
};
const pickDay = (scope: HTMLElement, label: RegExp, day: string) => {
    fireEvent.click(within(scope).getByRole("button", { name: label }));
    fireEvent.click(screen.getAllByRole("gridcell").map((cell) => cell.querySelector("button")).find((b) => b?.textContent === day)!);
};
const fillAddRow = () => {
    fireEvent.change(screen.getByRole("textbox", { name: /Alasan/ }), { target: { value: "Libur Natal 2027" } });
    const first = row(1);
    pickDay(first, /Tanggal/, "28");
    pick(first, /Efek/, "Libur");
    pick(first, /Jenis/, "Libur Nasional");
    fireEvent.change(within(first).getByRole("textbox", { name: /Nama/ }), { target: { value: "Natal" } });
};

beforeEach(() => {
    vi.useFakeTimers({ toFake: ["Date"], now: new Date("2026-12-23T03:00:00Z") });
    Object.assign(mocks.write, { uncertain: false, lockedByOther: false, isSaving: false });
    mocks.write.submit.mockResolvedValue({ sent: true, response: { id: NEW_CHANGE } });
    mocks.write.resend.mockResolvedValue({ sent: true, response: { id: NEW_CHANGE } });
    mocks.entriesArgs.length = 0;
});
afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.clearAllMocks();
});

describe("a row shows only the fields its action allows (C-AC62)", () => {
    it("Tambah shows date, effect, type, name, and employee types; no target day", () => {
        renderForm();
        const first = row(1);
        for (const label of ["Tanggal", "Efek", "Jenis", "Nama", "Berlaku Untuk"]) expect(within(first).getByText(label)).toBeTruthy();
        expect(within(first).queryByText("Hari")).toBeNull();
    });

    it("Ubah shows the target day and the attributes, and no date", () => {
        renderForm();
        pick(row(1), /Aksi/, "Ubah");
        const first = row(1);
        for (const label of ["Hari", "Efek", "Jenis", "Nama", "Berlaku Untuk"]) expect(within(first).getByText(label)).toBeTruthy();
        expect(within(first).queryByText("Tanggal")).toBeNull();
    });

    it("Pindah shows the target day and the new date only", () => {
        renderForm();
        pick(row(1), /Aksi/, "Pindah");
        const first = row(1);
        expect(within(first).getByText("Hari")).toBeTruthy();
        expect(within(first).getByText("Tanggal Baru")).toBeTruthy();
        for (const label of ["Efek", "Jenis", "Nama", "Berlaku Untuk"]) expect(within(first).queryByText(label)).toBeNull();
    });

    it("Hapus shows the target day only", () => {
        renderForm();
        pick(row(1), /Aksi/, "Hapus");
        const first = row(1);
        expect(within(first).getByText("Hari")).toBeTruthy();
        for (const label of ["Tanggal", "Tanggal Baru", "Efek", "Jenis", "Nama", "Berlaku Untuk"]) expect(within(first).queryByText(label)).toBeNull();
    });

    it("the entry of the day table preselects Ubah with that day", () => {
        renderForm({ calendarId: CAL, entryId: "44444444-4444-4444-8444-444444444444" });
        expect(within(row(1)).getByText("Hari")).toBeTruthy();
        expect(within(row(1)).queryByText("Tanggal")).toBeNull();
    });
});

describe("half-day times (C-AC43)", () => {
    it("Setengah Hari shows the two times, and Libur takes them away", () => {
        renderForm();
        const first = row(1);
        expect(within(first).queryByText("Jam Mulai")).toBeNull();
        pick(first, /Efek/, "Setengah Hari");
        expect(within(first).getByText("Jam Mulai")).toBeTruthy();
        expect(within(first).getByText("Jam Selesai")).toBeTruthy();
        pick(first, /Efek/, "Libur");
        expect(within(first).queryByText("Jam Mulai")).toBeNull();
    });
});

describe("rows and the limit (C-AC33)", () => {
    it("Tambah Baris adds a row and Hapus Baris removes it; the last row stays", () => {
        renderForm();
        expect(within(row(1)).getByRole("button", { name: "Hapus Baris" }).hasAttribute("disabled")).toBe(true);
        fireEvent.click(screen.getByRole("button", { name: "Tambah Baris" }));
        expect(row(2)).toBeTruthy();
        fireEvent.click(within(row(2)).getByRole("button", { name: "Hapus Baris" }));
        expect(screen.queryByRole("group", { name: "Baris 2" })).toBeNull();
    });

    it("refuses a 101st row: the button is off at 100 rows and says why", () => {
        renderForm();
        // One lookup: getByRole walks the whole DOM, and the DOM grows by a row per click (the button itself stays mounted).
        const add = screen.getByRole("button", { name: "Tambah Baris" });
        for (let n = 1; n < 100; n += 1) fireEvent.click(add);
        expect(screen.getByRole("group", { name: "Baris 100" })).toBeTruthy();
        expect(add.hasAttribute("disabled")).toBe(true);
        expect(screen.getByText(/Maksimal 100 baris/)).toBeTruthy();
    }, 60_000);
});

describe("flow preview and submit (C-AC8, C-AC4)", () => {
    it("shows the approval flow of the chosen calendar", () => {
        renderForm();
        const flow = screen.getByRole("region", { name: "Alur Persetujuan" });
        expect(within(flow).getByText(/Langkah 1/)).toBeTruthy();
        expect(within(flow).getByText(/72 jam/)).toBeTruthy();
    });

    it("refuses an empty form at the fields and sends nothing", async () => {
        renderForm();
        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));
        await waitFor(() => expect(screen.getAllByText(/wajib diisi/).length).toBeGreaterThan(0));
        expect(mocks.write.submit).not.toHaveBeenCalled();
    });

    it("sends the command without a key and opens the new request", async () => {
        renderForm();
        fillAddRow();
        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));
        await waitFor(() => expect(mocks.write.submit).toHaveBeenCalledTimes(1));
        expect(mocks.write.submit).toHaveBeenCalledWith({
            calendar_id: CAL,
            reason: "Libur Natal 2027",
            items: [{ action: "ADD", entry_date: "2026-12-28", effect: "OFF", day_type_id: DAY_TYPE, name: "Natal" }],
        });
        await waitFor(() => expect(mocks.navigate).toHaveBeenCalledWith({ to: "/calendar/changes/$id", params: { id: NEW_CHANGE } }));
    });

    it("a 422 on a begun date shows at the date field of its row (C-AC13)", async () => {
        mocks.write.submit.mockRejectedValueOnce(
            new ApiClientError(422, "begun", {
                success: false, code: "VALIDATION_ERROR", message: "begun",
                details: [{ path: "items.0.entry_date", message: "Tanggal sudah dimulai di lokasi aktif." }],
            }),
        );
        renderForm();
        fillAddRow();
        fireEvent.click(screen.getByRole("button", { name: "Ajukan" }));
        expect(await within(row(1)).findByText("Tanggal sudah dimulai di lokasi aktif.")).toBeTruthy();
        expect(mocks.navigate).not.toHaveBeenCalled();
    });
});

describe("the guard and the uncertain outcome (DS-O05, DS-M07)", () => {
    it("Batal with changes asks 'Buang perubahan?'", () => {
        renderForm();
        fireEvent.change(screen.getByRole("textbox", { name: /Alasan/ }), { target: { value: "Libur" } });
        fireEvent.click(screen.getByRole("button", { name: "Batal" }));
        expect(screen.getByRole("dialog", { name: "Buang perubahan?" })).toBeTruthy();
        expect(mocks.navigate).not.toHaveBeenCalled();
    });

    it("Batal without changes leaves at once", () => {
        renderForm();
        fireEvent.click(screen.getByRole("button", { name: "Batal" }));
        expect(mocks.navigate).toHaveBeenCalledWith({ to: "/calendar/$id", params: { id: CAL } });
    });

    it("a lost answer locks the fields and the button resends with 'Kirim Ulang', never a new submit", async () => {
        Object.assign(mocks.write, { uncertain: true });
        renderForm();
        expect(screen.getByText("Status penyimpanan belum pasti")).toBeTruthy();
        // The fields sit in a disabled fieldset: the attribute stays unset, the pseudo-class matches.
        expect(screen.getByRole("textbox", { name: /Alasan/ }).matches(":disabled")).toBe(true);
        fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));
        await waitFor(() => expect(mocks.write.resend).toHaveBeenCalledTimes(1));
        expect(mocks.write.submit).not.toHaveBeenCalled();
    });

    it("'Periksa Data' reads the data again", () => {
        Object.assign(mocks.write, { uncertain: true });
        renderForm();
        fireEvent.click(screen.getByRole("button", { name: "Periksa Data" }));
        expect(mocks.write.periksaData).toHaveBeenCalledTimes(1);
    });

    it("closing with an uncertain save asks 'Tutup tanpa memastikan status?'", () => {
        Object.assign(mocks.write, { uncertain: true });
        renderForm();
        fireEvent.click(screen.getByRole("button", { name: "Batal" }));
        expect(screen.getByRole("dialog", { name: "Tutup tanpa memastikan status?" })).toBeTruthy();
    });
});
