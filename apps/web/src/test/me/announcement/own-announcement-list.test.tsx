// @vitest-environment jsdom
// T36, AC37 and AC50: the own announcement list of the employee shell.
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { OwnAnnouncementList } from "@/features/me/announcement/components/own-announcement-list";
import type { ResponseOwnAnnouncementItemDTO } from "@/lib/contract-types";

const state = vi.hoisted(() => ({
    feed: {} as Record<string, unknown>,
    push: vi.fn(),
    fetchNextPage: vi.fn(),
    refetch: vi.fn(),
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useRouter: () => ({ history: { push: state.push } }),
}));
vi.mock("@/features/me/announcement/use.announcement", () => ({
    useOwnAnnouncementFeed: () => state.feed,
}));

const row = (over: Partial<ResponseOwnAnnouncementItemDTO> = {}): ResponseOwnAnnouncementItemDTO => ({
    id: "a-1",
    version_id: "v-1",
    version_number: 1,
    title: "Aturan baru lembur",
    status: "PUBLISHED",
    published_at: "2027-03-15T03:00:00.000Z",
    ack_required: true,
    due_date: "2027-03-20",
    pending: true,
    overdue: false,
    acknowledged_at: null,
    ...over,
});

const loaded = (pages: ResponseOwnAnnouncementItemDTO[][], extra: Record<string, unknown> = {}) => ({
    data: { pages: pages.map((items, i) => ({ items, next_cursor: i < pages.length - 1 ? `c${i}` : null })) },
    isLoading: false,
    isError: false,
    isFetchNextPageError: false,
    hasNextPage: false,
    isFetchingNextPage: false,
    fetchNextPage: state.fetchNextPage,
    refetch: state.refetch,
    ...extra,
});

let observerCallback: ((entries: { isIntersecting: boolean }[]) => void) | null = null;

beforeEach(() => {
    state.push.mockReset();
    state.fetchNextPage.mockReset();
    state.refetch.mockReset();
    state.feed = loaded([[row()]]);
    observerCallback = null;
    vi.stubGlobal(
        "IntersectionObserver",
        class {
            constructor(cb: (entries: { isIntersecting: boolean }[]) => void) {
                observerCallback = cb;
            }
            observe() {}
            disconnect() {}
        },
    );
});
afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
});

describe("AC37: the rows", () => {
    it("shows title, publish date, the badge, the due date, and the overdue badge", () => {
        state.feed = loaded([[row({ overdue: true })]]);
        render(<OwnAnnouncementList />);
        expect(screen.getByText("Aturan baru lembur")).toBeTruthy();
        expect(screen.getByText(/Diterbitkan/)).toBeTruthy();
        expect(screen.getByText("Perlu Konfirmasi")).toBeTruthy();
        expect(screen.getByText("Tenggat 20/03/2027")).toBeTruthy();
        expect(screen.getByText("Lewat Tenggat")).toBeTruthy();
    });

    it("shows 'Sudah Dikonfirmasi' for an acknowledged row and no pending badge", () => {
        state.feed = loaded([[row({ pending: false, acknowledged_at: "2027-03-16T01:00:00.000Z", due_date: null })]]);
        render(<OwnAnnouncementList />);
        expect(screen.getByText("Sudah Dikonfirmasi")).toBeTruthy();
        expect(screen.queryByText("Perlu Konfirmasi")).toBeNull();
        expect(screen.queryByText(/Tenggat/)).toBeNull();
    });

    it("renders in the order the API sends (pending first) as cards, not a table", () => {
        state.feed = loaded([[row({ id: "p", title: "Wajib" }), row({ id: "r", title: "Biasa", pending: false, ack_required: false })]]);
        const { container } = render(<OwnAnnouncementList />);
        const titles = screen.getAllByTestId("own-announcement-row").map((el) => el.textContent ?? "");
        expect(titles[0]).toContain("Wajib");
        expect(titles[1]).toContain("Biasa");
        expect(container.querySelector("table")).toBeNull();
    });

    it("opens the announcement page of the row", () => {
        render(<OwnAnnouncementList />);
        fireEvent.click(screen.getByTestId("own-announcement-row"));
        expect(state.push).toHaveBeenCalledWith("/me/announcements/a-1");
    });

    it("shows the empty state", () => {
        state.feed = loaded([[]]);
        render(<OwnAnnouncementList />);
        expect(screen.getByText("Belum ada pengumuman untuk Anda.")).toBeTruthy();
    });

    it("shows a skeleton while it loads and a retry on a failed first load", () => {
        state.feed = loaded([[]], { isLoading: true, data: undefined });
        const { unmount } = render(<OwnAnnouncementList />);
        expect(screen.getByTestId("own-announcement-skeleton")).toBeTruthy();
        unmount();
        state.feed = loaded([[]], { isError: true, data: undefined });
        render(<OwnAnnouncementList />);
        fireEvent.click(screen.getByRole("button", { name: "Muat lagi" }));
        expect(state.refetch).toHaveBeenCalledTimes(1);
    });
});

describe("AC57: the two groups", () => {
    const pending = (id: string) => row({ id });
    const read = (id: string) => row({ id, pending: false, ack_required: false });
    const inGroup = (name: string) => within(screen.getByRole("region", { name })).getAllByTestId("own-announcement-row").length;

    it("splits the pending rows from the rest and counts the pending ones", () => {
        state.feed = loaded([[pending("a"), pending("b"), read("c")]], { hasNextPage: true });
        render(<OwnAnnouncementList />);
        expect([inGroup("Perlu Konfirmasi"), inGroup("Lainnya")]).toEqual([2, 1]);
        expect(screen.getByTestId("own-announcement-pending-count").textContent).toBe("2");
    });

    it("adds a plus while more pending rows can follow", () => {
        state.feed = loaded([[pending("a"), pending("b")]], { hasNextPage: true });
        render(<OwnAnnouncementList />);
        expect(screen.getByTestId("own-announcement-pending-count").textContent).toBe("2+");
        expect(screen.queryByRole("region", { name: "Lainnya" })).toBeNull();
    });

    it("shows no empty group", () => {
        state.feed = loaded([[read("c")]]);
        render(<OwnAnnouncementList />);
        expect(screen.queryByRole("region", { name: "Perlu Konfirmasi" })).toBeNull();
        expect(inGroup("Lainnya")).toBe(1);
    });
});

describe("AC50: infinite scroll", () => {
    it("calls fetchNextPage when the sentinel appears, and not at the end of the list", () => {
        state.feed = loaded([[row()], [row({ id: "a-2" })]], { hasNextPage: true });
        render(<OwnAnnouncementList />);
        observerCallback?.([{ isIntersecting: true }]);
        expect(state.fetchNextPage).toHaveBeenCalledTimes(1);

        cleanup();
        state.fetchNextPage.mockReset();
        observerCallback = null;
        state.feed = loaded([[row()]], { hasNextPage: false });
        render(<OwnAnnouncementList />);
        expect(observerCallback).toBeNull();
        expect(screen.queryByRole("button", { name: "Muat lagi" })).toBeNull();
    });

    it("keeps the loaded rows after a failed next fetch and retries with 'Muat lagi' without auto-load", () => {
        state.feed = loaded([[row()]], { hasNextPage: true, isFetchNextPageError: true });
        render(<OwnAnnouncementList />);
        expect(observerCallback).toBeNull();
        expect(screen.getByText("Aturan baru lembur")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Muat lagi" }));
        expect(state.fetchNextPage).toHaveBeenCalledTimes(1);
    });

    it("shows each row once across pages", () => {
        state.feed = loaded([[row({ id: "a-1" })], [row({ id: "a-2", title: "Kedua" })]]);
        render(<OwnAnnouncementList />);
        expect(screen.getAllByTestId("own-announcement-row")).toHaveLength(2);
    });
});
