/** @vitest-environment jsdom */
import { fireEvent, render, screen } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const state = vi.hoisted(() => ({
    count: { data: { unread_count: 0 } as { unread_count: number } | undefined },
    list: {} as Record<string, unknown>,
    markRead: vi.fn(),
    navigate: vi.fn(),
    fetchNextPage: vi.fn(),
    refetch: vi.fn(),
}));

vi.mock("@tanstack/react-router", () => ({ useRouter: () => ({ history: { push: state.navigate } }) }));
// The push footer has its own tests (push-device-control.test.tsx).
vi.mock("@/features/me/notification/components/push-device-control", () => ({
    PushDeviceControl: () => null,
    PushShellSync: () => null,
}));
vi.mock("@/features/me/notification/use.notification", () => ({
    useNotificationCount: () => state.count,
    useNotificationList: () => state.list,
    useActionNotificationRead: () => ({ mutate: state.markRead }),
}));

import { actAsSessionAtom } from "@/features/auth/auth.store";
import { NotificationBell } from "@/features/me/notification/components/notification-bell";

const TITLE = "Pengajuan cuti disetujui";
const MESSAGE = "Pengajuan cuti Anda sudah disetujui.";
const row = (slug: string, read_at: string | null, link: string | null = `/me?n=${slug}`) => ({
    slug,
    type: "GENERAL" as const,
    title: TITLE,
    message: MESSAGE,
    link,
    created_at: "2026-03-04T08:40:00.000Z",
    read_at,
});
const listOf = (items: ReturnType<typeof row>[], extra: Record<string, unknown> = {}) => ({
    data: { pages: [{ items, total: items.length, page: 1, take: 50 }] },
    isLoading: false,
    isError: false,
    hasNextPage: false,
    isFetchingNextPage: false,
    fetchNextPage: state.fetchNextPage,
    refetch: state.refetch,
    ...extra,
});

function renderBell(actAs = false) {
    const store = createStore();
    if (actAs) {
        store.set(actAsSessionAtom, {
            target: { id: "t1", email: "t@example.test", name: "Target" },
            started_at: "2026-03-04T08:00:00.000Z",
            expires_at: "2026-03-04T09:00:00.000Z",
        });
    }
    return render(
        <JotaiProvider store={store}>
            <NotificationBell />
        </JotaiProvider>,
    );
}

beforeEach(() => {
    state.count = { data: { unread_count: 0 } };
    state.list = listOf([]);
});
afterEach(() => vi.clearAllMocks());

describe("NotificationBell button", () => {
    it("has an aria-label and hides the badge at 0", () => {
        renderBell();
        const button = screen.getByRole("button", { name: "Notifikasi" });
        expect(button).toBeTruthy();
        expect(screen.queryByTestId("notification-badge")).toBeNull();
    });

    it("shows the count, and 99+ above 99", () => {
        state.count = { data: { unread_count: 3 } };
        const { unmount } = renderBell();
        expect(screen.getByTestId("notification-badge").textContent).toBe("3");
        unmount();
        state.count = { data: { unread_count: 100 } };
        renderBell();
        expect(screen.getByTestId("notification-badge").textContent).toBe("99+");
    });

    it("keeps the badge hidden while the count has not loaded", () => {
        state.count = { data: undefined };
        renderBell();
        expect(screen.queryByTestId("notification-badge")).toBeNull();
    });
});

describe("NotificationBell popover", () => {
    it("shows the empty state", () => {
        renderBell();
        fireEvent.click(screen.getByRole("button", { name: "Notifikasi" }));
        expect(screen.getByText("Belum ada notifikasi.")).toBeTruthy();
    });

    it("shows a skeleton while loading", () => {
        state.list = listOf([], { isLoading: true, data: undefined });
        renderBell();
        fireEvent.click(screen.getByRole("button", { name: "Notifikasi" }));
        expect(screen.getByTestId("notification-skeleton")).toBeTruthy();
    });

    it("shows the load error and retries with Coba lagi", () => {
        state.list = listOf([], { isError: true, data: undefined });
        renderBell();
        fireEvent.click(screen.getByRole("button", { name: "Notifikasi" }));
        expect(screen.getByText("Notifikasi gagal dimuat.")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Coba lagi" }));
        expect(state.refetch).toHaveBeenCalledTimes(1);
    });

    it("marks unread rows and shows the title and the message", () => {
        state.list = listOf([row("a", null), row("b", "2026-03-05T00:00:00.000Z")]);
        renderBell();
        fireEvent.click(screen.getByRole("button", { name: "Notifikasi" }));
        expect(screen.getAllByText(TITLE)).toHaveLength(2);
        expect(screen.getAllByText(MESSAGE)).toHaveLength(2);
        const unread = screen.getAllByTestId("notification-unread-dot");
        expect(unread).toHaveLength(1);
        // DS-A05: the unread state is text in the accessible name, not a label on a generic span.
        expect(unread[0]?.getAttribute("aria-hidden")).toBe("true");
        expect(screen.getAllByRole("button", { name: /Belum dibaca/ })).toHaveLength(1);
        expect(screen.getAllByRole("button", { name: new RegExp(TITLE) })).toHaveLength(2);
    });

    it("AC38: a click marks read, opens the in-app link, and closes the popover", () => {
        state.list = listOf([row("a", null)]);
        renderBell();
        fireEvent.click(screen.getByRole("button", { name: "Notifikasi" }));
        fireEvent.click(screen.getByText(TITLE));
        expect(state.markRead).toHaveBeenCalledWith("a");
        expect(state.navigate).toHaveBeenCalledExactlyOnceWith("/me?n=a");
        expect(screen.queryByText("Notifikasi gagal dimuat.")).toBeNull();
        expect(screen.queryByText(TITLE)).toBeNull();
    });

    // A tab or newline inside the path is a control character: a browser strips it, so "/\t/host" would read as "//host" (FS04).
    it.each([null, "https://example.com", "//evil.example", "/\\evil.example", "/\t/evil.example", "/a\nb"])(
        "marks read but does not navigate for link %j",
        (link) => {
            state.list = listOf([row("a", null, link)]);
            renderBell();
            fireEvent.click(screen.getByRole("button", { name: "Notifikasi" }));
            fireEvent.click(screen.getByText(TITLE));
            expect(state.markRead).toHaveBeenCalledWith("a");
            expect(state.navigate).not.toHaveBeenCalled();
        },
    );

    it("a click on a read row navigates without a mark read call", () => {
        state.list = listOf([row("b", "2026-03-05T00:00:00.000Z")]);
        renderBell();
        fireEvent.click(screen.getByRole("button", { name: "Notifikasi" }));
        fireEvent.click(screen.getByText(TITLE));
        expect(state.markRead).not.toHaveBeenCalled();
        expect(state.navigate).toHaveBeenCalledTimes(1);
    });

    it("AC45: in act-as a click navigates and sends no mark read request", () => {
        state.list = listOf([row("a", null)]);
        renderBell(true);
        fireEvent.click(screen.getByRole("button", { name: "Notifikasi" }));
        fireEvent.click(screen.getByText(TITLE));
        expect(state.markRead).not.toHaveBeenCalled();
        expect(state.navigate).toHaveBeenCalledExactlyOnceWith("/me?n=a");
    });

    it("offers Muat lagi when a next page exists and loads page 2 on click", () => {
        state.list = listOf([row("a", null)], { hasNextPage: true });
        renderBell();
        fireEvent.click(screen.getByRole("button", { name: "Notifikasi" }));
        fireEvent.click(screen.getByRole("button", { name: "Muat lagi" }));
        expect(state.fetchNextPage).toHaveBeenCalledTimes(1);
    });

    it("loads page 2 when the sentinel intersects", () => {
        const observers: { cb: IntersectionObserverCallback }[] = [];
        vi.stubGlobal(
            "IntersectionObserver",
            class {
                constructor(cb: IntersectionObserverCallback) {
                    observers.push({ cb });
                }
                observe() {}
                disconnect() {}
            },
        );
        state.list = listOf([row("a", null)], { hasNextPage: true });
        renderBell();
        fireEvent.click(screen.getByRole("button", { name: "Notifikasi" }));
        expect(observers.length).toBeGreaterThan(0);
        observers[0]!.cb([{ isIntersecting: true } as IntersectionObserverEntry], {} as IntersectionObserver);
        expect(state.fetchNextPage).toHaveBeenCalledTimes(1);
        vi.unstubAllGlobals();
    });
});
