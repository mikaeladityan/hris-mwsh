// @vitest-environment jsdom
import { fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { Topbar } from "@/components/layout/topbar";
import { Route } from "@/app/(application)/route";

globalThis.ResizeObserver ??= class { observe() {} unobserve() {} disconnect() {} };
Element.prototype.scrollIntoView ??= () => {};

vi.mock("@tanstack/react-router", async importOriginal => ({
    ...await importOriginal<typeof import("@tanstack/react-router")>(),
    useRouterState: ({ select }: { select: (router: { location: { pathname: string; search: object }; status: string }) => unknown }) =>
        select({ location: { pathname: "/", search: {} }, status: "idle" }),
    useNavigate: () => vi.fn(),
    Outlet: () => <input aria-label="Page field" />,
}));
vi.mock("@/features/auth/use.auth", () => ({
    useAuthQuery: () => ({ user: null }),
    useActionAuth: () => ({ logout: { mutate: vi.fn(), isPending: false } }),
}));
vi.mock("@/features/me/use.me", () => ({ useMe: () => ({ data: undefined }) }));
vi.mock("@/features/auth/use.permissions", () => ({
    usePermissions: () => ({ hasAny: () => false, has: () => false }),
}));
// The bell has its own tests (src/test/me/notification); here only its presence in the topbar matters.
vi.mock("@/features/me/notification/use.notification", () => ({
    useNotificationCount: () => ({ data: { unread_count: 0 } }),
    useNotificationList: () => ({ data: undefined, isLoading: false, isError: false, hasNextPage: false, isFetchingNextPage: false }),
    useActionNotificationRead: () => ({ mutate: vi.fn() }),
}));
// The push footer and the push shell sync need a QueryClient; they have their own tests (push-device-control.test.tsx).
vi.mock("@/features/me/notification/components/push-device-control", () => ({
    PushDeviceControl: () => null,
    PushShellSync: () => null,
}));
// The roster badge sync needs a QueryClient; it has its own test (src/test/schedule/roster-badge.test.tsx).
vi.mock("@/features/schedule/components/roster-badge-sync", () => ({ RosterBadgeSync: () => null }));
vi.mock("@/components/layout/sidebar", () => ({ Sidebar: () => <div>Sidebar</div> }));
// The act-as banner has its own test (src/test/me/act-as/act-as-banner.test.tsx); this test is about the shell navigation.
vi.mock("@/features/me/act-as/components/act-as-banner", () => ({ ActAsBanner: () => null }));

beforeEach(() => { localStorage.clear(); });

describe("topbar notification bell", () => {
    it("renders the bell for every account, with no permission", () => {
        render(<Topbar />);
        expect(screen.getByRole("button", { name: "Notifikasi" })).toBeTruthy();
    });
});

describe("topbar navigation", () => {
    it("keeps navigation controls in the topbar without a search trigger", () => {
        const onMenuClick = vi.fn();
        const onToggleSidebar = vi.fn();
        render(<Topbar onMenuClick={onMenuClick} onToggleSidebar={onToggleSidebar} />);
        expect(screen.queryByRole("button", { name: "Cari menu" })).toBeNull();
        fireEvent.click(screen.getByRole("button", { name: "Buka menu navigasi" }));
        fireEvent.click(screen.getByRole("button", { name: "Ciutkan sidebar" }));
        expect(onMenuClick).toHaveBeenCalledOnce();
        expect(onToggleSidebar).toHaveBeenCalledOnce();
    });

    it("preserves Ctrl+B, editing protection, and one search instance in the shell", () => {
        const Shell = Route.options.component!;
        const view = render(<Shell />);
        fireEvent.keyDown(window, { key: "b", ctrlKey: true });
        expect(screen.getByRole("button", { name: "Perluas sidebar" })).toBeTruthy();
        expect(localStorage.getItem("hris.sidebar.collapsed")).toBe("1");
        fireEvent.keyDown(screen.getByRole("textbox", { name: "Page field" }), { key: "b", ctrlKey: true });
        expect(screen.getByRole("button", { name: "Perluas sidebar" })).toBeTruthy();
        fireEvent.keyDown(window, { key: "B", metaKey: true });
        expect(screen.getByRole("button", { name: "Ciutkan sidebar" })).toBeTruthy();
        fireEvent.keyDown(window, { key: "k", ctrlKey: true });
        const input = screen.getByRole("combobox", { name: "Cari menu" });
        fireEvent.keyDown(input, { key: "b", ctrlKey: true });
        expect(localStorage.getItem("hris.sidebar.collapsed")).toBe("0");
        expect(screen.getAllByRole("dialog")).toHaveLength(1);
        view.unmount();
        expect(fireEvent.keyDown(window, { key: "b", ctrlKey: true })).toBe(true);
        expect(fireEvent.keyDown(window, { key: "k", ctrlKey: true })).toBe(true);
    });
});
