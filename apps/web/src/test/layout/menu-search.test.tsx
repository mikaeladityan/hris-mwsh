// @vitest-environment jsdom
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { useState } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { MenuSearchTrigger } from "@/components/layout/menu-search-trigger";
import { MenuSearch } from "@/components/layout/menu-search";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import { Sheet, SheetContent, SheetTitle } from "@/components/ui/sheet";
import { PERMISSIONS } from "@/shared/permissions";

globalThis.ResizeObserver ??= class { observe() {} unobserve() {} disconnect() {} };
Element.prototype.scrollIntoView ??= () => {};

const state = vi.hoisted(() => ({
    location: { pathname: "/", search: {} as Record<string, unknown> },
    permissions: null as string[] | null,
}));
const mocks = vi.hoisted(() => ({ navigate: vi.fn(), preload: vi.fn() }));
vi.mock("@tanstack/react-router", () => ({
    useRouterState: ({ select }: { select: (router: { location: typeof state.location }) => unknown }) => select(state),
    useNavigate: () => mocks.navigate,
    useRouter: () => ({ preloadRoute: mocks.preload }),
}));
vi.mock("@/features/auth/use.permissions", () => ({ usePermissions: () => ({
    hasAny: (keys: string[]) => state.permissions === null || keys.some(key => state.permissions?.includes(key)),
}) }));

beforeEach(() => {
    vi.clearAllMocks();
    state.permissions = null;
    state.location = { pathname: "/", search: {} };
});

describe("menu search shortcut", () => {
    it.each([{ ctrlKey: true }, { metaKey: true }])("opens with %o K and restores the original focus", async modifier => {
        render(<><SearchFixture /><Button>Asal</Button></>);
        const opener = screen.getByRole("button", { name: "Asal" });
        opener.focus();
        expect(fireEvent.keyDown(opener, { key: "k", ...modifier })).toBe(false);
        const input = screen.getByRole("combobox", { name: "Cari menu" });
        await waitFor(() => expect(document.activeElement).toBe(input));
        expect(screen.getAllByRole("dialog")).toHaveLength(1);
        expect(fireEvent.keyDown(input, { key: "K", ...modifier })).toBe(false);
        expect(document.activeElement).toBe(input);
        expect(screen.getAllByRole("dialog")).toHaveLength(1);
        fireEvent.keyDown(input, { key: "Escape" });
        await waitFor(() => expect(document.activeElement).toBe(opener));
    });

    it.each(["input", "textarea", "select", "contenteditable"])("ignores editing in %s", tag => {
        render(<SearchFixture />);
        const target = document.createElement(tag === "contenteditable" ? "div" : tag);
        if (tag === "contenteditable") Object.defineProperty(target, "isContentEditable", { value: true });
        document.body.append(target);
        try {
            expect(fireEvent.keyDown(target, { key: "k", ctrlKey: true })).toBe(true);
            expect(screen.queryByRole("dialog")).toBeNull();
        } finally { target.remove(); }
    });

    it.each([{ repeat: true }, { isComposing: true }, { altKey: true }])("ignores key events with %o", event => {
        render(<SearchFixture />);
        expect(fireEvent.keyDown(window, { key: "k", ctrlKey: true, ...event })).toBe(true);
        expect(screen.queryByRole("dialog")).toBeNull();
    });

    it("ignores another modal and plain K", () => {
        render(<><SearchFixture /><Dialog open><DialogContent aria-describedby={undefined}><DialogTitle>Form lain</DialogTitle></DialogContent></Dialog></>);
        expect(fireEvent.keyDown(window, { key: "k", ctrlKey: true })).toBe(true);
        expect(fireEvent.keyDown(window, { key: "k" })).toBe(true);
        expect(screen.getAllByRole("dialog")).toHaveLength(1);
        expect(screen.queryByRole("dialog", { name: "Cari menu" })).toBeNull();
    });

    it("removes the global listener on unmount", () => {
        const view = render(<SearchFixture />);
        view.unmount();
        expect(fireEvent.keyDown(window, { key: "k", ctrlKey: true })).toBe(true);
        expect(screen.queryByRole("dialog")).toBeNull();
    });
});

function SearchFixture() {
    return <MenuSearch>{onOpen => <MenuSearchTrigger onOpen={onOpen} />}</MenuSearch>;
}

async function openSearch() {
    const trigger = screen.getByRole("button", { name: "Cari menu" });
    trigger.focus();
    fireEvent.click(trigger);
    const input = screen.getByRole("combobox", { name: "Cari menu" });
    await waitFor(() => expect(document.activeElement).toBe(input));
    return { trigger, input };
}

function search(input: HTMLElement, query: string) { fireEvent.change(input, { target: { value: query } }); }

function SearchShell() {
    const [mobileOpen, setMobileOpen] = useState(false);
    return <MenuSearch onNavigate={() => setMobileOpen(false)}>
        {(onOpen: (trigger: HTMLButtonElement) => void) => <>
            <Button onClick={event => onOpen(event.currentTarget)}>Pencarian desktop</Button>
            <Button onClick={() => setMobileOpen(true)}>Navigasi ponsel</Button>
            <Sheet open={mobileOpen} onOpenChange={setMobileOpen}>
                <SheetContent aria-describedby={undefined}>
                    <SheetTitle>Navigasi</SheetTitle>
                    <Button onClick={event => onOpen(event.currentTarget)}>Pencarian ponsel</Button>
                </SheetContent>
            </Sheet>
        </>}
    </MenuSearch>;
}

describe("shared sidebar search", () => {
    it("opens one dialog and returns focus to the desktop trigger", async () => {
        render(<SearchShell />);
        const trigger = screen.getByRole("button", { name: "Pencarian desktop" });
        fireEvent.click(trigger);
        const input = screen.getByRole("combobox", { name: "Cari menu" });
        await waitFor(() => expect(document.activeElement).toBe(input));
        expect(screen.getAllByRole("dialog")).toHaveLength(1);
        fireEvent.keyDown(input, { key: "Escape" });
        await waitFor(() => expect(document.activeElement).toBe(trigger));
    });

    it("returns focus to the mobile trigger while keeping its drawer open", async () => {
        render(<SearchShell />);
        fireEvent.click(screen.getByRole("button", { name: "Navigasi ponsel" }));
        const trigger = screen.getByRole("button", { name: "Pencarian ponsel" });
        fireEvent.click(trigger);
        const input = screen.getByRole("combobox", { name: "Cari menu" });
        await waitFor(() => expect(document.activeElement).toBe(input));
        fireEvent.keyDown(input, { key: "Escape" });
        await waitFor(() => expect(document.activeElement).toBe(trigger));
        expect(screen.getByRole("dialog", { name: "Navigasi" })).toBeTruthy();
        expect(mocks.navigate).not.toHaveBeenCalled();
    });

    it("closes the mobile drawer after selecting a destination once", async () => {
        render(<SearchShell />);
        fireEvent.click(screen.getByRole("button", { name: "Navigasi ponsel" }));
        fireEvent.click(screen.getByRole("button", { name: "Pencarian ponsel" }));
        fireEvent.click(screen.getByRole("option", { name: "Dashboard Umum" }));
        expect(mocks.navigate).toHaveBeenCalledExactlyOnceWith({ to: "/", search: undefined });
        await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    });
});

describe("menu search dialog", () => {
    it("shows all available destinations with context and a single settings result", async () => {
        render(<SearchFixture />);
        await openSearch();
        const dialog = screen.getByRole("dialog", { name: "Cari menu" });
        expect(screen.getByRole("listbox", { name: "Hasil pencarian menu" })).toBeTruthy();
        expect(within(dialog).getByRole("button", { name: "Tutup" })).toBeTruthy();
        expect(screen.getByRole("option", { name: "Profil Saya Akun Saya" })).toBeTruthy();
        expect(screen.getByRole("option", { name: "Struktur Organisasi Administrasi" })).toBeTruthy();
        expect(screen.queryByRole("option", { name: /^Pengaturan Akun Saya/ })).toBeNull();
        expect(screen.getByRole("option", { name: "Manajemen User Administrasi" })).toBeTruthy();
        expect(screen.getByRole("option", { name: "Log Aktivitas Administrasi" })).toBeTruthy();
        expect(within(dialog).queryAllByRole("link")).toHaveLength(0);
    });

    it("does not navigate or preload while typing and hovering", async () => {
        render(<SearchFixture />);
        const { input } = await openSearch();
        search(input, "user");
        fireEvent.pointerMove(screen.getAllByRole("option")[0]!);
        fireEvent.keyDown(input, { key: "ArrowDown" });
        expect(mocks.navigate).not.toHaveBeenCalled();
        expect(mocks.preload).not.toHaveBeenCalled();
    });

    it("navigates once on click and closes even when the destination is current", async () => {
        render(<SearchFixture />);
        await openSearch();
        fireEvent.click(screen.getByRole("option", { name: "Dashboard Umum" }));
        expect(mocks.navigate).toHaveBeenCalledExactlyOnceWith({ to: "/", search: undefined });
        expect(screen.queryByRole("dialog")).toBeNull();
    });

    it.each(["click", "Enter"])("ignores another %s while the selected dialog animates out", async action => {
        const readStyle = window.getComputedStyle.bind(window);
        const styles = vi.spyOn(window, "getComputedStyle").mockImplementation((element, pseudo) => {
            const style = readStyle(element, pseudo);
            if (element.getAttribute("data-slot") === "dialog-content") {
                // jsdom does not provide the live animation styles that Radix reads in browsers.
                Object.defineProperty(style, "animationName", {
                    get: () => element.getAttribute("data-state") === "closed" ? "menu-close" : "menu-open",
                });
            }
            return style;
        });
        const onNavigate = vi.fn();
        const view = render(<MenuSearch onNavigate={onNavigate}>
            {onOpen => <MenuSearchTrigger onOpen={onOpen} />}
        </MenuSearch>);
        try {
            const { input } = await openSearch();
            const dialog = screen.getByRole("dialog", { name: "Cari menu" });
            const option = screen.getByRole("option", { name: "Dashboard Umum" });
            const select = () => action === "click"
                ? fireEvent.click(option)
                : fireEvent.keyDown(input, { key: "Enter", keyCode: 13 });
            select();
            expect(dialog.getAttribute("data-state")).toBe("closed");
            expect(dialog.isConnected).toBe(true);
            select();
            expect(mocks.navigate).toHaveBeenCalledExactlyOnceWith({ to: "/", search: undefined });
            expect(onNavigate).toHaveBeenCalledOnce();
        } finally {
            view.unmount();
            styles.mockRestore();
        }
    });

    it("supports ArrowDown, ArrowUp, and Enter without navigating before selection", async () => {
        render(<SearchFixture />);
        const { input } = await openSearch();
        // "administrasi" matches every Administrasi item, so both arrow keys have somewhere to go.
        search(input, "administrasi");
        await waitFor(() => expect(screen.getAllByRole("option").length).toBeGreaterThanOrEqual(2));
        const options = () => screen.getAllByRole("option");
        const selected = () => options().map((option) => option.getAttribute("aria-selected"));
        expect(selected()[0]).toBe("true");
        expect(options()[1]?.textContent).toContain("Struktur Organisasi");
        fireEvent.keyDown(input, { key: "ArrowDown" });
        expect(selected()[1]).toBe("true");
        expect(selected()[0]).toBe("false");
        fireEvent.keyDown(input, { key: "ArrowUp" });
        expect(selected()[0]).toBe("true");
        fireEvent.keyDown(input, { key: "ArrowDown" });
        expect(mocks.navigate).not.toHaveBeenCalled();
        fireEvent.keyDown(input, { key: "Enter", keyCode: 13 });
        expect(mocks.navigate).toHaveBeenCalledExactlyOnceWith({ to: "/settings", search: undefined });
    });

    it("finds Penempatan through the list name \"mode kerja\" (AC59)", async () => {
        state.permissions = [PERMISSIONS.masterData.manage];
        render(<SearchFixture />);
        const { input } = await openSearch();
        search(input, "mode kerja");
        await waitFor(() => expect(screen.getAllByRole("option")).toHaveLength(1));
        fireEvent.click(screen.getByRole("option", { name: "Penempatan Administrasi › Data Master" }));
        expect(mocks.navigate).toHaveBeenCalledExactlyOnceWith({ to: "/master-data/assignment-types", search: undefined });
    });

    it("does not find a Data Master list without master-data:manage (BR38)", async () => {
        state.permissions = [PERMISSIONS.settings.read];
        render(<SearchFixture />);
        const { input } = await openSearch();
        search(input, "mode kerja");
        await waitFor(() => expect(screen.queryAllByRole("option")).toHaveLength(0));
    });

    it("does not navigate for unmatched text and clears the query on reopening", async () => {
        render(<SearchFixture />);
        const { input } = await openSearch();
        search(input, "<script>outside url</script>");
        expect(screen.getByText("Menu tidak ditemukan")).toBeTruthy();
        fireEvent.keyDown(input, { key: "Enter", keyCode: 13 });
        expect(mocks.navigate).not.toHaveBeenCalled();
        fireEvent.click(screen.getByRole("button", { name: "Tutup" }));
        const reopened = await openSearch();
        expect((reopened.input as HTMLInputElement).value).toBe("");
        expect(screen.getByRole("option", { name: "Dashboard Umum" })).toBeTruthy();
    });

    it("restores trigger focus after Escape", async () => {
        render(<SearchFixture />);
        const { trigger, input } = await openSearch();
        fireEvent.keyDown(input, { key: "Escape" });
        expect(screen.queryByRole("dialog")).toBeNull();
        await waitFor(() => expect(document.activeElement).toBe(trigger));
    });

    it("removes revoked permissions before Enter can use a stale selection", async () => {
        const view = render(<SearchFixture />);
        const { input } = await openSearch();
        search(input, "manajemen user");
        expect(screen.getAllByRole("option")).toHaveLength(1);
        state.permissions = [];
        view.rerender(<SearchFixture />);
        expect(screen.queryAllByRole("option")).toHaveLength(0);
        fireEvent.keyDown(input, { key: "Enter", keyCode: 13 });
        expect(mocks.navigate).not.toHaveBeenCalled();
    });
});
