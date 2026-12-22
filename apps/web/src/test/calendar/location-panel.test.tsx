/** @vitest-environment jsdom */
// T34: the location panel "Tautkan Lokasi" (calendar/ui.md → Location panel; C-AC19, C-AC20, C-AC21). The real panel, form
// wrappers, and schema; fakes only for the write hook, the location lookup, and the router blocker.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";

const CAL = "11111111-1111-4111-8111-111111111111";
const LOC = "33333333-3333-4333-8333-333333333333";
const CO = "22222222-2222-4222-8222-222222222222";

const mocks = vi.hoisted(() => ({ link: vi.fn(), onClose: vi.fn(), locationFilters: [] as unknown[] }));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useBlocker: () => ({ status: "idle", proceed: undefined, reset: undefined }),
}));
vi.mock("@/features/calendar/use.calendar", () => ({
    useFormCalendar: () => ({ linkLocation: { mutateAsync: mocks.link, isPending: false } }),
}));
vi.mock("@/features/settings/lookup/use.lookup", () => ({
    useLookupLocations: (filters: unknown) => {
        mocks.locationFilters.push(filters);
        return { data: { pages: [{ items: [{ id: LOC, name: "Mall Pusat", code: "MP", company: { id: CO, name: "PT Maju" } }] }] }, isLoading: false };
    },
}));

import { LocationPanel } from "@/features/calendar/components/location-panel";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

function renderPanel() {
    return render(
        <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
            <JotaiProvider store={createStore()}>
                <LocationPanel open calendarId={CAL} companyId={CO} onClose={mocks.onClose} />
            </JotaiProvider>
        </QueryClientProvider>,
    );
}

const pickLocation = () => {
    fireEvent.click(screen.getByRole("combobox", { name: /Lokasi/ }));
    fireEvent.click(screen.getByText("Mall Pusat", { selector: "span.font-medium" }));
};
const pickDay = (day: string) => {
    fireEvent.click(screen.getByRole("button", { name: /Tanggal Mulai/ }));
    fireEvent.click(screen.getAllByRole("gridcell").map((cell) => cell.querySelector("button")).find((b) => b?.textContent === day)!);
};

beforeEach(() => {
    vi.useFakeTimers({ toFake: ["Date"], now: new Date("2026-12-23T03:00:00Z") });
    mocks.link.mockResolvedValue({ id: "as-1" });
    mocks.locationFilters.length = 0;
});
afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.clearAllMocks();
});

describe("location panel (C-AC19)", () => {
    it("has the two fields and the one primary action 'Tambahkan'", () => {
        renderPanel();
        expect(screen.getByRole("dialog", { name: "Tautkan Lokasi" })).toBeTruthy();
        expect(screen.getByRole("combobox", { name: /Lokasi/ })).toBeTruthy();
        expect(screen.getByRole("button", { name: /Tanggal Mulai/ })).toBeTruthy();
        expect(screen.getByRole("button", { name: "Tambahkan" })).toBeTruthy();
    });

    it("loads only the locations of the calendar company (C-AC20)", () => {
        renderPanel();
        expect(mocks.locationFilters.at(-1)).toEqual({ company_id: CO });
    });

    it("posts the calendar, the location, and the start date, then closes (C-AC19)", async () => {
        renderPanel();
        pickLocation();
        pickDay("28");
        fireEvent.click(screen.getByRole("button", { name: "Tambahkan" }));
        await waitFor(() => expect(mocks.link).toHaveBeenCalledTimes(1));
        expect(mocks.link).toHaveBeenCalledWith({ calendar_id: CAL, location_id: LOC, start_date: "2026-12-28" });
        await waitFor(() => expect(mocks.onClose).toHaveBeenCalledTimes(1));
    });

    it("an empty form is refused at the fields and sends nothing", async () => {
        renderPanel();
        fireEvent.click(screen.getByRole("button", { name: "Tambahkan" }));
        await waitFor(() => expect(screen.getAllByRole("alert").length).toBeGreaterThan(0));
        expect(mocks.link).not.toHaveBeenCalled();
    });
});

describe("server errors stay at the field (C-AC19, C-AC20, C-AC21)", () => {
    it("422 on location_id (company mismatch) shows at the location field (C-AC20)", async () => {
        mocks.link.mockRejectedValueOnce(
            new ApiClientError(422, "mismatch", { success: false, code: "VALIDATION_ERROR", message: "mismatch", details: [{ path: "location_id", message: "Lokasi harus dari perusahaan yang sama dengan kalender." }] }),
        );
        renderPanel();
        pickLocation();
        pickDay("28");
        fireEvent.click(screen.getByRole("button", { name: "Tambahkan" }));
        expect(await screen.findByText("Lokasi harus dari perusahaan yang sama dengan kalender.")).toBeTruthy();
        expect(mocks.onClose).not.toHaveBeenCalled();
    });

    it("422 on start_date (a begun date) shows at the date field (C-AC21)", async () => {
        mocks.link.mockRejectedValueOnce(
            new ApiClientError(422, "begun", { success: false, code: "VALIDATION_ERROR", message: "begun", details: [{ path: "start_date", message: "Tanggal mulai harus setelah hari ini." }] }),
        );
        renderPanel();
        pickLocation();
        pickDay("28");
        fireEvent.click(screen.getByRole("button", { name: "Tambahkan" }));
        expect(await screen.findByText("Tanggal mulai harus setelah hari ini.")).toBeTruthy();
    });

    it("409 ASSIGNMENT_OVERLAP shows an alert in the panel (C-AC19)", async () => {
        mocks.link.mockRejectedValueOnce(new ApiClientError(409, "overlap", { success: false, code: "ASSIGNMENT_OVERLAP", message: "overlap" }));
        renderPanel();
        pickLocation();
        pickDay("28");
        fireEvent.click(screen.getByRole("button", { name: "Tambahkan" }));
        expect(await screen.findByText("Lokasi sudah punya kalender di periode ini.")).toBeTruthy();
        expect(mocks.onClose).not.toHaveBeenCalled();
    });
});
