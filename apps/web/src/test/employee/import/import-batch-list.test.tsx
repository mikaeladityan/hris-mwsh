/** @vitest-environment jsdom */
// T28: the batch list `/employee/import/batches` (employee/ui.md → Import batches; AC61, AC81 UI). The real list, columns,
// filters, and `DataTable`; fakes only for the data hook, the permission hook, the router link, and the page title.
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ResponseEmployeeImportBatchDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";

const mocks = vi.hoisted(() => ({
    perms: [] as string[],
    query: { data: undefined as unknown, isLoading: false, isFetching: false, isError: false, refetch: vi.fn() },
    useImportBatchList: vi.fn(),
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, params, children }: { to: string; params?: { id?: string }; children: ReactNode }) =>
        createElement("a", { href: params?.id ? to.replace("$id", params.id) : to }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/auth/use.permissions", () => ({
    usePermissions: () => ({
        has: (key: string) => mocks.perms.includes(key),
        hasAny: (keys: readonly string[]) => keys.some((key) => mocks.perms.includes(key)),
    }),
}));
vi.mock("@/features/employee/import/use.import", () => ({
    EMPLOYEE_IMPORT_TAKE: 25,
    useImportBatchList: (params: unknown) => {
        mocks.useImportBatchList(params);
        return mocks.query;
    },
}));

import { ImportBatchList } from "@/features/employee/import/components/import-batch-list";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

const batch = (overrides: Partial<ResponseEmployeeImportBatchDTO> = {}): ResponseEmployeeImportBatchDTO =>
    ({
        id: "3f9a12bc-0000-4000-8000-000000000001",
        reference: "IMP-3F9A12BC",
        status: "SUBMITTED",
        uploader_name: "Dewi Uploader",
        uploaded_by_me: false,
        total_rows: 120,
        created_count: 0,
        created_at: "2026-12-22T03:00:00.000Z",
        ...overrides,
    }) as ResponseEmployeeImportBatchDTO;

const setItems = (items: ResponseEmployeeImportBatchDTO[]) => {
    mocks.query.data = { items, total: items.length, page: 1, take: 25 };
};

function renderList(search = {}, onSearchChange = vi.fn()) {
    render(<ImportBatchList search={search} onSearchChange={onSearchChange} />);
    return onSearchChange;
}

beforeEach(() => {
    mocks.perms = [PERMISSIONS.employee.import];
    mocks.query.isLoading = false;
    mocks.query.isFetching = false;
    mocks.query.isError = false;
    mocks.query.data = { items: [], total: 0, page: 1, take: 25 };
    vi.clearAllMocks();
});
afterEach(cleanup);

describe("ImportBatchList (T28)", () => {
    it("AC61 UI: a batch of another uploader shows to a holder of employee:import only, with a link to its page", () => {
        setItems([batch()]);
        renderList();
        const link = screen.getByRole("link", { name: "IMP-3F9A12BC" });
        expect(link.getAttribute("href")).toBe("/employee/import/batches/3f9a12bc-0000-4000-8000-000000000001");
        expect(screen.getByText("Dewi Uploader")).toBeTruthy();
    });

    it("AC61 UI: a holder of the approve key only reads the list too", () => {
        mocks.perms = [PERMISSIONS.employee.importApprove];
        setItems([batch()]);
        renderList();
        expect(screen.getByRole("link", { name: "IMP-3F9A12BC" })).toBeTruthy();
    });

    it("AC81 UI: the row shows the row count, the created count, and the status badge", () => {
        setItems([batch({ status: "PUBLISHED", total_rows: 120, created_count: 110 })]);
        renderList();
        const row = screen.getByRole("link", { name: "IMP-3F9A12BC" }).closest("tr") as HTMLElement;
        expect(within(row).getByText("120")).toBeTruthy();
        expect(within(row).getByText("110")).toBeTruthy();
        expect(within(row).getByText("Selesai")).toBeTruthy();
    });

    it("shows the status label of a batch that waits for approval", () => {
        setItems([batch({ status: "SUBMITTED" })]);
        renderList();
        expect(screen.getByText("Menunggu Persetujuan")).toBeTruthy();
    });

    it("the filter values come from the URL search", () => {
        setItems([batch()]);
        renderList({ status: "SUBMITTED", uploader: "me", page: 2 });
        expect(screen.getByRole("combobox", { name: "Status" }).textContent).toContain("Menunggu Persetujuan");
        expect(screen.getByRole("combobox", { name: "Pengunggah" }).textContent).toContain("Saya");
        expect(mocks.useImportBatchList).toHaveBeenCalledWith(expect.objectContaining({ status: "SUBMITTED", uploader: "me", page: 2, take: 25 }));
    });

    it("Reset clears both filters and goes back to page 1", () => {
        setItems([batch()]);
        const onSearchChange = renderList({ status: "FAILED" });
        fireEvent.click(screen.getByRole("button", { name: /Reset/ }));
        expect(onSearchChange).toHaveBeenCalledWith({ status: undefined, uploader: undefined, page: 1 });
    });

    it("empty state without a filter: the text and the link Impor Karyawan for employee:import", () => {
        renderList();
        expect(screen.getByText("Belum ada impor.")).toBeTruthy();
        expect(screen.getByRole("link", { name: "Impor Karyawan" }).getAttribute("href")).toBe("/employee/import");
    });

    it("empty state without a filter: no link for a holder of the approve key only", () => {
        mocks.perms = [PERMISSIONS.employee.importApprove];
        renderList();
        expect(screen.getByText("Belum ada impor.")).toBeTruthy();
        expect(screen.queryByRole("link", { name: "Impor Karyawan" })).toBeNull();
    });

    it("empty state with a filter: the no-match text", () => {
        renderList({ status: "FAILED" });
        expect(screen.getByText("Tidak ada batch yang cocok dengan filter.")).toBeTruthy();
    });

    it("a load error shows the retry control", () => {
        mocks.query.isError = true;
        renderList();
        const retry = screen.getByRole("button", { name: /coba lagi|muat ulang/i });
        fireEvent.click(retry);
        expect(mocks.query.refetch).toHaveBeenCalledTimes(1);
    });
});
