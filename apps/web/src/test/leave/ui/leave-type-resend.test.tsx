/** @vitest-environment jsdom */
// FS12, DS-M07 (tofe-r2-r2-s13-F1, tofe-r2-r2-s2-F1): a lost answer of the row action survives a filter change that removes the row.
// The real list, toggle, notice, and hooks; only the service is fake (FQ03).
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { LeaveTypeDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, children }: { to: string; children: ReactNode }) => createElement("a", { href: to }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/leave/leave.service", () => ({
    listTypes: vi.fn(),
    deactivateType: vi.fn(),
    activateType: vi.fn(),
}));

import { LeaveTypeList } from "@/features/leave/components/leave-type-list";
import type { TypeListSearch } from "@/features/leave/leave-list.search";
import * as leaveService from "@/features/leave/leave.service";

const TYPE_ID = "11111111-1111-4111-8111-111111111111";
const ROW: LeaveTypeDTO = {
    id: TYPE_ID,
    code: "cuti_tahunan",
    name: "Cuti Tahunan",
    sort_order: 10,
    active: true,
    deducts: "ANNUAL",
    paid: true,
    document_rule: "NEVER",
    count_basis: "WORK_DAYS",
    allows_half_day: true,
    excuses_attendance: true,
    eligible_gender: null,
};

function mount(search: TypeListSearch) {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    const store = createStore();
    store.set(currentUserAtom, {
        id: "me",
        email: "me@example.test",
        status: "ACTIVE",
        role: "manager",
        permissions: [PERMISSIONS.masterData.manage, PERMISSIONS.company.accessAll],
        is_system: false,
        profile: { first_name: "Me", last_name: null, photo: null },
    });
    const tree = (current: TypeListSearch) => (
        <QueryClientProvider client={qc}>
            <JotaiProvider store={store}>
                <LeaveTypeList search={current} onSearch={vi.fn()} />
            </JotaiProvider>
        </QueryClientProvider>
    );
    const view = render(tree(search));
    return { rerender: (next: TypeListSearch) => view.rerender(tree(next)) };
}

beforeEach(() => {
    // The filter `Nonaktif` hides the active row.
    vi.mocked(leaveService.listTypes).mockImplementation(async (query) =>
        query?.active === false ? { items: [], total: 0, page: 1, take: 25, query: {} } : { items: [ROW], total: 1, page: 1, take: 25, query: {} },
    );
});
afterEach(() => {
    cleanup();
    vi.resetAllMocks();
});

describe("a lost answer of the leave type row action", () => {
    it("keeps the attempt when the filter removes the row, and `Kirim Ulang` sends the same id, body, and key (FS12, DS-M07, tofe-r2-r2-s13-F1)", async () => {
        let lose: (error: Error) => void = () => undefined;
        vi.mocked(leaveService.deactivateType)
            .mockImplementationOnce(() => new Promise((_resolve, reject) => (lose = reject)))
            .mockResolvedValue({ ...ROW, active: false, current_limits: { max_days_per_request: 14, backdate_limit_work_days: 7, attachment_from_day: 3 } });
        const { rerender } = mount({ page: 1 });

        fireEvent.click(await screen.findByRole("button", { name: "Nonaktifkan" }));
        fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Nonaktifkan" }));
        await waitFor(() => expect(leaveService.deactivateType).toHaveBeenCalledTimes(1));

        // The filter changes while the answer is pending: the row leaves the table.
        rerender({ page: 1, active: false });
        await waitFor(() => expect(screen.queryByRole("row", { name: /Cuti Tahunan/ })).toBeNull());
        expect(screen.queryByRole("button", { name: "Nonaktifkan" })).toBeNull();
        lose(new Error("network"));

        // The notice names the type and the change, because the row is gone (tofe-r2-r2-s2-F1).
        const notice = await screen.findByText(/Hasil perubahan status jenis cuti "Cuti Tahunan" \(Nonaktifkan\) belum pasti/);
        expect(notice).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));

        await waitFor(() => expect(leaveService.deactivateType).toHaveBeenCalledTimes(2));
        const calls = vi.mocked(leaveService.deactivateType).mock.calls;
        expect(calls[0][0]).toBe(TYPE_ID);
        expect(calls[1]).toEqual(calls[0]);
        expect(calls[1][1].idempotency_key).toBe(calls[0][1].idempotency_key);
        await waitFor(() => expect(screen.queryByRole("button", { name: "Kirim Ulang" })).toBeNull());
    });
});
