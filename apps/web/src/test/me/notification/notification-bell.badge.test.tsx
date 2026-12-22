/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterAll, afterEach, beforeAll, describe, expect, it, vi } from "vitest";

const router = vi.hoisted(() => ({ navigate: vi.fn() }));

vi.mock("@tanstack/react-router", () => ({ useRouter: () => ({ history: { push: router.navigate } }) }));
// The push footer has its own tests (push-device-control.test.tsx).
vi.mock("@/features/me/notification/components/push-device-control", () => ({
    PushDeviceControl: () => null,
    PushShellSync: () => null,
}));
vi.mock("@/features/me/notification/notification.service", () => ({
    list: vi.fn(),
    unreadCount: vi.fn(),
    markRead: vi.fn(),
}));

import { actAsSessionAtom } from "@/features/auth/auth.store";
import { NotificationBell } from "@/features/me/notification/components/notification-bell";
import * as notificationService from "@/features/me/notification/notification.service";

const MESSAGE = "Pengajuan cuti disetujui";
const unreadRow = {
    slug: "n-1",
    type: "GENERAL" as const,
    title: MESSAGE,
    message: "Pengajuan cuti Anda sudah disetujui.",
    link: "/me",
    created_at: "2026-03-04T08:40:00.000Z",
    read_at: null,
};

const ACT_AS_SESSION = {
    target: { id: "t1", email: "t@example.test", name: "Target" },
    started_at: "2026-03-04T08:00:00.000Z",
    expires_at: "2026-03-04T09:00:00.000Z",
};

function renderBell(actAs: boolean) {
    const store = createStore();
    if (actAs) store.set(actAsSessionAtom, ACT_AS_SESSION);
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    render(
        <QueryClientProvider client={qc}>
            <JotaiProvider store={store}>
                <NotificationBell />
            </JotaiProvider>
        </QueryClientProvider>,
    );
}

// jsdom has no ResizeObserver; the Radix popper reads it while the popover stays open.
beforeAll(() => {
    vi.stubGlobal(
        "ResizeObserver",
        class {
            observe() {}
            unobserve() {}
            disconnect() {}
        },
    );
});
afterAll(() => vi.unstubAllGlobals());
afterEach(() => vi.clearAllMocks());

describe("NotificationBell badge after a click (real hooks, mocked service)", () => {
    it("AC38: the count refetches after the mark read and the badge disappears", async () => {
        vi.mocked(notificationService.unreadCount)
            .mockResolvedValueOnce({ unread_count: 1 })
            .mockResolvedValue({ unread_count: 0 });
        vi.mocked(notificationService.list).mockResolvedValue({ items: [unreadRow], total: 1, page: 1, take: 50 });
        vi.mocked(notificationService.markRead).mockResolvedValue({ ...unreadRow, read_at: new Date().toISOString() });

        renderBell(false);
        await waitFor(() => expect(screen.getByTestId("notification-badge").textContent).toBe("1"));
        fireEvent.click(screen.getByRole("button", { name: "Notifikasi" }));
        fireEvent.click(await screen.findByText(MESSAGE));

        await waitFor(() => expect(notificationService.markRead).toHaveBeenCalledWith("n-1"));
        expect(router.navigate).toHaveBeenCalledExactlyOnceWith("/me");
        await waitFor(() => expect(screen.queryByTestId("notification-badge")).toBeNull());
        expect(notificationService.unreadCount).toHaveBeenCalledTimes(2);
    });

    it("AC45: in act-as the click sends no mark read and the badge keeps 1", async () => {
        vi.mocked(notificationService.unreadCount).mockResolvedValue({ unread_count: 1 });
        vi.mocked(notificationService.list).mockResolvedValue({ items: [unreadRow], total: 1, page: 1, take: 50 });

        renderBell(true);
        await waitFor(() => expect(screen.getByTestId("notification-badge").textContent).toBe("1"));
        fireEvent.click(screen.getByRole("button", { name: "Notifikasi" }));
        fireEvent.click(await screen.findByText(MESSAGE));

        expect(notificationService.markRead).not.toHaveBeenCalled();
        expect(router.navigate).toHaveBeenCalledTimes(1);
        expect(screen.getByTestId("notification-badge").textContent).toBe("1");
        expect(notificationService.unreadCount).toHaveBeenCalledTimes(1);
    });
});
