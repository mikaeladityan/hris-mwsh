/** @vitest-environment jsdom */
// L230: every row of the Elements table and every line of the permission matrix of `docs/modules/activity-log/ui.md`
// (Delta: company access scope) is checked against its component. The row name comes first in each test name.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, within } from "@testing-library/react";
import { createStore, Provider as JotaiProvider } from "jotai";
import { createElement } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import { apiPathAllows } from "@/lib/api-paths";
import type { ResponseActivityLogDTO, ResponseActivityLogListDTO } from "@/lib/contract-types";
import { PERMISSIONS, type PermissionKey } from "@/shared/permissions";

const { useActivityLogsMock } = vi.hoisted(() => ({ useActivityLogsMock: vi.fn() }));

vi.mock("@/features/activity-log/use.activity-log", () => ({
    useActivityLogs: useActivityLogsMock,
    useActivityLogTableState: () => ({
        filters: {},
        queryParams: { page: 1, take: 20 },
        setFilters: vi.fn(),
        setSearch: vi.fn(),
        setEmail: vi.fn(),
        resetFilters: vi.fn(),
        setPage: vi.fn(),
        setPageSize: vi.fn(),
    }),
    useActionCleanActivityLogs: () => ({ mutate: vi.fn(), isPending: false, jobId: null, resetJob: vi.fn() }),
    useCleanStatus: () => ({ data: undefined }),
}));

import { ActivityLogPage } from "@/features/activity-log/components";

const READER: PermissionKey[] = [PERMISSIONS.activityLog.read];
const GROUP_READER: PermissionKey[] = [PERMISSIONS.activityLog.read, PERMISSIONS.activityLog.clean, PERMISSIONS.company.accessAll];
const COMPANY_CLEANER: PermissionKey[] = [PERMISSIONS.activityLog.read, PERMISSIONS.activityLog.clean];

const ROW: ResponseActivityLogDTO = {
    id: 7,
    email: "r-a@example.test",
    activity: "UPDATE",
    description: "Ubah data karyawan",
    company_code: "MWS",
    created_at: "2026-01-01T03:00:00.000Z",
};

function renderPage(permissions: PermissionKey[], items: ResponseActivityLogDTO[]) {
    const list: ResponseActivityLogListDTO = { items, total: items.length, page: 1, take: 20, query: { page: 1, take: 20 } };
    useActivityLogsMock.mockReturnValue({ data: list, isLoading: false, isError: false, refetch: vi.fn() });
    const store = createStore();
    store.set(currentUserAtom, {
        id: "actor",
        email: "reader@example.test",
        status: "ACTIVE",
        role: "reader",
        permissions,
        is_system: false,
        profile: { first_name: "Reader", last_name: null, photo: null },
    });
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    return render(
        createElement(QueryClientProvider, { client: queryClient }, createElement(JotaiProvider, { store }, createElement(ActivityLogPage))),
    );
}

afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe('Elements: Column "Perusahaan" (AC-L14)', () => {
    it("shows the header Perusahaan after Deskripsi and company_code in the cell, for activity_log:read", () => {
        renderPage(READER, [ROW]);

        const headers = screen.getAllByRole("columnheader").map((node) => node.textContent?.trim() ?? "");
        const at = headers.findIndex((text) => text.includes("DESKRIPSI"));
        expect(headers[at + 1]).toContain("PERUSAHAAN");
        const row = screen.getAllByRole("row")[1];
        expect(within(row!).getAllByRole("cell").map((cell) => cell.textContent?.trim())).toContain("MWS");
    });

    it('shows "-" when company_code is null', () => {
        renderPage(READER, [{ ...ROW, company_code: null }]);

        const row = screen.getAllByRole("row")[1];
        expect(within(row!).getAllByRole("cell").map((cell) => cell.textContent?.trim())).toContain("-");
    });
});

describe("Elements: Table rows (AC-L2)", () => {
    it("shows email, activity, description, company_code, and created_at of each row", () => {
        renderPage(READER, [ROW]);

        const row = screen.getAllByRole("row")[1]!;
        const text = row.textContent ?? "";
        expect(text).toContain("r-a@example.test");
        expect(text).toContain("UPDATE");
        expect(text).toContain("Ubah data karyawan");
        expect(text).toContain("MWS");
        expect(text).toContain("2026");
    });

    it("loads GET /api/app/activity-logs through the BFF allowlist", () => {
        expect(apiPathAllows("/api/app/activity-logs", "get")).toBe(true);
    });
});

describe("Elements: Bersihkan Log (AC-L9)", () => {
    it("is shown only with activity_log:clean and company:access:all", () => {
        renderPage(GROUP_READER, [ROW]);
        expect(screen.getByRole("button", { name: /Bersihkan/ })).toBeTruthy();
    });

    it("is hidden without company:access:all (DS-O03)", () => {
        renderPage(COMPANY_CLEANER, [ROW]);
        expect(screen.queryByRole("button", { name: /Bersihkan/ })).toBeNull();
    });

    it("its clean endpoints exist in the BFF allowlist", () => {
        expect(apiPathAllows("/api/app/activity-logs/clean", "post")).toBe(true);
        expect(apiPathAllows("/api/app/activity-logs/clean/{jobId}", "get")).toBe(true);
    });
});

describe("Elements: Empty state (AC-L2)", () => {
    it('shows "Tidak ada log pada perusahaan Anda." when the scoped list is empty and no filter is active', () => {
        renderPage(READER, []);
        expect(screen.getByText("Tidak ada log pada perusahaan Anda.")).toBeTruthy();
    });
});

describe("Permission matrix: reader in own companies versus group reader", () => {
    it("read the list (activity_log:read): allow for both", () => {
        renderPage(READER, [ROW]);
        expect(screen.getByText("r-a@example.test")).toBeTruthy();
        cleanup();
        renderPage(GROUP_READER, [ROW]);
        expect(screen.getByText("r-a@example.test")).toBeTruthy();
    });

    it("open the clean dialog and clean: deny (hidden) for the reader, allow for the group reader", () => {
        renderPage(COMPANY_CLEANER, [ROW]);
        expect(screen.queryByRole("button", { name: /Bersihkan/ })).toBeNull();
        cleanup();
        renderPage(GROUP_READER, [ROW]);
        expect(screen.getByRole("button", { name: /Bersihkan/ })).toBeTruthy();
    });
});
