/** @vitest-environment jsdom */
// T39: the list `/privacy-notice` (privacy-notice/ui.md → List; P-AC1, P-AC4, P-AC11). The real list, columns, tabs, and
// `DataTable`; fakes only for the data hooks, the router link, and the page title.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { ResponsePrivacyNoticeVersionListItemDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";

const mocks = vi.hoisted(() => ({
    table: {
        scope: "all", search: "", setSearch: vi.fn(), page: 1, take: 20, setScope: vi.fn(), setStatus: vi.fn(), setCompany: vi.fn(), setPage: vi.fn(),
        queryParams: { scope: "all", page: 1, take: 20 } as Record<string, unknown>,
    },
    listParams: vi.fn(),
    list: { data: undefined as unknown, isLoading: false, isFetching: false, isError: false, refetch: vi.fn() },
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, params, children, ...rest }: { to: string; params?: { id?: string }; children: ReactNode }) =>
        createElement("a", { ...rest, href: params?.id ? to.replace("$id", params.id) : to }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/settings/lookup/use.lookup", () => ({
    useLookupCompanies: () => ({ data: { pages: [{ items: [{ id: "c1", name: "PT Maju" }] }] }, isLoading: false }),
}));
vi.mock("@/features/privacy-notice/use.privacy-notice", () => ({
    PRIVACY_NOTICE_LIST_TAKE: 20,
    usePrivacyNoticeTableState: () => mocks.table,
    usePrivacyNoticeList: (params: unknown) => {
        mocks.listParams(params);
        return mocks.list;
    },
}));

import { NoticeList } from "@/features/privacy-notice/components/notice-list";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

const row = (patch: Partial<ResponsePrivacyNoticeVersionListItemDTO> = {}): ResponsePrivacyNoticeVersionListItemDTO => ({
    id: "11111111-1111-4111-8111-111111111111", version_no: 4, title: "Kebijakan Privasi 2027", status: "PUBLISHED", material: true,
    companies: [{ id: "c1", name: "PT Maju" }], current_step: null, published_at: "2026-12-22T03:00:00.000Z",
    ack_count: 7, audience_count: 10, ...patch,
});
const answer = (items: ResponsePrivacyNoticeVersionListItemDTO[]) => ({ items, counts: { waiting_me: 2 }, total: items.length, page: 1, take: 20, query: {} });

function renderList(permissions: string[] = [PERMISSIONS.privacyNotice.read, PERMISSIONS.privacyNotice.manage]) {
    const store = createStore();
    store.set(currentUserAtom, {
        id: "me", email: "me@example.test", status: "ACTIVE", role: "hr", permissions,
        profile: { first_name: "Me", last_name: null, photo: null },
    });
    return render(
        <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
            <JotaiProvider store={store}>
                <NoticeList />
            </JotaiProvider>
        </QueryClientProvider>,
    );
}

beforeEach(() => {
    Object.assign(mocks.table, { scope: "all", search: "" });
    Object.assign(mocks.table.queryParams, { scope: "all" });
    Object.assign(mocks.list, { data: answer([row()]), isLoading: false, isFetching: false, isError: false });
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("NoticeList", () => {
    it("P-AC1 shows the version, title, status, material, company, and the acknowledgement count of a published version", () => {
        renderList();
        const table = screen.getByRole("table");
        // "Dipublikasikan" is both a column header and a status label: read the cells of the body only.
        const body = within(table).getAllByRole("rowgroup")[1];
        expect(within(table).getByRole("link", { name: "4" }).getAttribute("href")).toBe("/privacy-notice/11111111-1111-4111-8111-111111111111");
        for (const text of ["Kebijakan Privasi 2027", "Dipublikasikan", "Material", "PT Maju", "7 / 10"]) expect(within(body).getByText(text)).toBeTruthy();
    });

    it("P-AC1 shows 'Draf' for a draft that was never submitted, and no count", () => {
        Object.assign(mocks.list, { data: answer([row({ version_no: null, status: "DRAFT", material: null, published_at: null, audience_count: null, ack_count: 0 })]) });
        renderList();
        const table = screen.getByRole("table");
        expect(within(table).getByRole("link", { name: "Draf" })).toBeTruthy();
        expect(within(table).queryByText("0 / 0")).toBeNull();
    });

    it.each([
        ["reviewSecurity", PERMISSIONS.privacyNotice.reviewSecurity],
        ["reviewLegal", PERMISSIONS.privacyNotice.reviewLegal],
        ["approve", PERMISSIONS.privacyNotice.approve],
    ])("P-AC4 shows the tabs Semua and Menunggu Saya with its count to a holder of %s, and writes the tab to the URL state", (_name, key) => {
        renderList([PERMISSIONS.privacyNotice.read, key]);
        expect(screen.getByRole("tab", { name: "Semua" })).toBeTruthy();
        const waiting = screen.getByRole("tab", { name: "Menunggu Saya (2)" });
        fireEvent.mouseDown(waiting);
        expect(mocks.table.setScope).toHaveBeenCalledWith("waiting_me");
    });

    it("P-AC4 hides the tab Menunggu Saya from an account without a review key, even with manage", () => {
        renderList([PERMISSIONS.privacyNotice.read, PERMISSIONS.privacyNotice.manage]);
        expect(screen.getByRole("tab", { name: "Semua" })).toBeTruthy();
        expect(screen.queryByRole("tab", { name: /Menunggu Saya/ })).toBeNull();
    });

    it("P-AC4 asks for 'Semua' when the URL says waiting_me but the account has no review key", () => {
        Object.assign(mocks.table, { scope: "waiting_me" });
        Object.assign(mocks.table.queryParams, { scope: "waiting_me" });
        renderList([PERMISSIONS.privacyNotice.read]);
        expect(mocks.listParams).toHaveBeenLastCalledWith(expect.objectContaining({ scope: "all" }));
        expect(screen.getByRole("tab", { name: "Semua" }).getAttribute("aria-selected")).toBe("true");
    });

    it("P-AC4 keeps waiting_me in the request for a holder of a review key", () => {
        Object.assign(mocks.table, { scope: "waiting_me" });
        Object.assign(mocks.table.queryParams, { scope: "waiting_me" });
        renderList([PERMISSIONS.privacyNotice.read, PERMISSIONS.privacyNotice.approve]);
        expect(mocks.listParams).toHaveBeenLastCalledWith(expect.objectContaining({ scope: "waiting_me" }));
    });

    it("P-AC11 sends the typed title search to the table state", () => {
        renderList();
        fireEvent.change(screen.getByLabelText("Cari judul"), { target: { value: "privasi" } });
        expect(mocks.table.setSearch).toHaveBeenCalledWith("privasi");
    });

    it("shows Buat Versi only to a holder of privacy-notice:manage, and it links to the form", () => {
        const { unmount } = renderList();
        expect(screen.getByRole("link", { name: /Buat Versi/ }).getAttribute("href")).toBe("/privacy-notice/new");
        unmount();
        cleanup();
        renderList([PERMISSIONS.privacyNotice.read]);
        expect(screen.queryByRole("link", { name: /Buat Versi/ })).toBeNull();
    });

    it("shows the empty text of the tab and the retry state on an error", () => {
        Object.assign(mocks.list, { data: answer([]) });
        const { unmount } = renderList();
        expect(screen.getByText("Belum ada versi pemberitahuan privasi.")).toBeTruthy();
        unmount();
        cleanup();
        Object.assign(mocks.list, { isError: true, data: undefined });
        renderList();
        fireEvent.click(screen.getByRole("button", { name: /coba lagi/i }));
        expect(mocks.list.refetch).toHaveBeenCalledTimes(1);
    });
});
