/** @vitest-environment jsdom */
// T35: the request detail `/calendar/changes/$id` and its decision dialogs (calendar/ui.md → Page `/calendar/changes/$id`,
// Dialogs; C-AC4, C-AC10, C-AC14, C-AC37, C-AC41, C-AC54, C-AC60, C-AC65, C-AC68). The real page, tables, and dialogs;
// fakes only for the read hook, the three actions, the employee-type lookup, the router link, and the page title.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseCalendarChangeDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";

const mocks = vi.hoisted(() => ({
    change: { data: undefined as unknown, isLoading: false, isError: false, error: null as unknown, refetch: vi.fn() },
    approve: vi.fn(),
    reject: vi.fn(),
    cancel: vi.fn(),
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, params, children, ...rest }: { to: string; params?: { id?: string }; children: ReactNode }) =>
        createElement("a", { ...rest, href: params?.id ? to.replace("$id", params.id) : to }, children),
    notFound: () => ({ isNotFound: true }),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/calendar/use.calendar", () => ({
    useCalendarChange: () => mocks.change,
    useActionCalendarChange: () => ({
        approve: { mutateAsync: mocks.approve, isPending: false },
        reject: { mutateAsync: mocks.reject, isPending: false },
        cancel: { mutateAsync: mocks.cancel, isPending: false },
    }),
}));
vi.mock("@/features/settings/lookup/use.lookup", () => ({
    useLookupReferenceItems: () => ({ data: { pages: [{ items: [{ id: "et-1", name: "Karyawan Tetap", code: "TETAP" }] }] }, isLoading: false }),
}));

import { ChangeDetail } from "@/features/calendar/components/change-detail";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

const CHANGE = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa";
const change = (patch: Partial<ResponseCalendarChangeDTO> = {}): ResponseCalendarChangeDTO => ({
    id: CHANGE, calendar: { id: "cal-1", name: "Kalender Kantor" }, maker: { id: "u-maker", name: "Budi" }, origin: "MANUAL",
    submitted_at: "2026-12-20T03:00:00.000Z", item_count: 2, current_step: 1, status: "PENDING",
    reason: "Libur Natal 2027", proposer: { id: "u-maker", name: "Budi" }, decider: null, decided_at: null, source_run: null,
    items: [
        {
            seq: 1, action: "ADD", entry_id: null, entry_date: "2027-12-25", effect: "OFF", work_from: null, work_until: null,
            day_type: { id: "dt-1", code: "HOLIDAY_NATIONAL", name: "Libur Nasional" }, name: "Natal", employee_type_ids: ["et-1"],
            result: null, entry: null,
        },
        {
            seq: 2, action: "CHANGE", entry_id: "e-9", entry_date: null, effect: "WORK", work_from: null, work_until: null,
            day_type: null, name: null, employee_type_ids: [], result: null,
            entry: {
                id: "e-9", entry_date: "2027-03-11", effect: "OFF", work_from: null, work_until: null,
                day_type: { id: "dt-1", code: "HOLIDAY_NATIONAL", name: "Libur Nasional" }, name: "Nyepi", status: "LIVE", origin: "SOURCE",
                source: { date: "2027-03-11", name: "Hari Raya Nyepi", day_kind: "NATIONAL_HOLIDAY" },
            },
        },
    ],
    steps: [
        { step_order: 1, approver_permission: "calendar:approve", status: "WAITING", due_at: "2026-12-23T03:00:00.000Z", decided_by: null, decided_at: null, reason: null },
    ],
    can_decide: true,
    ...patch,
});

function renderDetail(permissions: string[] = [PERMISSIONS.calendar.read, PERMISSIONS.calendar.approve], userId = "me") {
    const store = createStore();
    store.set(currentUserAtom, {
        id: userId, email: "me@example.test", status: "ACTIVE", role: "hr", permissions,
        profile: { first_name: "Me", last_name: null, photo: null },
    });
    return render(
        <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
            <JotaiProvider store={store}>
                <ChangeDetail id={CHANGE} />
            </JotaiProvider>
        </QueryClientProvider>,
    );
}

beforeEach(() => {
    Object.assign(mocks.change, { data: change(), isError: false, error: null });
    mocks.approve.mockResolvedValue({});
    mocks.reject.mockResolvedValue({});
    mocks.cancel.mockResolvedValue({});
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("key facts, items, and steps (C-AC4, C-AC37)", () => {
    it("has one h1 with the calendar name, the status, and the five key facts", () => {
        renderDetail();
        expect(screen.getAllByRole("heading", { level: 1 }).map((h) => h.textContent)).toEqual(["Perubahan Kalender — Kalender Kantor"]);
        const facts = screen.getByRole("region", { name: "Ringkasan Permintaan" });
        expect(within(facts).getByText("Budi")).toBeTruthy();
        expect(within(facts).getByText("Libur Natal 2027")).toBeTruthy();
        expect(within(facts).getByText("Menunggu")).toBeTruthy();
    });

    it("a SYNC request shows 'Sistem (sinkronisasi)' as its maker (C-AC37, C-AC60)", () => {
        Object.assign(mocks.change, { data: change({ origin: "SYNC", maker: null, proposer: null, can_decide: false }) });
        renderDetail();
        expect(within(screen.getByRole("region", { name: "Ringkasan Permintaan" })).getByText("Sistem (sinkronisasi)")).toBeTruthy();
    });

    it("the items table shows each item with the entry values it does not carry", () => {
        renderDetail();
        const add = screen.getByRole("row", { name: /Natal/ });
        expect(within(add).getByText("Tambah")).toBeTruthy();
        expect(within(add).getByText("Karyawan Tetap")).toBeTruthy();
        const edit = screen.getByRole("row", { name: /Nyepi/ });
        expect(within(edit).getByText("Ubah")).toBeTruthy();
        expect(within(edit).getByText("Masuk")).toBeTruthy();
    });

    it("the steps table shows the approver label and the step status", () => {
        renderDetail();
        const steps = screen.getByRole("region", { name: "Langkah Persetujuan" });
        expect(within(steps).getByText(/Setujui atau tolak permintaan perubahan kalender/)).toBeTruthy();
        expect(within(steps).getByText("Menunggu")).toBeTruthy();
    });

    it("a 404 is the not-found page", () => {
        Object.assign(mocks.change, { data: undefined, isError: true, error: new ApiClientError(404, "not found", null) });
        expect(() => renderDetail()).toThrow();
    });
});

describe("section 'Nilai Sumber dan Riwayat' (C-AC41)", () => {
    it("shows the source value beside the new value, and the proposer, decider, and time", () => {
        Object.assign(mocks.change, {
            data: change({
                status: "APPROVED", decider: { id: "u-chk", name: "Sari" }, decided_at: "2026-12-21T05:00:00.000Z", can_decide: false,
            }),
        });
        renderDetail();
        const section = screen.getByRole("region", { name: "Nilai Sumber dan Riwayat" });
        expect(within(section).getByText(/Hari Raya Nyepi/)).toBeTruthy();
        expect(within(section).getByText(/Libur Nasional/)).toBeTruthy();
        expect(within(section).getByText("Budi")).toBeTruthy();
        expect(within(section).getByText("Sari")).toBeTruthy();
        expect(within(section).getByText(/21 Des 2026/)).toBeTruthy();
    });

    it("the proposer of a SYNC request is the system", () => {
        Object.assign(mocks.change, { data: change({ origin: "SYNC", maker: null, proposer: null, can_decide: false }) });
        renderDetail();
        expect(within(screen.getByRole("region", { name: "Nilai Sumber dan Riwayat" })).getByText("Sistem (sinkronisasi)")).toBeTruthy();
    });
});

describe("who sees which action (C-AC4, C-AC10, C-AC60)", () => {
    it("the holder of the current step sees Setujui and Tolak", () => {
        renderDetail();
        expect(screen.getByRole("button", { name: "Setujui" }).className).toContain("bg-success");
        expect(screen.getByRole("button", { name: "Tolak" })).toBeTruthy();
    });

    it("the maker never sees Setujui or Tolak: the API says can_decide false (C-AC10)", () => {
        Object.assign(mocks.change, { data: change({ can_decide: false }) });
        renderDetail([PERMISSIONS.calendar.read, PERMISSIONS.calendar.approve]);
        expect(screen.queryByRole("button", { name: "Setujui" })).toBeNull();
        expect(screen.queryByRole("button", { name: "Tolak" })).toBeNull();
    });

    it("an account without calendar:approve sees neither, even when can_decide is true", () => {
        renderDetail([PERMISSIONS.calendar.read]);
        expect(screen.queryByRole("button", { name: "Setujui" })).toBeNull();
    });

    it("a decided request has no decision buttons", () => {
        Object.assign(mocks.change, { data: change({ status: "APPROVED", can_decide: false }) });
        renderDetail();
        expect(screen.queryByRole("button", { name: "Setujui" })).toBeNull();
    });

    it("the maker of a pending MANUAL request can open 'Batalkan Permintaan' from the menu Lainnya", () => {
        renderDetail([PERMISSIONS.calendar.read, PERMISSIONS.calendar.manage], "u-maker");
        fireEvent.pointerDown(screen.getByRole("button", { name: "Lainnya" }), { button: 0, ctrlKey: false });
        expect(screen.getByRole("menuitem", { name: "Batalkan Permintaan" })).toBeTruthy();
    });

    it("another account with calendar:manage does not see the cancel action", () => {
        renderDetail([PERMISSIONS.calendar.read, PERMISSIONS.calendar.manage], "someone-else");
        expect(screen.queryByRole("button", { name: "Lainnya" })).toBeNull();
    });

    it("a SYNC request has no 'Batalkan Permintaan' for anybody (C-AC60)", () => {
        Object.assign(mocks.change, { data: change({ origin: "SYNC", maker: null, proposer: null }) });
        renderDetail([PERMISSIONS.calendar.read, PERMISSIONS.calendar.manage, PERMISSIONS.calendar.approve], "u-maker");
        expect(screen.queryByRole("button", { name: "Lainnya" })).toBeNull();
    });
});

describe("status alerts (C-AC54, C-AC65, C-AC68)", () => {
    it.each([
        ["SUPERSEDED", "Digantikan oleh sinkronisasi terbaru."],
        ["EXPIRED", "Kedaluwarsa karena tanggal sudah dimulai."],
        ["CANCELLED", "Dibatalkan oleh pengaju."],
    ] as const)("%s names its reason in an alert", (status, text) => {
        Object.assign(mocks.change, { data: change({ status, can_decide: false }) });
        renderDetail();
        expect(within(screen.getByRole("alert")).getByText(text)).toBeTruthy();
    });

    it("a pending request tells which step decides", () => {
        renderDetail();
        expect(screen.getByText("Menunggu keputusan langkah 1")).toBeTruthy();
    });
});

describe("decision dialogs (C-AC4, C-AC12, C-AC14)", () => {
    it("Setujui opens a confirm with the item count and the calendar, then approves the request", async () => {
        renderDetail();
        fireEvent.click(screen.getByRole("button", { name: "Setujui" }));
        const dialog = screen.getByRole("dialog", { name: "Setujui perubahan kalender?" });
        expect(within(dialog).getByText(/2 item/)).toBeTruthy();
        expect(within(dialog).getByText(/Kalender Kantor/)).toBeTruthy();
        fireEvent.click(within(dialog).getByRole("button", { name: "Setujui" }));
        await waitFor(() => expect(mocks.approve).toHaveBeenCalledWith(CHANGE));
        await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    });

    it("a 409 CHANGE_EXPIRED shows an alert inside the dialog and keeps it open (C-AC14)", async () => {
        mocks.approve.mockRejectedValueOnce(
            new ApiClientError(409, "expired", { success: false, code: "CHANGE_EXPIRED", message: "expired" }),
        );
        renderDetail();
        fireEvent.click(screen.getByRole("button", { name: "Setujui" }));
        const dialog = screen.getByRole("dialog", { name: "Setujui perubahan kalender?" });
        fireEvent.click(within(dialog).getByRole("button", { name: "Setujui" }));
        expect(await within(dialog).findByText(/sudah kedaluwarsa karena tanggalnya sudah dimulai/)).toBeTruthy();
        expect(screen.getByRole("dialog", { name: "Setujui perubahan kalender?" })).toBeTruthy();
    });

    it("a 409 CONFLICT shows its own text in the dialog (C-AC15)", async () => {
        mocks.approve.mockRejectedValueOnce(new ApiClientError(409, "conflict", { success: false, code: "CONFLICT", message: "conflict" }));
        renderDetail();
        fireEvent.click(screen.getByRole("button", { name: "Setujui" }));
        const dialog = screen.getByRole("dialog");
        fireEvent.click(within(dialog).getByRole("button", { name: "Setujui" }));
        expect(await within(dialog).findByText(/bertabrakan dengan isi kalender/)).toBeTruthy();
    });

    it("Tolak sends the optional reason (C-AC12)", async () => {
        renderDetail();
        fireEvent.click(screen.getByRole("button", { name: "Tolak" }));
        const dialog = screen.getByRole("dialog", { name: "Tolak perubahan kalender?" });
        fireEvent.change(within(dialog).getByRole("textbox", { name: /Alasan/ }), { target: { value: "Tanggal salah" } });
        fireEvent.click(within(dialog).getByRole("button", { name: "Tolak" }));
        await waitFor(() => expect(mocks.reject).toHaveBeenCalledWith({ id: CHANGE, body: { reason: "Tanggal salah" } }));
    });

    it("Tolak with an empty reason is allowed (C-AC12)", async () => {
        renderDetail();
        fireEvent.click(screen.getByRole("button", { name: "Tolak" }));
        fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Tolak" }));
        await waitFor(() => expect(mocks.reject).toHaveBeenCalledWith({ id: CHANGE, body: { reason: "" } }));
    });

    it("'Batalkan Permintaan' confirms with the calendar name and the verb 'Kembali' (C-AC3)", async () => {
        renderDetail([PERMISSIONS.calendar.read, PERMISSIONS.calendar.manage], "u-maker");
        fireEvent.pointerDown(screen.getByRole("button", { name: "Lainnya" }), { button: 0, ctrlKey: false });
        fireEvent.click(screen.getByRole("menuitem", { name: "Batalkan Permintaan" }));
        const dialog = screen.getByRole("dialog", { name: "Batalkan permintaan?" });
        expect(within(dialog).getByText(/Kalender Kantor/)).toBeTruthy();
        expect(within(dialog).getByRole("button", { name: "Kembali" })).toBeTruthy();
        fireEvent.click(within(dialog).getByRole("button", { name: "Batalkan Permintaan" }));
        await waitFor(() => expect(mocks.cancel).toHaveBeenCalledWith(CHANGE));
    });
});
