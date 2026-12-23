// @vitest-environment jsdom
// T37, AC24 to AC28, AC31, AC45, AC53: the own announcement page of the employee shell.
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { Provider, createStore } from "jotai";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { OwnAnnouncementDetail } from "@/features/me/announcement/components/own-announcement-detail";
import { actAsSessionAtom } from "@/features/auth/auth.store";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseOwnAnnouncementDTO } from "@/lib/contract-types";

const state = vi.hoisted(() => ({
    detail: {} as Record<string, unknown>,
    ack: {} as Record<string, unknown>,
    mutate: vi.fn(),
    reset: vi.fn(),
    refetch: vi.fn(),
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ children, to }: { children: React.ReactNode; to: string }) => <a href={to}>{children}</a>,
}));
vi.mock("@/features/me/announcement/use.announcement", () => ({
    useOwnAnnouncement: () => state.detail,
    useActionAcknowledgeAnnouncement: () => state.ack,
}));

const HASH = "a".repeat(64);
const announcement = (over: Partial<ResponseOwnAnnouncementDTO> = {}): ResponseOwnAnnouncementDTO => ({
    id: "a-1",
    version_id: "v-2",
    version_number: 2,
    title: "Aturan baru lembur",
    body: "Baca **aturan** ini.",
    status: "PUBLISHED",
    content_hash: HASH,
    published_at: "2027-03-01T03:00:00.000Z",
    display_ends_at: "2027-04-01T03:00:00.000Z",
    ack_required: true,
    due_date: "2027-03-15",
    pending: true,
    overdue: false,
    acknowledged_at: null,
    ...over,
});

const loaded = (data: ResponseOwnAnnouncementDTO) => ({ data, isLoading: false, error: null, refetch: state.refetch });
const idleAck = () => ({ mutate: state.mutate, reset: state.reset, isPending: false, isSuccess: false, error: null });

function renderPage(store = createStore()) {
    return render(
        <Provider store={store}>
            <OwnAnnouncementDetail id="a-1" />
        </Provider>,
    );
}

beforeEach(() => {
    state.mutate.mockReset();
    state.reset.mockReset();
    state.refetch.mockReset();
    state.detail = loaded(announcement());
    state.ack = idleAck();
});
afterEach(cleanup);

describe("AC24: acknowledge", () => {
    it("sends the version and the hash of the shown response", () => {
        renderPage();
        fireEvent.click(screen.getByRole("button", { name: "Saya Sudah Membaca" }));
        expect(state.mutate).toHaveBeenCalledWith({ id: "a-1", version_id: "v-2", content_hash: HASH });
    });

    it("shows the header, the rendered body, and the due date", () => {
        renderPage();
        expect(screen.getByText("Aturan baru lembur")).toBeTruthy();
        expect(screen.getByText(/Versi 2/)).toBeTruthy();
        expect(screen.getByText(/Tenggat 15\/03\/2027/)).toBeTruthy();
        expect(screen.getByText("aturan").tagName).toBe("STRONG");
    });

    it("disables the button while the request runs", () => {
        state.ack = { ...idleAck(), isPending: true };
        renderPage();
        expect((screen.getByRole("button", { name: "Menyimpan..." }) as HTMLButtonElement).disabled).toBe(true);
    });
});

describe("AC25 and AC26: a stale version", () => {
    const stale = () => ({
        ...idleAck(),
        error: new ApiClientError(409, "Versi tidak berlaku", { code: "VERSION_NOT_CURRENT" }),
    });

    it("shows the stale notice with 'Muat Ulang' and hides the acknowledge button", () => {
        state.ack = stale();
        renderPage();
        expect(screen.getByText("Pengumuman ini sudah diperbarui. Muat ulang untuk membaca versi terbaru.")).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Saya Sudah Membaca" })).toBeNull();
    });

    it("reloads the announcement and clears the error with 'Muat Ulang'", () => {
        state.ack = stale();
        renderPage();
        fireEvent.click(screen.getByRole("button", { name: "Muat Ulang" }));
        expect(state.reset).toHaveBeenCalledTimes(1);
        expect(state.refetch).toHaveBeenCalledTimes(1);
    });
});

describe("AC27: no button", () => {
    it("shows no button for an EXPIRED version", () => {
        state.detail = loaded(announcement({ status: "EXPIRED", pending: false }));
        renderPage();
        expect(screen.queryByRole("button", { name: "Saya Sudah Membaca" })).toBeNull();
        expect(screen.getByText("Berakhir")).toBeTruthy();
    });

    it("shows no button for a version without the acknowledgement flag", () => {
        state.detail = loaded(announcement({ ack_required: false, pending: false, due_date: null }));
        renderPage();
        expect(screen.queryByRole("button", { name: "Saya Sudah Membaca" })).toBeNull();
        expect(screen.queryByText("Perlu Konfirmasi")).toBeNull();
    });
});

describe("AC28: a repeat", () => {
    it("shows the acknowledged state with the date and no error or button", () => {
        state.detail = loaded(announcement({ pending: false, acknowledged_at: "2027-03-02T01:00:00.000Z" }));
        renderPage();
        expect(screen.getByText("Sudah Dikonfirmasi")).toBeTruthy();
        expect(screen.getByText(/Dikonfirmasi pada/)).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Saya Sudah Membaca" })).toBeNull();
        expect(screen.queryByRole("alert")).toBeNull();
    });

    it("shows the acknowledged state at once after a success, before the refetch ends", () => {
        state.ack = { ...idleAck(), isSuccess: true };
        renderPage();
        expect(screen.getByText("Sudah Dikonfirmasi")).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Saya Sudah Membaca" })).toBeNull();
    });
});

describe("AC31: act-as", () => {
    it("shows the text and no button in an act-as session", () => {
        const store = createStore();
        store.set(actAsSessionAtom, { employee_name: "Budi" } as never);
        renderPage(store);
        expect(screen.getByText("Aturan baru lembur")).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Saya Sudah Membaca" })).toBeNull();
    });
});

describe("AC45 and AC53: the body is text", () => {
    it("renders a script and an img tag as text, with no element", () => {
        state.detail = loaded(announcement({ body: "<script>alert(1)</script>\n\n<img src=x onerror=alert(1)>" }));
        const { container } = renderPage();
        expect(container.querySelector("script")).toBeNull();
        expect(container.querySelector("img")).toBeNull();
        expect(screen.getByText("<script>alert(1)</script>")).toBeTruthy();
    });

    it("gives an anchor rel and target", () => {
        state.detail = loaded(announcement({ body: "Lihat [panduan](https://example.com/p)." }));
        renderPage();
        const anchor = screen.getByRole("link", { name: "panduan" });
        expect(anchor.getAttribute("rel")).toBe("noopener noreferrer nofollow");
        expect(anchor.getAttribute("target")).toBe("_blank");
    });
});

describe("states", () => {
    it("shows the not-found state for a 404", () => {
        state.detail = { data: undefined, isLoading: false, error: new ApiClientError(404, "Not found"), refetch: state.refetch };
        renderPage();
        expect(screen.getByText("Pengumuman tidak ditemukan.")).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Saya Sudah Membaca" })).toBeNull();
    });

    it("shows a retry for another error and a skeleton while it loads", () => {
        state.detail = { data: undefined, isLoading: false, error: new ApiClientError(500, "x"), refetch: state.refetch };
        const { unmount } = renderPage();
        fireEvent.click(screen.getByRole("button", { name: "Muat lagi" }));
        expect(state.refetch).toHaveBeenCalledTimes(1);
        unmount();
        state.detail = { data: undefined, isLoading: true, error: null, refetch: state.refetch };
        renderPage();
        expect(screen.getByTestId("own-announcement-detail-skeleton")).toBeTruthy();
    });
});
