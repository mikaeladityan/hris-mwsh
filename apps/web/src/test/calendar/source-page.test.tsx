/** @vitest-environment jsdom */
// T37: the page `/calendar/source` (calendar/ui.md → Source page; C-AC34, C-AC40, C-AC45, C-AC51, C-AC52). The real page,
// tables, tabs, and alerts; fakes only for the data hooks and the router (the CSV import page has its own tests in `source-import/`).
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createElement, type ReactNode } from "react";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseCalendarSourceRunDTO, ResponseCalendarSourceStatusDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";

const mocks = vi.hoisted(() => ({
    navigate: vi.fn(),
    table: { tab: "status", year: 2027, setTab: vi.fn(), setYear: vi.fn() },
    status: { data: undefined as unknown, isError: false, refetch: vi.fn() },
    runs: { data: undefined as unknown, isLoading: false, isError: false, refetch: vi.fn() },
    days: { data: undefined as unknown, isLoading: false, isError: false, refetch: vi.fn() },
    startRun: vi.fn(),
}));

// The retry state (TableLoadError → RouteError) holds a Link to the home page.
vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, children }: { to: string; children: ReactNode }) => createElement("a", { href: to }, children),
    useNavigate: () => mocks.navigate,
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/calendar/use.calendar", () => ({
    useCalendarSourceTableState: () => mocks.table,
    useSourceStatus: () => mocks.status,
    useSourceRuns: () => mocks.runs,
    useSourceDays: () => mocks.days,
    useActionSourceRun: () => ({ start: { mutateAsync: mocks.startRun, isPending: false } }),
}));

import { SourcePage } from "@/features/calendar/components/source-page";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

const STATUS = (patch: Partial<ResponseCalendarSourceStatusDTO> = {}): ResponseCalendarSourceStatusDTO => ({
    enabled: true, configured: true, source_host: "libur.example.test",
    last_success_at: "2026-12-20T03:00:00.000Z", last_failure: null, next_run_at: "2026-12-27T03:00:00.000Z", ...patch,
});
const RUN = (patch: Partial<ResponseCalendarSourceRunDTO> = {}): ResponseCalendarSourceRunDTO => ({
    id: "11111111-1111-4111-8111-111111111111", kind: "API", trigger: "SCHEDULE", status: "SUCCEEDED",
    started_at: "2026-12-20T03:00:00.000Z", finished_at: "2026-12-20T03:00:05.000Z",
    rows_fetched: 32, requests_created: 2, skipped_overrides: 1, skipped_past: 3, error_code: null, ...patch,
});

function renderPage(permissions: string[] = [PERMISSIONS.calendar.read, PERMISSIONS.calendar.manage]) {
    const store = createStore();
    store.set(currentUserAtom, {
        id: "me", email: "me@example.test", status: "ACTIVE", role: "hr", permissions,
        profile: { first_name: "Me", last_name: null, photo: null },
    });
    return render(
        <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
            <JotaiProvider store={store}>
                <SourcePage />
            </JotaiProvider>
        </QueryClientProvider>,
    );
}

beforeEach(() => {
    Object.assign(mocks.table, { tab: "status", year: 2027 });
    Object.assign(mocks.status, { data: STATUS(), isError: false });
    Object.assign(mocks.runs, { data: { items: [RUN()] }, isLoading: false, isError: false });
    Object.assign(mocks.days, { data: { items: [] }, isLoading: false, isError: false });
    mocks.startRun.mockReset();
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("SourcePage: status and alerts", () => {
    it("C-AC52 shows the last success and the last failure, and the alert 'Data lama tetap dipakai' while the failure is newer", () => {
        Object.assign(mocks.status, {
            data: STATUS({ last_failure: { at: "2026-12-21T03:00:00.000Z", error_code: "SOURCE_TIMEOUT", message: "Timeout" } }),
        });
        renderPage();
        expect(screen.getByText("Sinkron terakhir gagal. Data lama tetap dipakai.")).toBeTruthy();
        const facts = screen.getByLabelText("Ringkasan Sumber");
        expect(within(facts).getByText(/SOURCE_TIMEOUT/)).toBeTruthy();
        expect(within(facts).getByText("libur.example.test")).toBeTruthy();
    });

    it("C-AC52 shows no failure alert when a later success replaced the failure", () => {
        Object.assign(mocks.status, {
            data: STATUS({ last_failure: { at: "2026-12-19T03:00:00.000Z", error_code: "SOURCE_TIMEOUT", message: "Timeout" } }),
        });
        renderPage();
        expect(screen.queryByText("Sinkron terakhir gagal. Data lama tetap dipakai.")).toBeNull();
    });

    it("C-AC45 shows the kill-switch alert and disables Sinkronkan with its reason", () => {
        Object.assign(mocks.status, { data: STATUS({ enabled: false }) });
        renderPage();
        expect(screen.getByText("Sinkronisasi dimatikan di Pengaturan.")).toBeTruthy();
        expect((screen.getByRole("button", { name: "Sinkronkan" }) as HTMLButtonElement).disabled).toBe(true);
        expect(screen.getByText("Sinkronisasi dimatikan atau alamat sumber belum diatur.")).toBeTruthy();
    });

    it("C-AC45 disables Sinkronkan when the source host is not configured", () => {
        Object.assign(mocks.status, { data: STATUS({ configured: false, source_host: null }) });
        renderPage();
        expect((screen.getByRole("button", { name: "Sinkronkan" }) as HTMLButtonElement).disabled).toBe(true);
        expect(screen.getByText("Alamat sumber belum diatur. Hubungi administrator sistem.")).toBeTruthy();
    });

    it("hides Sinkronkan and the menu from a user without calendar:manage", () => {
        renderPage([PERMISSIONS.calendar.read]);
        expect(screen.queryByRole("button", { name: "Sinkronkan" })).toBeNull();
        expect(screen.queryByRole("button", { name: "Lainnya" })).toBeNull();
    });
});

describe("SourcePage: run table", () => {
    it("C-AC40 shows the counts of a run in its row", () => {
        renderPage();
        const table = screen.getByRole("table");
        const row = within(table).getByText("Berhasil").closest("tr") as HTMLElement;
        expect(within(row).getByText("Terjadwal")).toBeTruthy();
        expect(within(row).getByText("32")).toBeTruthy();
        expect(within(row).getByText("2")).toBeTruthy();
        expect(within(row).getByText("1 diubah manual · 3 sudah lewat")).toBeTruthy();
    });

    it("C-AC51 says that the table updates itself while the newest run is RUNNING", () => {
        Object.assign(mocks.runs, { data: { items: [RUN({ status: "RUNNING", finished_at: null })] } });
        renderPage();
        expect(screen.getByText("Sinkronisasi sedang berjalan. Tabel diperbarui otomatis.")).toBeTruthy();
        expect(screen.getByText("Berjalan")).toBeTruthy();
    });

    it("shows 'Belum ada sinkronisasi.' for an empty list", () => {
        Object.assign(mocks.runs, { data: { items: [] } });
        renderPage();
        expect(screen.getByText("Belum ada sinkronisasi.")).toBeTruthy();
    });

    it("shows the retry state when the runs fail to load", () => {
        Object.assign(mocks.runs, { isError: true, data: undefined });
        renderPage();
        fireEvent.click(screen.getByRole("button", { name: /coba lagi/i }));
        expect(mocks.runs.refetch).toHaveBeenCalledTimes(1);
    });
});

describe("SourcePage: Sinkronkan", () => {
    it("C-AC51 starts one run when Sinkronkan is pressed", async () => {
        mocks.startRun.mockResolvedValue(RUN({ status: "QUEUED" }));
        renderPage();
        fireEvent.click(screen.getByRole("button", { name: "Sinkronkan" }));
        await waitFor(() => expect(mocks.startRun).toHaveBeenCalledTimes(1));
    });

    it("C-AC51 shows an alert for 409 SYNC_RUNNING", async () => {
        mocks.startRun.mockRejectedValue(new ApiClientError(409, "Run aktif", { code: "SYNC_RUNNING" }));
        renderPage();
        fireEvent.click(screen.getByRole("button", { name: "Sinkronkan" }));
        expect(await screen.findByText("Sinkronisasi sedang berjalan. Tunggu sampai selesai.")).toBeTruthy();
    });

    it("C-AC45 shows an alert for 409 SYNC_DISABLED", async () => {
        mocks.startRun.mockRejectedValue(new ApiClientError(409, "Mati", { code: "SYNC_DISABLED" }));
        renderPage();
        fireEvent.click(screen.getByRole("button", { name: "Sinkronkan" }));
        // The status alert and the refused-press alert show the same text; the press alert is the second one.
        await waitFor(() => expect(screen.getAllByText("Sinkronisasi dimatikan di Pengaturan.").length).toBeGreaterThan(0));
    });
});

describe("SourcePage: CSV import page and source days", () => {
    it("C-AC90 opens the import page from the menu Lainnya and has no side panel", async () => {
        renderPage();
        fireEvent.pointerDown(screen.getByRole("button", { name: "Lainnya" }), { button: 0, ctrlKey: false });
        fireEvent.click(await screen.findByText("Unggah CSV SKB"));
        expect(mocks.navigate).toHaveBeenCalledWith({ to: "/calendar/source/import" });
        expect(screen.queryByRole("dialog")).toBeNull();
    });

    it("C-AC34 lists the source days of the year with their kind and name", () => {
        Object.assign(mocks.table, { tab: "data" });
        Object.assign(mocks.days, {
            data: {
                items: [
                    { source_date: "2027-01-01", day_kind: "NATIONAL_HOLIDAY", name: "Tahun Baru", run_finished_at: "2026-12-20T03:00:05.000Z" },
                    { source_date: "2027-03-12", day_kind: "COLLECTIVE_LEAVE", name: "Cuti Bersama Nyepi", run_finished_at: "2026-12-20T03:00:05.000Z" },
                ],
            },
        });
        renderPage();
        expect(screen.getByText("01/01/2027")).toBeTruthy();
        expect(screen.getByText("Libur Nasional")).toBeTruthy();
        expect(screen.getByText("Cuti Bersama")).toBeTruthy();
        expect(screen.getByText("Cuti Bersama Nyepi")).toBeTruthy();
    });

    it("C-AC34 shows an empty state for a year without source data", () => {
        Object.assign(mocks.table, { tab: "data" });
        renderPage();
        expect(screen.getByText("Belum ada data sumber untuk tahun 2027.")).toBeTruthy();
    });

    it("C-AC34 writes the tab to the URL state", () => {
        renderPage();
        fireEvent.mouseDown(screen.getByRole("tab", { name: "Data Sumber" }));
        fireEvent.click(screen.getByRole("tab", { name: "Data Sumber" }));
        expect(mocks.table.setTab).toHaveBeenCalledWith("data");
    });
});
