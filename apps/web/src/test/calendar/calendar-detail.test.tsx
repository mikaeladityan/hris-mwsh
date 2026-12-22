/** @vitest-environment jsdom */
// T34: the calendar detail `/calendar/$id` (calendar/ui.md → Detail; C-AC8, C-AC16, C-AC19, C-AC41, C-AC44). The real
// page, day table, and location table; fakes only for the read hooks, the two panels, the router link, and the page title.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseCalendarAssignmentDTO, ResponseCalendarDTO, ResponseCalendarEntryDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";

const mocks = vi.hoisted(() => ({
    detail: { data: undefined as unknown, isLoading: false, isError: false, error: null as unknown, refetch: vi.fn() },
    entries: { data: undefined as unknown, isLoading: false, isFetching: false, isError: false, refetch: vi.fn() },
    assignments: { data: undefined as unknown, isLoading: false, isError: false, refetch: vi.fn() },
    entriesArgs: [] as unknown[][],
    onTabChange: vi.fn(),
    onYearChange: vi.fn(),
    onIncludeCancelledChange: vi.fn(),
    locationPanel: [] as Array<Record<string, unknown>>,
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    // Forwards the rest props: `asChild` parents (Button, DropdownMenuItem) hand their class and role to the link.
    Link: ({ to, params, search, children, ...rest }: { to: string; params?: { id?: string }; search?: Record<string, string>; children: ReactNode }) => {
        const path = params?.id ? to.replace("$id", params.id) : to;
        const query = search ? `?${new URLSearchParams(search).toString()}` : "";
        return createElement("a", { ...rest, href: `${path}${query}` }, children);
    },
    notFound: () => ({ isNotFound: true }),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/calendar/use.calendar", () => ({
    useCalendarDetail: () => mocks.detail,
    useCalendarEntries: (...args: unknown[]) => {
        mocks.entriesArgs.push(args);
        return mocks.entries;
    },
    useCalendarAssignments: () => mocks.assignments,
}));
vi.mock("@/features/calendar/components/calendar-panel", () => ({
    CalendarPanel: (props: Record<string, unknown>) => (props.open ? createElement("div", { role: "dialog", "aria-label": "Panel Kalender" }) : null),
}));
vi.mock("@/features/calendar/components/location-panel", () => ({
    LocationPanel: (props: Record<string, unknown>) => {
        mocks.locationPanel.push(props);
        return props.open ? createElement("div", { role: "dialog", "aria-label": "Panel Lokasi" }) : null;
    },
}));

import { CalendarDetail } from "@/features/calendar/components/calendar-detail";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

const CAL = "11111111-1111-4111-8111-111111111111";
const CHANGE_A = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa";
const CHANGE_B = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb";

const calendar = (patch: Partial<ResponseCalendarDTO> = {}): ResponseCalendarDTO => ({
    id: CAL, company: { id: "co-1", name: "PT Maju" }, name: "Kalender Kantor", is_default: true, follows_source: true,
    active: true, location_count: 1, last_sync_at: "2026-12-14T03:00:00.000Z",
    approval_flow: {
        workflow_version_id: "wf-1",
        steps: [
            { step_order: 1, approver_permission: "calendar:approve", escalation_permission: "company:access:all", time_limit_hours: 72 },
        ],
        warnings: [],
    },
    ...patch,
});

const entry = (patch: Partial<ResponseCalendarEntryDTO>): ResponseCalendarEntryDTO => ({
    id: "e-1", entry_date: "2027-12-25", effect: "OFF", work_from: null, work_until: null,
    day_type: { id: "dt-1", code: "HOLIDAY_NATIONAL", name: "Libur Nasional" }, name: "Natal", employee_types: [],
    status: "LIVE", origin: "SOURCE", moved_from_entry_id: null, replaces_entry_id: null,
    created_by_change_id: CHANGE_A, cancelled_by_change_id: null, ...patch,
});

const assignment = (patch: Partial<ResponseCalendarAssignmentDTO> = {}): ResponseCalendarAssignmentDTO => ({
    id: "as-1", calendar_id: CAL, location: { id: "loc-1", name: "Mall Pusat", time_zone: "Asia/Jakarta" },
    start_date: "2027-01-01", end_date: null, status: "ACTIVE", ...patch,
});

function renderDetail(props: { tab?: "hari" | "lokasi"; includeCancelled?: boolean; permissions?: string[] } = {}) {
    const store = createStore();
    store.set(currentUserAtom, {
        id: "me", email: "me@example.test", status: "ACTIVE", role: "hr",
        permissions: props.permissions ?? [PERMISSIONS.calendar.read, PERMISSIONS.calendar.manage],
        profile: { first_name: "Me", last_name: null, photo: null },
    });
    return render(
        <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
            <JotaiProvider store={store}>
                <CalendarDetail
                    id={CAL}
                    tab={props.tab ?? "hari"}
                    year={2027}
                    includeCancelled={props.includeCancelled ?? false}
                    onTabChange={mocks.onTabChange}
                    onYearChange={mocks.onYearChange}
                    onIncludeCancelledChange={mocks.onIncludeCancelledChange}
                />
            </JotaiProvider>
        </QueryClientProvider>,
    );
}

beforeEach(() => {
    Object.assign(mocks.detail, { data: calendar(), isError: false, error: null });
    Object.assign(mocks.entries, { data: { items: [entry({})] }, isLoading: false, isError: false });
    Object.assign(mocks.assignments, { data: { items: [assignment()] }, isLoading: false, isError: false });
    mocks.entriesArgs.length = 0;
    mocks.locationPanel.length = 0;
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("header and key facts (C-AC8)", () => {
    it("has one h1 with the calendar name and the status, and the key facts", () => {
        renderDetail();
        expect(screen.getAllByRole("heading", { level: 1 }).map((h) => h.textContent)).toEqual(["Kalender Kantor"]);
        expect(screen.getAllByText("Aktif").length).toBeGreaterThan(0);
        expect(screen.getByText("PT Maju")).toBeTruthy();
    });

    it("shows the approval flow with the approver label and the time limit (C-AC8)", () => {
        renderDetail();
        const flow = screen.getByRole("region", { name: "Alur Persetujuan" });
        expect(within(flow).getByText(/Langkah 1/)).toBeTruthy();
        expect(within(flow).getByText(/Setujui atau tolak permintaan perubahan kalender/)).toBeTruthy();
        expect(within(flow).getByText(/72 jam/)).toBeTruthy();
    });

    it("warns when a step has no active holder (C-AC8)", () => {
        Object.assign(mocks.detail, {
            data: calendar({ approval_flow: { workflow_version_id: "wf-1", steps: [], warnings: [{ code: "NO_ACTIVE_HOLDER", step_order: 2 }] } }),
        });
        renderDetail();
        expect(screen.getByText(/Langkah 2 belum punya penyetuju aktif/)).toBeTruthy();
    });

    it("a missing or out-of-scope calendar is the not-found page (C-AC26 screen part)", () => {
        Object.assign(mocks.detail, { data: undefined, isError: true, error: new ApiClientError(404, "not found", null) });
        expect(() => renderDetail()).toThrow();
    });
});

describe("one primary action, on both tabs (C-AC19)", () => {
    it.each(["hari", "lokasi"] as const)("tab %s: Ajukan Perubahan is the only primary button and links to the form", (tab) => {
        renderDetail({ tab });
        const primary = screen.getByRole("link", { name: "Ajukan Perubahan" });
        expect(primary.getAttribute("href")).toBe(`/calendar/changes/new?calendar_id=${CAL}`);
        expect(primary.className).toContain("bg-primary");
        // Every other control is secondary or a menu trigger: no second filled button (DS-B01).
        const filled = screen.getAllByRole("button").filter((button) => /(^|\s)bg-primary(\s|$)/.test(button.className));
        expect(filled).toEqual([]);
    });

    it("Tautkan Lokasi is a secondary button on the tab Lokasi only (C-AC19)", () => {
        renderDetail({ tab: "hari" });
        expect(screen.queryByRole("button", { name: "Tautkan Lokasi" })).toBeNull();
        cleanup();
        renderDetail({ tab: "lokasi" });
        const link = screen.getByRole("button", { name: "Tautkan Lokasi" });
        expect(link.className).toContain("bg-background");
        fireEvent.click(link);
        expect(screen.getByRole("dialog", { name: "Panel Lokasi" })).toBeTruthy();
    });

    it("a reader sees no action, no row menu, and no Ubah", () => {
        renderDetail({ permissions: [PERMISSIONS.calendar.read] });
        expect(screen.queryByRole("link", { name: "Ajukan Perubahan" })).toBeNull();
        expect(screen.queryByRole("button", { name: "Ubah" })).toBeNull();
        expect(screen.queryByRole("button", { name: "Aksi" })).toBeNull();
    });
});

describe("day table (C-AC16, C-AC41, C-AC44)", () => {
    it("asks the entries of the whole year and holds the year in the URL callbacks", () => {
        renderDetail();
        expect(mocks.entriesArgs.at(-1)).toEqual([CAL, { from: "2027-01-01", to: "2027-12-31", include_cancelled: false }]);
    });

    it("has the columns of ui.md and no source-value column (C-AC41)", () => {
        renderDetail();
        const headers = screen.getAllByRole("columnheader").map((header) => header.textContent);
        expect(headers).toEqual(expect.arrayContaining(["Tanggal", "Hari", "Efek", "Jenis", "Nama", "Jam", "Berlaku Untuk", "Asal", "Status", "Perubahan"]));
        expect(headers.join(" ")).not.toMatch(/sumber nilai|nilai sumber|nilai asli/i);
    });

    it("shows the effective value and links 'Lihat Perubahan' to the creating request (C-AC41)", () => {
        renderDetail();
        const row = screen.getByRole("row", { name: /Natal/ });
        expect(within(row).getByText("Libur Nasional")).toBeTruthy();
        expect(within(row).getByText("Libur")).toBeTruthy();
        expect(within(row).getByText("Sumber")).toBeTruthy();
        expect(within(row).getByText("Semua")).toBeTruthy();
        expect(within(row).getByRole("link", { name: "Lihat Perubahan" }).getAttribute("href")).toBe(`/calendar/changes/${CHANGE_A}`);
    });

    it("a HALF day shows its times (C-AC44 screen value) and an OFF day shows none", () => {
        Object.assign(mocks.entries, {
            data: {
                items: [
                    entry({ id: "e-2", name: "Malam Tahun Baru", effect: "HALF", work_from: "08:00", work_until: "12:00" }),
                    entry({ id: "e-3", name: "Natal", effect: "OFF" }),
                ],
            },
        });
        renderDetail();
        expect(within(screen.getByRole("row", { name: /Malam Tahun Baru/ })).getByText("08:00–12:00")).toBeTruthy();
        expect(within(screen.getByRole("row", { name: /Natal/ })).queryByText(/\d{2}:\d{2}/)).toBeNull();
    });

    it("a cancelled row shows its status and links the cancelling request (C-AC16)", () => {
        Object.assign(mocks.entries, {
            data: { items: [entry({ id: "e-4", name: "Hari Lama", status: "CANCELLED", cancelled_by_change_id: CHANGE_B })] },
        });
        renderDetail({ includeCancelled: true });
        const row = screen.getByRole("row", { name: /Hari Lama/ });
        expect(within(row).getByText("Dibatalkan")).toBeTruthy();
        const hrefs = within(row).getAllByRole("link").map((link) => link.getAttribute("href"));
        expect(hrefs).toEqual([`/calendar/changes/${CHANGE_A}`, `/calendar/changes/${CHANGE_B}`]);
    });

    it("the switch 'Tampilkan yang dibatalkan' reports the new value (C-AC16)", () => {
        renderDetail();
        fireEvent.click(screen.getByRole("switch", { name: "Tampilkan yang dibatalkan" }));
        expect(mocks.onIncludeCancelledChange).toHaveBeenCalledWith(true);
    });

    it("an empty year shows the message with the action for a maker", () => {
        Object.assign(mocks.entries, { data: { items: [] } });
        renderDetail();
        expect(screen.getByText("Belum ada hari pada tahun 2027.")).toBeTruthy();
    });

    it("the row menu 'Ajukan Perubahan' opens the form with the entry selected (C-AC41)", () => {
        renderDetail();
        fireEvent.pointerDown(screen.getByRole("button", { name: "Aksi" }), { button: 0, ctrlKey: false });
        expect(screen.getByRole("menuitem", { name: "Ajukan Perubahan" }).closest("a")?.getAttribute("href")).toBe(
            `/calendar/changes/new?calendar_id=${CAL}&entry_id=e-1`,
        );
    });
});

describe("tab Lokasi (C-AC19)", () => {
    it("lists the location, time zone, period, and status", () => {
        renderDetail({ tab: "lokasi" });
        const row = screen.getByRole("row", { name: /Mall Pusat/ });
        expect(within(row).getByText("Asia/Jakarta")).toBeTruthy();
        expect(within(row).getByText(/01\/01\/2027/)).toBeTruthy();
        expect(within(row).getByText("Berlaku")).toBeTruthy();
    });

    it("shows the empty state with the action", () => {
        Object.assign(mocks.assignments, { data: { items: [] } });
        renderDetail({ tab: "lokasi" });
        expect(screen.getByText("Belum ada lokasi yang memakai kalender ini.")).toBeTruthy();
    });

    it("the tabs report the change to the URL", () => {
        renderDetail({ tab: "hari" });
        fireEvent.mouseDown(screen.getByRole("tab", { name: "Lokasi" }));
        fireEvent.click(screen.getByRole("tab", { name: "Lokasi" }));
        expect(mocks.onTabChange).toHaveBeenCalledWith("lokasi");
    });
});
