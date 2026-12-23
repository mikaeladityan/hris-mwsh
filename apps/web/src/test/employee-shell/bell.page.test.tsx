// @vitest-environment jsdom
// T28, AC72 (BR35): the page /me/notifications lists the schedule notification and links to /me/schedule.
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { Provider, createStore } from "jotai";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { NotificationPage } from "@/features/me/notification/components/notification-page";
import { actAsSessionAtom } from "@/features/auth/auth.store";
import { notificationQueries, NOTIFICATION_KEY, NOTIFICATION_PAGE_TAKE } from "@/features/me/notification/notification.queries";
import { QueryNotificationPageSchema } from "@/features/me/notification/notification.search";
import type { ResponseNotificationDTO } from "@/lib/contract-types";

const state = vi.hoisted(() => ({
    page: {} as Record<string, unknown>,
    markRead: vi.fn(),
    push: vi.fn(),
    refetch: vi.fn(),
}));

vi.mock("@tanstack/react-router", async importOriginal => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useRouter: () => ({ history: { push: state.push } }),
}));
vi.mock("@/features/me/notification/use.notification", () => ({
    useNotificationPage: () => state.page,
    useActionNotificationRead: () => ({ mutate: state.markRead }),
}));

const row = (over: Partial<ResponseNotificationDTO> = {}): ResponseNotificationDTO => ({
    slug: "roster-2026-12-28-rev1",
    type: "GENERAL",
    title: "Jadwal kerja diperbarui",
    message: "Jadwal 28 Des sampai 3 Jan berubah.",
    link: "/me/schedule",
    created_at: "2026-12-22T03:00:00.000Z",
    read_at: null,
    ...over,
});

const loaded = (items: ResponseNotificationDTO[], total = items.length, page = 1) => ({
    data: { items, total, page, take: NOTIFICATION_PAGE_TAKE },
    isLoading: false,
    isError: false,
    refetch: state.refetch,
});

function renderPage(props: { page?: number; onPageChange?: (page: number) => void } = {}, store = createStore()) {
    render(
        <Provider store={store}>
            <NotificationPage page={props.page ?? 1} onPageChange={props.onPageChange ?? vi.fn()} />
        </Provider>,
    );
}

beforeEach(() => {
    state.markRead.mockReset();
    state.push.mockReset();
    state.refetch.mockReset();
    state.page = loaded([row()]);
});
afterEach(cleanup);

describe("AC72: the page /me/notifications", () => {
    it("lists the schedule notification with its title, text, and an unread mark", () => {
        renderPage();
        expect(screen.getByText("Jadwal kerja diperbarui")).toBeTruthy();
        expect(screen.getByText("Jadwal 28 Des sampai 3 Jan berubah.")).toBeTruthy();
        expect(screen.getByText("Belum dibaca")).toBeTruthy();
    });

    it("marks the row read and links to /me/schedule when the row is opened", () => {
        renderPage();
        fireEvent.click(screen.getByRole("button", { name: /Jadwal kerja diperbarui/ }));
        expect(state.markRead).toHaveBeenCalledWith("roster-2026-12-28-rev1");
        expect(state.push).toHaveBeenCalledWith("/me/schedule");
    });

    it("does not mark a read row again, and still follows its link", () => {
        state.page = loaded([row({ read_at: "2026-12-22T04:00:00.000Z" })]);
        renderPage();
        fireEvent.click(screen.getByRole("button", { name: /Jadwal kerja diperbarui/ }));
        expect(state.markRead).not.toHaveBeenCalled();
        expect(state.push).toHaveBeenCalledWith("/me/schedule");
    });

    it("never writes the read state during act-as (AC45)", () => {
        const store = createStore();
        store.set(actAsSessionAtom, {
            target: { id: "t1", email: "t@example.test", name: "T" },
            started_at: "2026-12-22T09:00:00.000Z",
            expires_at: "2026-12-22T10:00:00.000Z",
        });
        renderPage({}, store);
        fireEvent.click(screen.getByRole("button", { name: /Jadwal kerja diperbarui/ }));
        expect(state.markRead).not.toHaveBeenCalled();
    });

    it("follows an in-app link only: an external link only marks the row read (FS04)", () => {
        state.page = loaded([row({ link: "https://evil.example/x" })]);
        renderPage();
        fireEvent.click(screen.getByRole("button", { name: /Jadwal kerja diperbarui/ }));
        expect(state.markRead).toHaveBeenCalledOnce();
        expect(state.push).not.toHaveBeenCalled();
    });

    it("a row with no link only marks the row read", () => {
        state.page = loaded([row({ link: null })]);
        renderPage();
        fireEvent.click(screen.getByRole("button", { name: /Jadwal kerja diperbarui/ }));
        expect(state.push).not.toHaveBeenCalled();
    });
});

describe("the page states and the pager", () => {
    it("shows its own empty text on page 1", () => {
        state.page = loaded([]);
        renderPage();
        expect(screen.getByText("Belum ada pemberitahuan.")).toBeTruthy();
    });

    it("shows a skeleton while the page loads", () => {
        state.page = { data: undefined, isLoading: true, isError: false, refetch: state.refetch };
        renderPage();
        expect(screen.getByTestId("notification-page-skeleton")).toBeTruthy();
    });

    it("shows the error with a retry that reads the page again", () => {
        state.page = { data: undefined, isLoading: false, isError: true, refetch: state.refetch };
        renderPage();
        fireEvent.click(screen.getByRole("button", { name: "Coba lagi" }));
        expect(state.refetch).toHaveBeenCalledOnce();
    });

    it("has no pager for one page", () => {
        renderPage();
        expect(screen.queryByRole("navigation", { name: "Halaman pemberitahuan" })).toBeNull();
    });

    it("pages by 25: next and previous call onPageChange, and the ends are disabled", () => {
        state.page = loaded([row()], 60, 2);
        const onPageChange = vi.fn();
        renderPage({ page: 2, onPageChange });
        expect(screen.getByText("Halaman 2 dari 3")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Berikutnya" }));
        fireEvent.click(screen.getByRole("button", { name: "Sebelumnya" }));
        expect(onPageChange.mock.calls).toEqual([[3], [1]]);
        cleanup();
        state.page = loaded([row()], 60, 1);
        renderPage({ page: 1 });
        expect((screen.getByRole("button", { name: "Sebelumnya" }) as HTMLButtonElement).disabled).toBe(true);
    });
});

describe("the page query and the URL search", () => {
    it("keeps the page number in the key, so cached pages do not mix (FD05)", () => {
        expect(notificationQueries.page(2).queryKey).toEqual([NOTIFICATION_KEY, "page", { page: 2, take: 25 }]);
        expect(notificationQueries.page(1).queryKey).not.toEqual(notificationQueries.page(2).queryKey);
    });

    it("reads page from the URL, defaults to 1, and rejects a bad value so parseListSearch drops it (FD04)", () => {
        expect(QueryNotificationPageSchema.parse({ page: "3" })).toEqual({ page: 3 });
        expect(QueryNotificationPageSchema.parse({})).toEqual({ page: 1 });
        expect(QueryNotificationPageSchema.safeParse({ page: "0" }).success).toBe(false);
        expect(QueryNotificationPageSchema.safeParse({ page: "x" }).success).toBe(false);
    });
});
