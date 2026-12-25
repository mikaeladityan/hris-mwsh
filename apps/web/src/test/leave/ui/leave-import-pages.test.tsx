/** @vitest-environment jsdom */
// AC20, AC23, BR18: the upload history `/cuti/penyesuaian` and the status page `/cuti/penyesuaian/$importId` (leave ui.md →
// Upload history, Upload wizard). The real components and `DataTable`; fakes only for the hooks, the router, and the page title.
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import { ApiClientError } from "@/lib/api-error";
import type { LeaveAdjustmentRunRowDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";

const mocks = vi.hoisted(() => ({
    navigate: vi.fn(),
    list: { data: undefined as unknown, isLoading: false, isFetching: false, isError: false, refetch: vi.fn() },
    listArgs: vi.fn(),
    status: { data: undefined as unknown, error: null as unknown, isError: false, refetch: vi.fn() },
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useNavigate: () => mocks.navigate,
    Link: ({ to, params, children }: { to: string; params?: { importId?: string }; children: ReactNode }) =>
        createElement("a", { href: params?.importId ? to.replace("$importId", params.importId) : to }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/leave/use.leave", () => ({
    useLeaveImportList: (params: unknown) => {
        mocks.listArgs(params);
        return mocks.list;
    },
    useLeaveImportStatus: () => mocks.status,
}));

import { LeaveImportHistory } from "@/features/leave/components/leave-import-history";
import { LeaveImportStatus } from "@/features/leave/components/leave-import-status";

const IMPORT_ID = "22222222-2222-4222-8222-222222222222";

const run = (over: Partial<LeaveAdjustmentRunRowDTO> = {}): LeaveAdjustmentRunRowDTO => ({
    import_id: IMPORT_ID,
    created_at: "2027-01-11T03:00:00Z",
    actor_name: "Dewi HR",
    reason: "Saldo awal tahun 2027",
    applied_rows: 118,
    skipped_rows: 2,
    state: "COMPLETED",
    error_code: null,
    ...over,
});

function withUser(node: ReactNode, permissions: string[] = [PERMISSIONS.leave.balanceAdjust]) {
    const store = createStore();
    store.set(currentUserAtom, {
        id: "me",
        email: "me@example.test",
        status: "ACTIVE",
        role: "hr",
        permissions,
        is_system: false,
        profile: { first_name: "Me", last_name: null, photo: null },
    });
    return <JotaiProvider store={store}>{node}</JotaiProvider>;
}

beforeEach(() => {
    Object.assign(mocks.list, { data: { items: [run()], total: 1, page: 1, take: 25 }, isLoading: false, isFetching: false, isError: false });
    Object.assign(mocks.status, { data: undefined, error: null, isError: false });
    mocks.navigate.mockReset();
    mocks.listArgs.mockReset();
});
afterEach(cleanup);

describe("LeaveImportHistory", () => {
    it("shows the columns of ui.md and the counts of the run", () => {
        render(withUser(<LeaveImportHistory search={{ page: 1 }} onSearch={vi.fn()} />));
        expect(screen.getAllByRole("columnheader").map((header) => header.textContent)).toEqual([
            "Waktu",
            "Diunggah Oleh",
            "Alasan",
            "Baris Berhasil",
            "Baris Dilewati",
            "Status",
        ]);
        const cells = within(screen.getAllByRole("row")[1] as HTMLElement).getAllByRole("cell");
        expect(cells.slice(1).map((cell) => cell.textContent)).toEqual(["Dewi HR", "Saldo awal tahun 2027", "118", "2", "Selesai"]);
    });

    it("links only a run in progress to its status page", () => {
        mocks.list.data = { items: [run({ state: "ACTIVE" }), run({ import_id: "33333333-3333-4333-8333-333333333333", state: "FAILED" })], total: 2, page: 1, take: 25 };
        render(withUser(<LeaveImportHistory search={{ page: 1 }} onSearch={vi.fn()} />));
        const links = screen.getAllByRole("link").filter((link) => link.getAttribute("href")?.startsWith("/cuti/penyesuaian/"));
        expect(links.map((link) => link.getAttribute("href")).filter((href) => href !== "/cuti/penyesuaian/unggah")).toEqual([`/cuti/penyesuaian/${IMPORT_ID}`]);
        expect(screen.getByText("Gagal")).toBeTruthy();
    });

    it("asks for the page of the URL with take 25 and moves to the next page (T107, tofe-r1-s39-F2)", () => {
        mocks.list.data = { items: [run()], total: 60, page: 1, take: 25 };
        const onSearch = vi.fn();
        render(withUser(<LeaveImportHistory search={{ page: 1 }} onSearch={onSearch} />));
        expect(mocks.listArgs).toHaveBeenLastCalledWith({ page: 1, take: 25 });

        fireEvent.click(screen.getByRole("button", { name: "Halaman berikutnya" }));
        expect(onSearch).toHaveBeenCalledWith({ page: 2 });
        cleanup();

        render(withUser(<LeaveImportHistory search={{ page: 2 }} onSearch={vi.fn()} />));
        expect(mocks.listArgs).toHaveBeenLastCalledWith({ page: 2, take: 25 });
    });

    it("has the primary action `Unggah Penyesuaian` and the empty text", () => {
        mocks.list.data = { items: [], total: 0, page: 1, take: 25 };
        render(withUser(<LeaveImportHistory search={{ page: 1 }} onSearch={vi.fn()} />));
        expect(screen.getByRole("link", { name: /Unggah Penyesuaian/ }).getAttribute("href")).toBe("/cuti/penyesuaian/unggah");
        expect(screen.getByText("Belum ada unggahan")).toBeTruthy();
    });
});

describe("LeaveImportStatus", () => {
    const status = (over: Record<string, unknown>) => ({
        import_id: IMPORT_ID,
        state: "active",
        progress: 40,
        total_rows: 120,
        attempts_made: 1,
        failed_code: null,
        result: null,
        ...over,
    });

    it("shows the progress while the run is active", () => {
        mocks.status.data = status({});
        render(<LeaveImportStatus importId={IMPORT_ID} />);
        expect(screen.getByText("Impor sedang berjalan.")).toBeTruthy();
        expect(screen.getByText("40%")).toBeTruthy();
        expect(screen.queryByRole("link", { name: "Lihat Saldo Cuti" })).toBeNull();
    });

    it("shows the counters and a link to the balances when the run is completed", () => {
        mocks.status.data = status({
            state: "completed",
            progress: 100,
            result: { created: 118, updated: 0, skipped: 2, failed: 0, issues: [], issues_total: 0 },
        });
        render(withUser(<LeaveImportStatus importId={IMPORT_ID} />, [PERMISSIONS.leave.balanceAdjust, PERMISSIONS.leave.balanceRead]));
        expect(screen.getByText("Impor selesai.")).toBeTruthy();
        expect(screen.getByText("118")).toBeTruthy();
        expect(screen.getByRole("link", { name: "Lihat Saldo Cuti" }).getAttribute("href")).toBe("/cuti/saldo");
    });

    it("hides the link to the balances from a user without `leave:balance:read` (tofe-r1-s6-F5)", () => {
        mocks.status.data = status({ state: "completed", progress: 100 });
        render(withUser(<LeaveImportStatus importId={IMPORT_ID} />));
        expect(screen.queryByRole("link", { name: "Lihat Saldo Cuti" })).toBeNull();
        expect(screen.getByRole("link", { name: "Lihat Riwayat Unggah" })).toBeTruthy();
    });

    it("tells that a failed run may have saved rows, and links to the history", () => {
        mocks.status.data = status({ state: "failed", failed_code: "INTERNAL" });
        render(<LeaveImportStatus importId={IMPORT_ID} />);
        expect(screen.getByText("Sebagian penyesuaian sudah tersimpan. Lihat riwayat unggahan.")).toBeTruthy();
        expect(screen.getByRole("link", { name: "Lihat Riwayat Unggah" }).getAttribute("href")).toBe("/cuti/penyesuaian");
    });

    it("returns to the wizard for a 404: an unknown, previewed, or foreign run (BR18)", () => {
        Object.assign(mocks.status, { isError: true, error: new ApiClientError(404, "x") });
        render(<LeaveImportStatus importId={IMPORT_ID} />);
        expect(mocks.navigate).toHaveBeenCalledWith({ to: "/cuti/penyesuaian/unggah", replace: true });
    });
});
