/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { notificationAtom } from "@/shared/store";
import { CHANGE_ID, changeDetail } from "./approval-fixtures";

vi.mock("@/features/settings/approval/approval.service", () => ({ list: vi.fn(), detail: vi.fn(), approve: vi.fn(), reject: vi.fn() }));

import * as approvalService from "@/features/settings/approval/approval.service";
import { useActionApprove, useActionReject, useApprovalDecisionSlot } from "@/features/settings/approval/use.approval";

function setup<T>(useHook: () => T) {
    const store = createStore();
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    const wrapper = ({ children }: { children: ReactNode }) => (
        <QueryClientProvider client={qc}>
            <JotaiProvider store={store}>{children}</JotaiProvider>
        </QueryClientProvider>
    );
    return { store, ...renderHook(useHook, { wrapper }) };
}

afterEach(() => vi.clearAllMocks());

describe("approval decision toasts (ui.md → States)", () => {
    it("says Perubahan disetujui after an approval", async () => {
        vi.mocked(approvalService.approve).mockResolvedValue(changeDetail({ status: "approved" }));
        const { store, result } = setup(() => useActionApprove(useApprovalDecisionSlot(), CHANGE_ID));

        await act(() => result.current.submit({ kind: "approve", changeId: CHANGE_ID, body: { password: "x" } }));

        await waitFor(() => expect(store.get(notificationAtom).message).toBe("Perubahan disetujui"));
    });

    it("says Perubahan ditolak after a rejection", async () => {
        vi.mocked(approvalService.reject).mockResolvedValue(changeDetail({ status: "rejected" }));
        const { store, result } = setup(() => useActionReject(useApprovalDecisionSlot(), CHANGE_ID));

        await act(() => result.current.submit({ kind: "reject", changeId: CHANGE_ID, body: {} }));

        await waitFor(() => expect(store.get(notificationAtom).message).toBe("Perubahan ditolak"));
    });
});
