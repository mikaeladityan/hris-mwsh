/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, within } from "@testing-library/react";
import { createStore, Provider as JotaiProvider } from "jotai";
import { createElement } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { ResponseActivityLogDTO, ResponseActivityLogListDTO } from "@/lib/contract-types";
import { PERMISSIONS, type PermissionKey } from "@/shared/permissions";

const { useActivityLogsMock, tableFilters } = vi.hoisted(() => ({
    useActivityLogsMock: vi.fn(),
    tableFilters: { current: {} as Record<string, string> },
}));

vi.mock("@/features/activity-log/use.activity-log", () => ({
    useActivityLogs: useActivityLogsMock,
    useActivityLogTableState: () => ({
        filters: tableFilters.current,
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
import { ActivityLogColumns } from "@/features/activity-log/components/table/columns";

const row = (id: number, email: string, company_code: string | null | undefined): ResponseActivityLogDTO => ({
    id,
    email,
    activity: "UPDATE",
    description: `Ubah data ${id}`,
    created_at: "2026-01-01T03:00:00.000Z",
    ...(company_code === undefined ? {} : { company_code }),
});

function renderPage(permissions: PermissionKey[], items: ResponseActivityLogDTO[] = []) {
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
    tableFilters.current = {};
});

describe("activity log empty state (AC-L2, DS-G06)", () => {
    it("AC-L2: names the company scope when the scoped list is empty and no filter is active", () => {
        renderPage([PERMISSIONS.activityLog.read], []);

        expect(screen.getByText("Tidak ada log pada perusahaan Anda.")).toBeTruthy();
    });

    it("AC-L2: keeps the generic table message when a filter is active", () => {
        tableFilters.current = { search: "login" };
        renderPage([PERMISSIONS.activityLog.read], []);

        expect(screen.queryByText("Tidak ada log pada perusahaan Anda.")).toBeNull();
    });
});

describe("activity log column Perusahaan (AC-L14)", () => {
    it("AC-L14: the header Perusahaan follows Deskripsi", () => {
        renderPage([PERMISSIONS.activityLog.read], [row(1, "a@example.test", "C1")]);

        const headers = screen.getAllByRole("columnheader").map((node) => node.textContent?.trim() ?? "");
        const at = headers.findIndex((text) => text.includes("DESKRIPSI"));
        expect(at).toBeGreaterThanOrEqual(0);
        expect(headers[at + 1]).toContain("PERUSAHAAN");
    });

    it("AC-L14: names the column Perusahaan in the column settings (FU09)", () => {
        const columns = ActivityLogColumns();
        expect(columns.find((column) => column.id === "company")?.meta).toEqual({ label: "Perusahaan" });
    });

    it("AC-L14: reads the company code of a tagged row and '-' for an untagged row", () => {
        renderPage([PERMISSIONS.activityLog.read], [
            row(1, "r-a@example.test", "MWS"),
            row(2, "r-none@example.test", null),
            row(3, "r-old@example.test", undefined),
        ]);

        const rows = screen.getAllByRole("row").slice(1);
        const cells = (email: string) => {
            const target = rows.find((r) => within(r).queryByText(email));
            if (!target) throw new Error(`row of ${email} not found`);
            return within(target).getAllByRole("cell").map((cell) => cell.textContent?.trim());
        };
        expect(cells("r-a@example.test")).toContain("MWS");
        expect(cells("r-none@example.test")).toContain("-");
        expect(cells("r-old@example.test")).toContain("-");
        expect(cells("r-none@example.test")).not.toContain("MWS");
    });
});

describe("activity log clean button (AC-L9)", () => {
    it("AC-L9: hides Bersihkan from a holder of activity_log:clean without company:access:all", () => {
        renderPage([PERMISSIONS.activityLog.read, PERMISSIONS.activityLog.clean]);

        expect(screen.queryByRole("button", { name: /Bersihkan/ })).toBeNull();
    });

    it("AC-L9: shows Bersihkan to a holder of activity_log:clean and company:access:all", () => {
        renderPage([PERMISSIONS.activityLog.read, PERMISSIONS.activityLog.clean, PERMISSIONS.company.accessAll]);

        expect(screen.getByRole("button", { name: /Bersihkan/ })).toBeTruthy();
    });

    it("AC-L9: hides Bersihkan from a holder of company:access:all without activity_log:clean", () => {
        renderPage([PERMISSIONS.activityLog.read, PERMISSIONS.company.accessAll]);

        expect(screen.queryByRole("button", { name: /Bersihkan/ })).toBeNull();
    });
});
