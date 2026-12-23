/** @vitest-environment jsdom */
// T33: the calendar side panel (calendar/ui.md → Calendar panel; C-AC1, C-AC2, C-AC50). The real panel, form wrappers,
// and schemas; fakes only for the write hook, the company lookup, and the router blocker.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseCalendarListItemDTO } from "@/lib/contract-types";

const CO = "22222222-2222-4222-8222-222222222222";

const mocks = vi.hoisted(() => ({ create: vi.fn(), update: vi.fn(), onClose: vi.fn() }));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useBlocker: () => ({ status: "idle", proceed: undefined, reset: undefined }),
}));
vi.mock("@/features/calendar/use.calendar", () => ({
    useFormCalendar: () => ({
        create: { mutateAsync: mocks.create, isPending: false },
        update: { mutateAsync: mocks.update, isPending: false },
    }),
}));
vi.mock("@/features/settings/lookup/use.lookup", () => ({
    useLookupCompanies: () => ({ data: { pages: [{ items: [{ id: CO, name: "PT Maju", code: "MJ" }] }] }, isLoading: false }),
}));

import { CalendarPanel } from "@/features/calendar/components/calendar-panel";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

const CALENDAR = {
    id: "cal-1", company: { id: CO, name: "PT Maju" }, name: "Kalender Kantor",
    is_default: false, follows_source: false, active: true, location_count: 0,
} as ResponseCalendarListItemDTO;

function renderPanel(props: { mode: "create" | "edit"; calendar?: ResponseCalendarListItemDTO }) {
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    return render(
        <QueryClientProvider client={queryClient}>
            <JotaiProvider store={createStore()}>
                <CalendarPanel open onClose={mocks.onClose} {...props} />
            </JotaiProvider>
        </QueryClientProvider>,
    );
}

const pickCompany = () => {
    fireEvent.click(screen.getByRole("combobox", { name: /Perusahaan/ }));
    fireEvent.click(screen.getByText("PT Maju", { selector: "span.font-medium" }));
};
const typeName = (value: string) => fireEvent.change(screen.getByLabelText(/Nama/), { target: { value } });
const submit = (name: string) => fireEvent.click(screen.getByRole("button", { name }));

beforeEach(() => {
    mocks.create.mockResolvedValue({ id: "cal-2" });
    mocks.update.mockResolvedValue(CALENDAR);
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("create panel (C-AC1, C-AC50)", () => {
    it("shows company, name, default, and follow-source, and no active switch", () => {
        renderPanel({ mode: "create" });
        expect(screen.getByRole("dialog", { name: "Tambah Kalender" })).toBeTruthy();
        expect(screen.getByRole("combobox", { name: /Perusahaan/ })).toBeTruthy();
        expect(screen.getByLabelText(/Nama/)).toBeTruthy();
        expect(screen.getByRole("checkbox", { name: "Kalender default" })).toBeTruthy();
        expect(screen.getByRole("checkbox", { name: "Ikuti sumber hari libur" })).toBeTruthy();
        expect(screen.queryByRole("checkbox", { name: "Aktif" })).toBeNull();
    });

    it("creates a default calendar that follows the source with the exact body (C-AC1, C-AC50)", async () => {
        renderPanel({ mode: "create" });
        pickCompany();
        typeName("Kalender Pusat");
        fireEvent.click(screen.getByRole("checkbox", { name: "Kalender default" }));
        fireEvent.click(screen.getByRole("checkbox", { name: "Ikuti sumber hari libur" }));
        submit("Tambah");

        await waitFor(() => expect(mocks.create).toHaveBeenCalledTimes(1));
        expect(mocks.create).toHaveBeenCalledWith({ company_id: CO, name: "Kalender Pusat", is_default: true, follows_source: true });
        await waitFor(() => expect(mocks.onClose).toHaveBeenCalledTimes(1));
    });

    it("an empty name is refused at the field and sends nothing", async () => {
        renderPanel({ mode: "create" });
        pickCompany();
        submit("Tambah");
        expect(await screen.findByText("Nama wajib diisi")).toBeTruthy();
        expect(mocks.create).not.toHaveBeenCalled();
    });

    it("409 NAME_TAKEN shows the message at the name field and keeps the panel open (C-AC1)", async () => {
        mocks.create.mockRejectedValueOnce(new ApiClientError(409, "taken", { success: false, code: "NAME_TAKEN", message: "taken" }));
        renderPanel({ mode: "create" });
        pickCompany();
        typeName("Kalender Pusat");
        submit("Tambah");
        expect(await screen.findByText("Nama kalender sudah dipakai.")).toBeTruthy();
        expect(mocks.onClose).not.toHaveBeenCalled();
    });

    it("409 DEFAULT_EXISTS shows the message at the default field (C-AC1)", async () => {
        mocks.create.mockRejectedValueOnce(new ApiClientError(409, "exists", { success: false, code: "DEFAULT_EXISTS", message: "exists" }));
        renderPanel({ mode: "create" });
        pickCompany();
        typeName("Kalender Pusat");
        fireEvent.click(screen.getByRole("checkbox", { name: "Kalender default" }));
        submit("Tambah");
        expect(await screen.findByText("Perusahaan sudah punya kalender default.")).toBeTruthy();
        expect(mocks.onClose).not.toHaveBeenCalled();
    });
});

describe("edit panel (C-AC2, C-AC50)", () => {
    it("has no company field, shows the active switch, and keeps Simpan off until a field changes", () => {
        renderPanel({ mode: "edit", calendar: CALENDAR });
        expect(screen.getByRole("dialog", { name: "Ubah Kalender" })).toBeTruthy();
        expect(screen.queryByRole("combobox", { name: /Perusahaan/ })).toBeNull();
        expect(screen.getByRole("checkbox", { name: "Aktif" })).toBeTruthy();
        expect((screen.getByRole("button", { name: "Simpan" }) as HTMLButtonElement).disabled).toBe(true);
    });

    it("patches only the changed fields (C-AC50)", async () => {
        renderPanel({ mode: "edit", calendar: CALENDAR });
        fireEvent.click(screen.getByRole("checkbox", { name: "Ikuti sumber hari libur" }));
        submit("Simpan");
        await waitFor(() => expect(mocks.update).toHaveBeenCalledTimes(1));
        expect(mocks.update).toHaveBeenCalledWith({ id: "cal-1", body: { follows_source: true } });
    });

    it("409 CALENDAR_IN_USE on deactivation shows the refusal inside the panel (C-AC2)", async () => {
        mocks.update.mockRejectedValueOnce(new ApiClientError(409, "in use", { success: false, code: "CALENDAR_IN_USE", message: "in use" }));
        renderPanel({ mode: "edit", calendar: { ...CALENDAR, is_default: true } });
        fireEvent.click(screen.getByRole("checkbox", { name: "Aktif" }));
        submit("Simpan");
        expect(
            await screen.findByText("Kalender masih dipakai. Lepas lokasi atau pilih kalender default lain dulu."),
        ).toBeTruthy();
        expect(mocks.onClose).not.toHaveBeenCalled();
    });
});

describe("unsaved changes guard (DS-O05)", () => {
    it("Batal with a change asks Buang perubahan? and closes only after Buang", async () => {
        renderPanel({ mode: "edit", calendar: CALENDAR });
        typeName("Kalender Baru");
        fireEvent.click(screen.getByRole("button", { name: "Batal" }));
        expect(await screen.findByText("Buang perubahan?")).toBeTruthy();
        expect(mocks.onClose).not.toHaveBeenCalled();
        fireEvent.click(screen.getByRole("button", { name: "Buang" }));
        await waitFor(() => expect(mocks.onClose).toHaveBeenCalledTimes(1));
    });

    it("Batal without a change closes at once", () => {
        renderPanel({ mode: "edit", calendar: CALENDAR });
        fireEvent.click(screen.getByRole("button", { name: "Batal" }));
        expect(mocks.onClose).toHaveBeenCalledTimes(1);
    });
});
